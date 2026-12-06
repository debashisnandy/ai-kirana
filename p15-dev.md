# P15 — Contract v4, database schema and shared packages: hand-off

**Status: ✅ Done (6 Dec 2026). Open: your review of the v4 contract**, which freezes it (P15 exit gate). Branch
`p15-contract-v4` (`0ad2e19`), on main as `38831a3`.

**Re-tested 6 Dec 2026 (start of P19, on `main` `3f40f86`):** `go test -count=1` on `internal/contract`, `contract/v4`,
`events`, `pubsub`, `gcs`, `db`, `decisions`, `config` and `fakegemini` passes 9/9. (These tests open loopback
`httptest` servers, so they fail with `connect: operation not permitted` inside a network sandbox; that is the sandbox,
not the code.)

## What was built

| Part | Files | Tests |
|---|---|---|
| Events: 6 types, topic and subscription names, DLQ naming, `Validate`, `Decode` (unknown fields refused, object paths must sit under the message's shop) | `backend/internal/events/` | unit |
| Pub/Sub: REST client (also talks to the emulator), `Receive` loop, in-memory fake (redelivery, delivery attempts, dead-letter after 5 attempts) | `backend/internal/pubsub/` | unit + emulator integration |
| Cloud Storage: JSON API client (put, open, stat, delete), fake, V4 signed URLs signed through IAM `signBlob` | `backend/internal/gcs/` | unit (18 Google conformance vectors) + fake-gcs-server integration |
| Decisions API client (`gemini-decision-1`, shape from the official reference) with limits and error classes; fake | `backend/internal/decisions/` | unit |
| `fake-gemini` answers `POST /v1beta/decisions` (fixed, labelled answers; failure injection) | `backend/internal/fakegemini/decisions.go` | unit, through the real client |
| Cloud SQL schema: all architecture.md §4 tables plus `processing_runs` and `upload_intents`, money in paise, forced RLS, one group role per service | `backend/internal/db/migrations/0001_init.sql` | static unit + Postgres 16 integration |
| `db`: pgx pool, `WithShop` / `WithScope` (`SET LOCAL app.shop_id`), embedded migration runner (advisory lock, one transaction per file, `schema_migrations`) | `backend/internal/db/db.go` | unit + integration |
| Per-service configuration with refusals (see below) | `backend/internal/config/services.go` | unit |
| v4 contract: 18 JSON Schemas, 40 examples, a stdlib validator | `backend/internal/contract/v4/` | unit |
| GraphQL v4 types and operations | `backend/internal/graph/schema.graphqls` | contract test |
| Local stack (profiles `v4`, `test`) and `backend-integration` | `docker-compose.yml` | ran green |
| Module download, `service-static` and `service-media` targets | `backend/Dockerfile` | images built |
| Docs | `docs/api-contract.md` §12, execution-plan §3.8 | parity tests green |

## Roles and grants (0001_init.sql)

| Role | May write | Reads |
|---|---|---|
| `galla_gateway` | `shops`, `users`, `shop_members`, `devices`, `upload_intents`, `chat_messages` (insert, update); `audio_chunks`, `processing_runs` (insert) | everything a client shows |
| `galla_record` | `sessions`, `customers`, `khata_entries`, `demand_signals`, `feedback_entries`, `demand_heatmap`, `occasion_effects`, `reports`, `daily_summaries` (insert, update, delete); `audio_chunks` (`status`, `session_id`); `processing_runs` (`state`, `stage`, `counts`, `finished_at`); `audit_log` and `processed_messages` (insert) | all business tables |
| `galla_analysis` | nothing | records, customers, summaries, sessions |
| `galla_dlq` | `failed_messages`; `audio_chunks` and `sessions` (`status`) | the same |

Notes:
- **RLS.** Row-level security is forced on every table with `shop_id`. Without `app.shop_id`, a query sees no rows.
- **Cross-shop exceptions.** Only two exist, each tied to a role and needing `app.all_shops = 'on'`:
  - `galla_record` may read `shops` and `audio_chunks` for the scheduled day close;
  - `galla_dlq` may update chunk and session status.
- **Tables without RLS** (they hold no business content):
  - `users` has no shop. Only the gateway and record-service can read it.
  - `processed_messages` and `failed_messages` span shops and hold IDs only.

## Configuration refusals (`config.LoadService`)

- `DECISIONS_API_KEY` is refused for any service other than transcript-service.
- Database variables are refused for voice-service and transcript-service.
- In staging and production these are refused: `DB_PASSWORD`, `PUBSUB_EMULATOR_HOST`, `STORAGE_ENDPOINT`, `GEMINI_ENDPOINT`, `GEMINI_STATIC_TOKEN`, `DECISIONS_ENDPOINT`, and any Gemini location other than `asia-south1`.
- `INTERNAL_TOKEN` must be at least 32 characters. `SIGNER_SERVICE_ACCOUNT` must be a service account email.
- Staging topics get the prefix `stg-`.

## Tests and gates

- `docker compose --profile test run --rm backend-test` (race, Go 1.22): **all 19 packages pass**, including the repo-mounted parity tests. `go vet` passes with and without `-tags=integration`. `gofmt` is clean.
- `docker compose --profile test run --rm backend-integration`: passes on `postgres:16-alpine`, the Pub/Sub emulator and `fake-gcs-server`:
  - migrations apply once;
  - RLS without a shop filter sees only the shop;
  - a cross-shop insert is refused and a cross-shop update matches nothing;
  - only record-service writes records;
  - the audit log is append-only;
  - an approved entry needs a customer and an amount;
  - `all_shops` opens only its two roles;
  - a failed transaction rolls back;
  - Pub/Sub publish, pull, nack, redelivery and ack;
  - Cloud Storage put, stat, open, delete, and a second delete.
- Signed URLs reproduce 18 path-style Google V4 conformance vectors exactly, including the full URL. The vectors are stored without the conformance private key; the published signatures are replayed through a fake signer.
- The contract tests caught two examples broken on purpose (a negative `line_count`, an unknown GraphQL field).
- `docker build` of the Cloud Run API image and `fake-gemini` passes. `--target service-static --build-arg SERVICE=record-service` fails with "cmd/record-service does not exist yet", as intended until P17.
- The monolith is unchanged in behaviour: `cmd/server` tests pass.

## Decisions taken in P15 (please review)

1. **`KhataEntry.customer` is nullable.** It is empty while a "Which customer?" question is open, and `spokenName` was added. This is the only breaking GraphQL change besides `triggerProcessing`; the clients adapt in P21.
2. **Decisions API shape** comes from the official reference (aistudio.google.com/api-reference/decisions, read 6 Dec 2026):
   - `POST /v1beta/decisions` with the header `x-goog-api-key`;
   - a body of `input` plus `questions` keyed by caller ID; P15 supports the types `choice` and `noul`;
   - answers carry `choice`, `probabilities` and `confidence`.

   The page gives no input-size limit and no language list, so P18 measures both.
3. **`pgx` v5.7.4**, the newest version that builds with Go 1.22 (v5.7.5 needs Go 1.23).
4. **Docker targets.** `service-static` and `service-media` take `SERVICE` as a build argument, instead of one named target per service, because the `cmd/` folders do not exist yet. ONNX Runtime and the pinned VAD and RNNoise models are added in P18.
5. **`fake-gemini` decisions.** The fake never labels a line `NOT_BUSINESS` unless a test injects it, so the local stack never removes speech.

## Open items

- **Your review of the v4 contract** (`docs/api-contract.md` §12, `backend/internal/contract/v4/`) freezes it.
- `db` unit coverage is 33%. The rest is covered only by `-tags=integration`, which the standard `backend-test` run does not include. P16's Cloud Build step must run `backend-integration`.
- `users` has no row-level security (no shop column). Only the gateway and record-service can read it.
- Pushed on `p15-contract-v4` (`0ad2e19`); on main as `38831a3`.
