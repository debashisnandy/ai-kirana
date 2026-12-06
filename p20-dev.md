# P20 — api-gateway: hand-off

**Status: ✅ Done (6 Dec 2026).** Branch `p20-api-gateway` (branched from `p19-analysis-service` `b54fde3`). Independently audited and re-verified (**PASS**) by a separate QA/security verifier agent.

## What was built

| Part | Files | Tests |
|---|---|---|
| GKE gateway auth config & emulator refusal (`KUBERNETES_SERVICE_HOST` + `GALLA_ENV=prod/staging` refuse `IDENTITY_EMULATOR_HOST`, strong `JWT_SECRET` required in deployed envs) | `backend/internal/config/services.go` | unit (`-race`, 93.6% package) |
| Cloud SQL accounts & session liveness (`EnsureJudge`, `EnsureAgent`, `signInWithGoogle`, `registerShop`, `signInWithPassword`, `login`, per-request `accountLive` with strict `AGENT_SHOP_ID` binding and immediate revocation on disable/switch) | `backend/cmd/api-gateway/auth.go`, `service.go`, `main.go` | unit + Postgres 16 integration (`galla_gateway` RLS) |
| Signed REST uploads (`POST /v1/uploads`, `POST /v1/uploads/{id}/complete` with streaming SHA-256 + 64 KiB header probe, quarantine on 415 `BAD_AUDIO`, publish-before-complete retry safety, `r01`–`r09` schemas) + legacy `POST /api/upload/chunk` (kept until P22) | `backend/cmd/api-gateway/uploads.go` | unit + Postgres 16 integration (`r01`–`r09` + legacy) |
| Full v3 + v4 GraphQL dispatch: read queries through `galla_gateway` with explicit `WHERE shop_id` (first barrier) + forced RLS (second barrier), `clean_transcript_path`-only transcript hydration (never raw), strict 10-minute signed `evidence.audioUrl` (`BUSINESS`/`NOT_SURE` lines only, never raw fallback when redacted), async `triggerProcessing` + `processingStatus.stageCounts`, period-filtered `demandBoard`/`feedbackBoard`, ISO-week `heatmap`, `dailySummaries`, `customers`, owner decisions proxied to `record-service`, `sendChatMessage` proxied to `analysis-service` + stored in `chat_messages`, and agent `FORBIDDEN` on all 15 non-public mutations & all 3 upload routes | `backend/cmd/api-gateway/graphql.go`, `graphql_parse.go` | unit + Postgres 16 integration (`g01`–`g12` + v3 parity) |

## Tests and independent verification

- **`docker compose --profile test run --rm --build backend-test` (Go 1.22, `-race`, `-cover`):** all **30/30 packages pass** (monolith `cmd/server` 82.9%, `internal/config` 93.6%, `cmd/api-gateway`, plus all P15/P17/P18/P19 packages and parity tests).
- **`docker compose --profile test run --rm --build backend-integration` (Postgres 16, Pub/Sub emulator, `fake-gcs-server`):** all integration packages pass, including `cmd/api-gateway` (auth/judge/agent/session revocation, `AGENT_SHOP_ID` switch, all `r01`–`r09` + legacy upload, all `g01`–`g12` + v3 contract operations, `evidence.audioUrl` redaction rules, explicit `shop_id` + RLS second barrier, and `galla_gateway` write refusal).
- **Independent QA & Security Verifier (separate subagent):**
  - First pass spun up all 5 real v4 binaries (`api-gateway`, `record-service`, `analysis-service`, `voice-service`, `transcript-service`) against live Postgres 16 + Pub/Sub + fake-gcs-server + fake-gemini and caught 2 Critical + 6 Major issues: raw-transcript exposure before cleaning, agent JWT/login binding on `AGENT_SHOP_ID` switch, `processingStatus.stageCounts` chunk-status key mismatch, `createUploadSession` device ownership check, `demandBoard`/`feedbackBoard` period filtering, `signEvidenceAudio` raw-audio fallback/label hardening, streaming SHA-256 + publish-before-complete ordering + legacy revoked-device check, and defense-in-depth `WHERE shop_id` filters + v3 parity tests.
  - All Critical, Major, and Minor findings were fixed with regression tests and re-tested by the verifier against compiled binaries: **Updated Verdict: PASS (10/10 adversarial scenarios passed, 0 Critical/Major remaining).**
- **Docker `service-static` build:** `docker build --target service-static --build-arg SERVICE=api-gateway backend` succeeds cleanly (distroless static, non-root).
- `go vet ./...`, `go vet -tags=integration ./cmd/api-gateway/...`, and `gofmt` are clean.

## Notes for next phases (P21 & P22)

- **P21 (clients):** `api-gateway` now serves all frozen v4 REST upload endpoints (`POST /v1/uploads` → `PUT` → `POST /v1/uploads/{id}/complete`) and all v4 GraphQL queries/mutations (`triggerProcessing`, `processingStatus.stageCounts`, `needsReview` with nullable `customer`/`candidates`/`evidence.audioUrl`, `transcripts.lines`, `customers`, `heatmap`, `dailySummaries`, `approveAllClear`, `selectCustomer`, `addCustomer`, `addCustomerLabel`), while keeping legacy `POST /api/upload/chunk` alive until P22.
- **Local-only ergonomics (non-blocking, tracked for P21/P22 dev tooling):** local `POST /v1/uploads` needs `SIGNER_SERVICE_ACCOUNT` (or a local signer flag in `main.go`), and `fake-gemini` can be extended with v4 Flash-Lite line-labeler / v4 day-extraction responses if running the full 5-service stack against `fake-gemini` locally.
