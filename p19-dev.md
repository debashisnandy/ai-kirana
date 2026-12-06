# P19 — analysis-service: hand-off

**Status: ✅ Done (6 Dec 2026).** Branch `p19-analysis-service` (branched from `main` `3f40f86`).

## What was built

| Part | Files | Tests |
|---|---|---|
| Multi-chunk line-ID qualification (`QualifiedLineID("<chunk>:<line>")`) and ambiguity rejection in `BuildLineIndex` so repeated per-chunk `L0001` IDs across a shop day never collide | `backend/internal/evidence/evidence.go` | unit (`-race`, 79.4% package) |
| v4 day analysis (`BuildDay`, `ExtractDay`, `CheckDay`, `NumbersGrounded`, `SummaryFacts`, `DailySummary`, `ReportText`, `ChatFacts`): excludes redacted lines, requires `lineIds` + shopkeeper `confirmingLineId`, preserves P11 rules (brand names, credit cues, native script, no guessing, spelling-only hints), enforces code-only numbers (ADR-025) and grounded chat sources (ADR-026) | `backend/internal/llm/day.go` | unit (`-race`, 84.8% package) + live 4/4 golden fixtures (`-tags=live`) |
| `analysis-service` consumer (`day.ready` → GCS clean transcripts → read-only DB hints → extraction + daily summary → `analysis/<shop>/<date>/<run>.json` + `analysis.ready`) and read-only chat/hint SQL queries under `galla_analysis` forced RLS | `backend/cmd/analysis-service/service.go`, `main.go` | unit (`-race`) + Postgres 16 integration |
| Internal HTTP endpoints (`POST /internal/v1/chat`, `POST /internal/v1/report-text`) behind `X-Internal-Token` + public `/health` & `/healthz`, including script-based language detection and zero-LLM refusal when a shop has no data | `backend/cmd/analysis-service/http.go` | unit (`-race`) + Postgres 16 integration + P15 contract examples `i11-chat` & `i12-report-text` |

## Tests and gates

- **`docker compose --profile test run --rm --build backend-test` (Go 1.22, `-race`, `-cover`):** all 29 packages pass (`internal/evidence` 79.4%, `internal/llm` 84.8%, `cmd/analysis-service` 32.1% unit, monolith `cmd/server` 82.9%, plus all P15/P17/P18 packages and parity tests).
- **`docker compose --profile test run --rm --build backend-integration` (Postgres 16, Pub/Sub emulator, `fake-gcs-server`):** all integration packages pass, including `cmd/analysis-service`:
  - `galla_analysis` role verified **read-only** (INSERT/UPDATE/DELETE refused on `customers`, `khata_entries`, `demand_signals`, `daily_summaries`, `shops`);
  - forced RLS cross-shop isolation verified on hints and chat facts;
  - `POST /internal/v1/chat` (`i11-chat`) and `POST /internal/v1/report-text` (`i12-report-text`) validated against the frozen P15 v4 JSON Schemas;
  - empty shop returns a localized no-data refusal with `sources: []` and zero LLM calls;
  - `HandleDayReady` loads Postgres hints under `galla_analysis`, writes `analysis/<shop>/<date>/<run>.json`, and publishes schema-valid `analysis.ready` (`e07-analysis-ready`).
- **Live golden fixtures (`GOOGLE_CLOUD_PROJECT=build-with-gemini-516904 go test -tags=live -run Live -v -count=1 ./internal/llm/`):**
  - v3 `TestLive_GoldenFixtures_ExtractMatchesExpected`: **4/4 PASS** (`bn-credit-ramesh`, `hi-credit-suresh`, `hi-unclear-amount`, `no-speech`).
  - v4 `TestLive_GoldenFixtures_ExtractDayMatchesExpected`: **4/4 PASS** — every proposal passed `evidence.CheckLines`, cited valid `line_ids`, and identified the exact shopkeeper `confirming_line_id` (`bn-credit-ramesh`: `L0002`, `hi-credit-suresh`: `L0004`, `hi-unclear-amount`: `L0002` with `amount=null`, `no-speech`: 0 calls).
- **Docker `service-static` build:** `docker build --target service-static --build-arg SERVICE=analysis-service backend` succeeds cleanly (distroless static, non-root).
- `go vet ./...`, `go vet -tags=integration ./cmd/analysis-service/...`, `go vet -tags=live ./internal/llm/...`, and `gofmt` are clean.

## Notes for next phases

- **P20 (`api-gateway`)** calls `POST http://analysis-service:8080/internal/v1/chat` with `X-Internal-Token` and persists the returned chat turn in `chat_messages` (since `analysis-service` intentionally has no DB write access).
- **P22 (end-to-end GKE smoke & regression)** exercises `day.ready` → `analysis-service` → `analysis.ready` → `record-service` with the 4 real `audio-sample/` clips.
- Also re-tested P15 at the start of P19 (`go test -count=1` on all 9 P15 packages: 9/9 pass; recorded in [p15-dev.md](p15-dev.md)).
