# Voice Book Keeper — Backend (Go + GraphQL)

Seed: `owner@mondal.store` / `demo1234`, shop `shop-1`, device `device-1`.

Run: `cd backend && go run ./cmd/server` → `:8080` (`PORT`, `JWT_SECRET`, `DATA_DIR`, `SARVAM_API_KEY` env). No external DB needed for MVP.

- GraphQL: `POST /graphql` (SDL: [schema.graphqls](internal/graph/schema.graphqls), matches [api-contract.md](../docs/api-contract.md) §4; `gqlgen.yml` for codegen — stdlib executor dispatches same SDL offline, run `go run github.com/99designs/gqlgen generate` when network available).
- REST: `POST /api/upload/chunk` (multipart: file/deviceId/shopId/chunkSeq/startedAt/durationSec/sampleRate/codec/checksum; 201 new / 200 duplicate / 409 checksum / 403 shop-device / 413 >10MB / 415 codec), `GET /healthz`.
- Providers: `SARVAM_API_KEY` set → RealSarvam (Saaras STT, LLM interface), else MockSarvam deterministic bn-IN/hi-IN/ta-IN fixtures (see [sample-transcripts](../docs/sample-transcripts/)).
- Processing: nightly 00:05 ticker + `triggerProcessing` mutation (idempotent per date, confidence <0.60 → needsReview).
- Postgres path: `internal/store.MemStore` behind `store.Store` interface — add a Postgres impl with tables shops/devices/audio_chunks/sessions/customers/khata_entries/demand_signals/feedback_entries/reports/chat_messages and migrations; no resolver changes needed.
- Audio: `data/audio/<shopId>/<date>/<chunkId>.<ext>` (filesystem store).

Test: `go vet ./... && go test ./...`
