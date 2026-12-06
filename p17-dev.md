# P17 — record-service, Cloud SQL data, migration and dead-letter handling: hand-off

**Status: ✅ Done (6 Dec 2026).** Branch `p17-record-service` (branched from `p16-gke-apply` `19dc0b3`).

## What was built

| Part | Files | Tests |
|---|---|---|
| Shared evidence validation, Indian-script `AmountInText`, `RupeesToPaise`, content-based `RecordID`, v4 line-ID / non-redacted / confirming-line checks | `backend/internal/evidence/` | unit (`-race`, 77.9%) |
| Monolith delegation (behaviour unchanged, all monolith & QA tests stay untouched and green) | `backend/internal/llm/{llm.go,gemini_provider.go}`, `backend/cmd/server/pipeline.go` | monolith suite (`cmd/server`, 82.9%) |
| Customer name normalization (honorifics in Latin, Devanagari, Bengali) and ADR-019 deterministic matching + ranked `SAME_NAME` candidates | `backend/internal/match/` | unit (`-race`, 90.2%) |
| `record-service`: Pub/Sub consumers (`transcript.ready`, `transcript.cleaned`, `day.close`, `analysis.ready`), single-transaction SQL writer under `galla_record` forced RLS, heatmap (`Asia/Kolkata`, `all` + ISO week), daily summaries & reports (`DAY`/`WEEK`/`MONTH`, `estimated=true`, Improvement Score), internal HTTP `/internal/v1/decisions/*` & `/internal/v1/shops/{id}/mask-terms` with `audit_log` and `X-Internal-Token`, `/health` + `/healthz` | `backend/cmd/record-service/` | unit + Postgres 16 integration + all 10 P15 internal contract examples (`i01`–`i10`) |
| `migrate` CLI: `up` (embedded SQL migrations as `galla_migrator` via `DB_PASSWORD_FILE`), idempotent `import-store --object [--dry-run]` (preserving shop/user/device IDs, copying zero business rows), shop-scoped `demo-reset --shop <id> --confirm <id>` (DB rows + GCS shop prefixes) | `backend/cmd/migrate/` | unit + Postgres 16 integration + live `store.json` scratch dry-run |
| `dlq-handler`: consumes all 7 `DLQ_*_SUBSCRIPTION` subscriptions (`dlq-voice`, `dlq-transcript`, `dlq-record-status`, `dlq-record-status-cleaned`, `dlq-record-day`, `dlq-analysis`, `dlq-record`), writes ID/code/fingerprint-only rows to `failed_messages`, marks chunks/sessions `FAILED_WAITING` or `CORRUPT` under `galla_dlq`, auto-redrives `TEMPORARY` errors up to 3 times, operator CLI `dlq-handler redrive --id\|--fingerprint`, `/health` + `/healthz` | `backend/cmd/dlq-handler/` | unit + Postgres 16 integration |

## Tests and gates

- **`docker compose --profile test run --rm --build backend-test`** (Go 1.22, `-race`, `-cover`): all 24 backend packages pass, including the monolith `cmd/server` (82.9%), `internal/llm` (86.7%), `internal/evidence` (77.9%), `internal/match` (90.2%), `cmd/migrate`, `cmd/record-service`, `cmd/dlq-handler`, and all repo-mounted parity tests.
- **`docker compose --profile test run --rm backend-integration`** (Postgres 16, Pub/Sub emulator, `fake-gcs-server`): all integration packages pass (`cmd/record-service`, `cmd/migrate`, `cmd/dlq-handler`, `internal/db`, `internal/gcs`, `internal/pubsub`):
  - **Evidence & ADR-021:** unknown line ID dropped, redacted line dropped, words not in cited line dropped, amount missing from excerpt cleared to `NULL` with `UNCLEAR_AMOUNT`, missing owner confirming line flagged `MISSING_CONFIRMING_LINE`.
  - **Matching & ADR-019:** honorifics trimmed in Latin/Devanagari/Bengali; label matches resolve uniquely; same-name matches produce `SAME_NAME` with ranked candidates (label, open balance match, usual items, time of day).
  - **Single-transaction atomicity & idempotency:** duplicate `analysis.ready` produces one set of rows; mid-tx error rolls back leaving zero `processed_messages` or partial rows.
  - **Acted-on preservation:** `APPROVED`/`REJECTED` khata and `FULFILLED`/`DISMISSED` demand survive re-analysis without duplication; unreviewed rows are replaced; `approve-all-clear` approves only clear pending entries and skips flagged ones.
  - **Money & heatmap:** amounts stored in whole paise; `demand_heatmap` buckets computed in `Asia/Kolkata` (`period = 'all'` and `YYYY-Www`).
  - **Day close (`day.close`):** waits (`ErrDayNotReady`) while chunks are unfinished within 30 minutes; marks unfinished chunks `FAILED_WAITING` and publishes `day.ready` for cleaned chunks after 30 minutes; scheduled close keys idempotency by Pub/Sub publish time.
  - **P15 internal contract (`i01`–`i10`):** all 10 examples executed against `record-service`'s HTTP handler backed by real Postgres as `galla_record`, verified against the frozen v4 JSON Schemas, with 9 `audit_log` entries written and cross-shop isolation enforced by RLS.
  - **Migration:** idempotent `import-store` preserves IDs and copies zero records; `demo-reset` clears only the confirmed shop's business rows and storage prefixes.
  - **DLQ:** `TEMPORARY` failures auto-redrive up to 3 times; `CORRUPT` marks chunk `CORRUPT` without auto-redrive; `UNKNOWN` stays `OPEN` and operator `redrive --fingerprint` republishes to the source topic.
- **Live `store.json` scratch dry-run:** copied `gs://build-with-gemini-516904-galla-data/store.json` to a temporary `/tmp` directory (deleted immediately after, never committed) and ran `go run ./cmd/migrate import-store --object <tmp>/store.json --dry-run` → **`dry-run: shops=1 users=1 shop_members=1 devices=2`** (the live judge shop `shop-c57d64faaf61`, 1 judge user, 1 membership, and its 2 registered devices).
- **Docker distroless builds:** `docker build --target service-static --build-arg SERVICE=<svc> backend` succeeds for `record-service`, `dlq-handler`, and `migrate`.
- `go vet ./...`, `go vet -tags=integration ./...`, and `gofmt` are clean.

## Notes for next phases

- **Pre-existing typo spotted in `deploy/k8s/overlays/{prod,staging}/settings.env` (out of P17 file ownership):** `CLOUDSQL_CONNECTION_NAME` currently has a malformed local-path prefix (`.../deploy/k8s/build-with-gemini-516904sia-south1:galla-pg`) instead of `build-with-gemini-516904:asia-south1:galla-pg`. Fix before the first P22 Cloud Deploy release.
- **P18 / P19 alignment:** `record-service` expects clean transcript objects matching `internal/evidence.CleanTranscript` and analysis objects matching `cmd/record-service/types.go` (`AnalysisDocument`, including `clean_objects`, `line_ids`, `confirming_line_id`, `words`, `summary_text`).
- **P20 (`api-gateway`):** calls `POST /internal/v1/decisions/{action}` with `X-Internal-Token` and `actor {userId, role}`; flagged khata approval returns `409 REVIEW_REQUIRED`.
