-- 0001_init: the Galla schema on Cloud SQL for PostgreSQL 16 (execution-plan P15, architecture.md §4).
--
-- Rules this file enforces:
--   * Every business table has shop_id, and row-level security is ENABLED and FORCED on it. The
--     policy compares shop_id with the transaction setting app.shop_id (db.WithShop sets it with
--     SET LOCAL). With no setting, current_setting(..., true) is NULL and no row matches: a query
--     that forgets the shop sees nothing, never everything.
--   * Money is BIGINT paise. Balances are never stored; they are computed from APPROVED khata
--     entries (ADR-020).
--   * Service roles are NOLOGIN group roles. Cloud SQL IAM users (one per Google service account)
--     are created by Terraform and granted the group role by the migrate job. record-service is the only writer of the
--     business tables (ADR-021).
--   * Failure tables hold IDs and codes only, never content (ADR-016).
-- The migration runner applies each file once, in one transaction, under an advisory lock.

-- ---------- roles ----------
DO $$
DECLARE r text;
BEGIN
  FOREACH r IN ARRAY ARRAY['galla_gateway','galla_record','galla_analysis','galla_dlq'] LOOP
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r) THEN
      EXECUTE format('CREATE ROLE %I NOLOGIN', r);
    END IF;
  END LOOP;
END $$;

-- ---------- accounts ----------
CREATE TABLE shops (
  id                 text PRIMARY KEY,
  name               text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  owner_name         text NOT NULL DEFAULT '',
  preferred_language text NOT NULL DEFAULT 'hi-IN',
  timezone           text NOT NULL DEFAULT 'Asia/Kolkata',
  closing_time       time,
  business_profile   jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at         timestamptz NOT NULL DEFAULT now()
);

-- users has no shop_id: one person may belong to several shops through shop_members. It holds no
-- business data; only the gateway and record-service can read it.
CREATE TABLE users (
  id               text PRIMARY KEY,
  email            text NOT NULL,
  -- Identity Platform UID (Google or the judge's password account); NULL for the agent account.
  identity_subject text UNIQUE,
  provider         text NOT NULL CHECK (provider IN ('google','password','agent')),
  display_name     text NOT NULL DEFAULT '',
  pass_hash        text,           -- agent account only (bcrypt); never an owner password
  created_at       timestamptz NOT NULL DEFAULT now(),
  CHECK ((provider = 'agent') = (identity_subject IS NULL))
);
CREATE UNIQUE INDEX users_email_lower ON users (lower(email));

CREATE TABLE shop_members (
  shop_id    text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  user_id    text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role       text NOT NULL CHECK (role IN ('OWNER','STAFF','AGENT')),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (shop_id, user_id)
);
CREATE INDEX shop_members_user ON shop_members (user_id);

CREATE TABLE devices (
  id           text PRIMARY KEY,
  shop_id      text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  label        text NOT NULL DEFAULT '',
  type         text NOT NULL DEFAULT 'MOBILE' CHECK (type IN ('MOBILE','HARDWARE','SIMULATOR')),
  public_key   text,
  status       text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','REVOKED')),
  last_seen_at timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX devices_shop ON devices (shop_id);

-- ---------- audio and transcripts ----------
-- An upload intent lives from POST /v1/uploads until /complete (or expiry). ADR-008.
CREATE TABLE upload_intents (
  id              text PRIMARY KEY,
  shop_id         text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  device_id       text NOT NULL REFERENCES devices(id),
  chunk_seq       integer NOT NULL CHECK (chunk_seq >= 0),
  client_chunk_id text NOT NULL,
  started_at      timestamptz NOT NULL,
  duration_sec    double precision NOT NULL CHECK (duration_sec > 0 AND duration_sec <= 3600),
  sample_rate     integer NOT NULL CHECK (sample_rate > 0),
  codec           text NOT NULL,
  checksum        text NOT NULL CHECK (checksum ~ '^[0-9a-f]{64}$'),
  size_bytes      bigint NOT NULL CHECK (size_bytes > 0),
  object          text NOT NULL,
  expires_at      timestamptz NOT NULL,
  completed_at    timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (shop_id, device_id, client_chunk_id)
);

CREATE TABLE sessions (
  id                    text PRIMARY KEY,
  shop_id               text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  shop_date             date NOT NULL,
  device_id             text REFERENCES devices(id),
  started_at            timestamptz,
  languages             text[] NOT NULL DEFAULT '{}',
  raw_transcript_path   text,
  clean_transcript_path text,
  status                text NOT NULL DEFAULT 'PENDING' CHECK (status IN
    ('PENDING','TRANSCRIBING','TRANSCRIBED','CLEANED','ANALYSING','DONE','FAILED_WAITING','CORRUPT','EXPIRED')),
  created_at            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_shop_date ON sessions (shop_id, shop_date);

CREATE TABLE audio_chunks (
  id              text PRIMARY KEY,
  shop_id         text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  device_id       text NOT NULL REFERENCES devices(id),
  session_id      text REFERENCES sessions(id) ON DELETE SET NULL,
  chunk_seq       integer NOT NULL CHECK (chunk_seq >= 0),
  client_chunk_id text,
  started_at      timestamptz NOT NULL,
  shop_date       date NOT NULL,
  duration_sec    double precision NOT NULL CHECK (duration_sec > 0),
  sample_rate     integer NOT NULL CHECK (sample_rate > 0),
  codec           text NOT NULL,
  checksum        text NOT NULL CHECK (checksum ~ '^[0-9a-f]{64}$'),
  size_bytes      bigint NOT NULL CHECK (size_bytes > 0),
  storage_path    text NOT NULL,
  status          text NOT NULL DEFAULT 'RECEIVED' CHECK (status IN
    ('RECEIVED','TRANSCRIBING','TRANSCRIBED','CLEANED','FAILED_WAITING','CORRUPT','EXPIRED')),
  created_at      timestamptz NOT NULL DEFAULT now(),
  -- The same bytes from the same device are one chunk (upload retries answer "duplicate").
  UNIQUE (shop_id, device_id, checksum)
);
CREATE INDEX audio_chunks_shop_date ON audio_chunks (shop_id, shop_date, status);

-- One processing run per "Process now" or scheduled day close; it drives processingStatus.
CREATE TABLE processing_runs (
  id           text PRIMARY KEY,
  shop_id      text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  shop_date    date NOT NULL,
  requested_by text NOT NULL CHECK (requested_by IN ('owner','scheduled')),
  state        text NOT NULL DEFAULT 'RUNNING' CHECK (state IN ('RUNNING','DONE','FAILED_WAITING')),
  stage        text NOT NULL DEFAULT 'UPLOADED' CHECK (stage IN
    ('UPLOADED','TRANSCRIBING','CLEANING','ANALYSING','STORING','DONE','FAILED_WAITING')),
  counts       jsonb NOT NULL DEFAULT '{}'::jsonb,   -- chunks per stage, numbers only
  started_at   timestamptz NOT NULL DEFAULT now(),
  finished_at  timestamptz
);
CREATE INDEX processing_runs_shop_date ON processing_runs (shop_id, shop_date, started_at DESC);

-- ---------- records ----------
CREATE TABLE customers (
  id                text PRIMARY KEY,
  shop_id           text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  name              text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  alternative_names text[] NOT NULL DEFAULT '{}',   -- owner labels, e.g. "Building 4"
  phone             text,
  created_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX customers_shop ON customers (shop_id);

-- evidence: {"session_id", "line_ids": [...], "words": "...", "start_sec", "end_sec"}
CREATE TABLE khata_entries (
  id                 text PRIMARY KEY,
  shop_id            text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  customer_id        text REFERENCES customers(id),   -- NULL while "Which customer?" is open
  spoken_name        text NOT NULL,
  session_id         text REFERENCES sessions(id) ON DELETE SET NULL,
  run_id             text,
  type               text NOT NULL CHECK (type IN ('CREDIT','PAYMENT')),
  items              jsonb NOT NULL DEFAULT '[]'::jsonb,
  amount_paise       bigint CHECK (amount_paise IS NULL OR amount_paise >= 0),   -- NULL = unclear
  paid_paise         bigint CHECK (paid_paise IS NULL OR paid_paise >= 0),
  due_hint           text,
  evidence           jsonb NOT NULL,
  confirming_line_id text,
  confidence         real NOT NULL CHECK (confidence BETWEEN 0 AND 1),
  review_reasons     text[] NOT NULL DEFAULT '{}' CHECK (review_reasons <@
    ARRAY['UNCLEAR_AMOUNT','SAME_NAME','LOW_CONFIDENCE','MISSING_CONFIRMING_LINE']::text[]),
  candidates         jsonb NOT NULL DEFAULT '[]'::jsonb,
  status             text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','APPROVED','REJECTED')),
  decided_by         text,
  decided_at         timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  -- An approved entry has a known customer and amount.
  CHECK (status <> 'APPROVED' OR (customer_id IS NOT NULL AND amount_paise IS NOT NULL))
);
CREATE INDEX khata_entries_shop_status ON khata_entries (shop_id, status);
CREATE INDEX khata_entries_customer ON khata_entries (shop_id, customer_id) WHERE status = 'APPROVED';

CREATE TABLE demand_signals (
  id              text PRIMARY KEY,
  shop_id         text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  item_name       text NOT NULL,
  normalized_item text NOT NULL,
  count           integer NOT NULL DEFAULT 1 CHECK (count >= 1),
  refused         boolean NOT NULL DEFAULT false,   -- the shop could not sell it (out of stock)
  session_id      text REFERENCES sessions(id) ON DELETE SET NULL,
  evidence        jsonb NOT NULL,
  confidence      real NOT NULL CHECK (confidence BETWEEN 0 AND 1),
  needs_review    boolean NOT NULL DEFAULT false,
  status          text NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','FULFILLED','DISMISSED')),
  first_seen_at   timestamptz NOT NULL,
  last_seen_at    timestamptz NOT NULL
);
CREATE INDEX demand_signals_shop ON demand_signals (shop_id, status);

CREATE TABLE feedback_entries (
  id           text PRIMARY KEY,
  shop_id      text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  category     text NOT NULL CHECK (category IN ('QUALITY','PRICE','SERVICE','CLEANLINESS','OTHER')),
  sentiment    text NOT NULL CHECK (sentiment IN ('POSITIVE','NEUTRAL','NEGATIVE')),
  text         text NOT NULL,
  session_id   text REFERENCES sessions(id) ON DELETE SET NULL,
  evidence     jsonb NOT NULL,
  confidence   real NOT NULL CHECK (confidence BETWEEN 0 AND 1),
  needs_review boolean NOT NULL DEFAULT false,
  status       text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','APPROVED','REJECTED')),
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX feedback_entries_shop ON feedback_entries (shop_id, created_at);

-- day_of_week 0 = Sunday, hour 0–23, both in the shop's time zone. period: 'all' or an ISO week.
CREATE TABLE demand_heatmap (
  shop_id         text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  normalized_item text NOT NULL,
  day_of_week     smallint NOT NULL CHECK (day_of_week BETWEEN 0 AND 6),
  hour            smallint NOT NULL CHECK (hour BETWEEN 0 AND 23),
  period          text NOT NULL CHECK (period = 'all' OR period ~ '^\d{4}-W\d{2}$'),
  requests        integer NOT NULL DEFAULT 0 CHECK (requests >= 0),
  refused         integer NOT NULL DEFAULT 0 CHECK (refused >= 0 AND refused <= requests),
  PRIMARY KEY (shop_id, normalized_item, day_of_week, hour, period)
);

-- shop_id NULL = the shared calendar (festivals, holidays), readable by every shop.
CREATE TABLE occasions (
  id      text PRIMARY KEY,
  shop_id text REFERENCES shops(id) ON DELETE CASCADE,
  date    date NOT NULL,
  name    text NOT NULL,
  type    text NOT NULL CHECK (type IN ('festival','holiday','salary_day','local_event')),
  region  text,
  source  text NOT NULL
);

CREATE TABLE occasion_effects (
  shop_id         text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  occasion_type   text NOT NULL,
  normalized_item text NOT NULL,
  effect_ratio    real NOT NULL,
  sample_count    integer NOT NULL CHECK (sample_count >= 0),
  PRIMARY KEY (shop_id, occasion_type, normalized_item)
);

CREATE TABLE reports (
  id                text PRIMARY KEY,
  shop_id           text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  period            text NOT NULL CHECK (period IN ('DAY','WEEK','MONTH')),
  period_start      date NOT NULL,
  period_end        date NOT NULL,
  data              jsonb NOT NULL,
  estimated         boolean NOT NULL DEFAULT true,
  improvement_score real,
  score_breakdown   jsonb NOT NULL DEFAULT '[]'::jsonb,
  generated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (shop_id, period, period_start)
);

CREATE TABLE daily_summaries (
  id            text PRIMARY KEY,
  shop_id       text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  shop_date     date NOT NULL,
  summary_text  text NOT NULL,
  language      text NOT NULL,
  key_facts     jsonb NOT NULL DEFAULT '{}'::jsonb,
  model_version text NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (shop_id, shop_date)
);

CREATE TABLE chat_messages (
  id         text PRIMARY KEY,
  shop_id    text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  user_id    text REFERENCES users(id) ON DELETE SET NULL,
  role       text NOT NULL CHECK (role IN ('user','assistant')),
  content    text NOT NULL,
  language   text,
  sources    jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX chat_messages_shop ON chat_messages (shop_id, created_at);

-- Append-only: no role may UPDATE or DELETE it.
CREATE TABLE audit_log (
  id         bigserial PRIMARY KEY,
  shop_id    text NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  actor      text NOT NULL,
  action     text NOT NULL,
  record_id  text,
  old_value  jsonb,
  new_value  jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_shop ON audit_log (shop_id, created_at);

-- ---------- delivery bookkeeping (IDs only, no RLS: they span shops) ----------
CREATE TABLE processed_messages (
  service      text NOT NULL,
  message_key  text NOT NULL,
  shop_id      text,
  processed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (service, message_key)
);

CREATE TABLE failed_messages (
  id                  bigserial PRIMARY KEY,
  service             text NOT NULL,
  message_key         text NOT NULL,
  shop_id             text,
  chunk_or_session_id text,
  error_class         text NOT NULL CHECK (error_class IN ('TEMPORARY','PERMANENT','UNKNOWN')),
  error_code          text NOT NULL,
  fingerprint         text NOT NULL,
  attempts            integer NOT NULL DEFAULT 0,
  redrive_count       integer NOT NULL DEFAULT 0 CHECK (redrive_count <= 3),
  first_failed_at     timestamptz NOT NULL DEFAULT now(),
  last_failed_at      timestamptz NOT NULL DEFAULT now(),
  status              text NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','REDRIVEN','RESOLVED','EXPIRED','DISCARDED')),
  resolved_by         text,
  note                text,
  UNIQUE (service, message_key)
);

-- ---------- row-level security ----------
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['devices','upload_intents','sessions','audio_chunks','processing_runs','customers',
      'khata_entries','demand_signals','feedback_entries','demand_heatmap','occasion_effects','reports',
      'daily_summaries','chat_messages','audit_log'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format($p$CREATE POLICY shop_isolation ON %I
                     USING (shop_id = current_setting('app.shop_id', true))
                     WITH CHECK (shop_id = current_setting('app.shop_id', true))$p$, t);
  END LOOP;
END $$;

ALTER TABLE shops ENABLE ROW LEVEL SECURITY;
ALTER TABLE shops FORCE ROW LEVEL SECURITY;
CREATE POLICY shop_isolation ON shops
  USING (id = current_setting('app.shop_id', true))
  WITH CHECK (id = current_setting('app.shop_id', true));

-- Sign-in looks up a user's shops before any shop is chosen: app.user_id opens that user's rows.
ALTER TABLE shop_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE shop_members FORCE ROW LEVEL SECURITY;
CREATE POLICY shop_isolation ON shop_members
  USING (shop_id = current_setting('app.shop_id', true) OR user_id = current_setting('app.user_id', true))
  WITH CHECK (shop_id = current_setting('app.shop_id', true));

-- The shared calendar (shop_id NULL) is readable by everyone; only the shop's own rows are writable.
ALTER TABLE occasions ENABLE ROW LEVEL SECURITY;
ALTER TABLE occasions FORCE ROW LEVEL SECURITY;
CREATE POLICY shop_isolation ON occasions
  USING (shop_id IS NULL OR shop_id = current_setting('app.shop_id', true))
  WITH CHECK (shop_id = current_setting('app.shop_id', true));

-- Cross-shop reads for two jobs only, and only when the transaction opts in with app.all_shops:
-- record-service's scheduled day close (which shops have chunks for yesterday) and the dead-letter
-- handler (mark a chunk or session FAILED_WAITING). These policies are bound to those roles.
CREATE POLICY record_day_close ON shops FOR SELECT TO galla_record
  USING (current_setting('app.all_shops', true) = 'on');
CREATE POLICY record_day_close ON audio_chunks FOR SELECT TO galla_record
  USING (current_setting('app.all_shops', true) = 'on');
CREATE POLICY dlq_status ON audio_chunks FOR ALL TO galla_dlq
  USING (current_setting('app.all_shops', true) = 'on')
  WITH CHECK (current_setting('app.all_shops', true) = 'on');
CREATE POLICY dlq_status ON sessions FOR ALL TO galla_dlq
  USING (current_setting('app.all_shops', true) = 'on')
  WITH CHECK (current_setting('app.all_shops', true) = 'on');

-- ---------- grants ----------
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO galla_gateway, galla_record, galla_analysis, galla_dlq;

-- api-gateway: reads everything a client shows; writes accounts, devices, uploads, run starts, chat.
GRANT SELECT ON shops, users, shop_members, devices, upload_intents, sessions, audio_chunks, processing_runs,
  customers, khata_entries, demand_signals, feedback_entries, demand_heatmap, occasions, occasion_effects,
  reports, daily_summaries, chat_messages, audit_log TO galla_gateway;
GRANT INSERT, UPDATE ON shops, users, shop_members, devices, upload_intents, chat_messages TO galla_gateway;
GRANT INSERT ON audio_chunks, processing_runs TO galla_gateway;

-- record-service: the only writer of business records (ADR-021).
GRANT SELECT ON shops, users, shop_members, devices, sessions, audio_chunks, processing_runs, customers,
  khata_entries, demand_signals, feedback_entries, demand_heatmap, occasions, occasion_effects, reports,
  daily_summaries, chat_messages, audit_log, processed_messages TO galla_record;
GRANT INSERT, UPDATE, DELETE ON sessions, customers, khata_entries, demand_signals, feedback_entries,
  demand_heatmap, occasion_effects, reports, daily_summaries TO galla_record;
GRANT UPDATE (status, session_id) ON audio_chunks TO galla_record;
GRANT UPDATE (state, stage, counts, finished_at) ON processing_runs TO galla_record;
GRANT INSERT ON audit_log, processed_messages TO galla_record;
GRANT USAGE ON SEQUENCE audit_log_id_seq TO galla_record;

-- analysis-service: read only (it proposes; record-service decides).
GRANT SELECT ON shops, customers, khata_entries, demand_signals, feedback_entries, demand_heatmap,
  occasions, occasion_effects, reports, daily_summaries, sessions TO galla_analysis;

-- dlq-handler: failure bookkeeping and status columns only.
GRANT SELECT, INSERT, UPDATE ON failed_messages TO galla_dlq;
GRANT USAGE ON SEQUENCE failed_messages_id_seq TO galla_dlq;
GRANT SELECT, UPDATE (status) ON audio_chunks, sessions TO galla_dlq;
