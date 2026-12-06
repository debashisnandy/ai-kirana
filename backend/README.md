# Voice Book Keeper — Backend (Go + GraphQL)

Accounts (execution-plan v3 §3.2): **no default or seeded account.** Shop owners sign in with
Google (`signInWithGoogle`) and create their shop with `registerShop` (Identity Platform ID
tokens, verified in `internal/identity`). The only password account is the agent's read-only
service account, created at start-up from `AGENT_EMAIL`, `AGENT_PASSWORD` (≥ 20 characters) and
`AGENT_SHOP_ID`; it may read that shop and never mutate. Locally, Google sign-in goes through the
Firebase Auth emulator (`IDENTITY_EMULATOR_HOST`, refused on Cloud Run); sign up an owner with
`scripts/dev-signup.sh <email> "<shop name>"`. A store persisted before v3 loses the old default
login at start-up. Passwords are PBKDF2-HMAC-SHA256 (600,000 iterations; stdlib only).

Run: `cd backend && go run ./cmd/server` → `:8080` (`PORT`, `JWT_SECRET`, `DATA_DIR`, `SARVAM_API_KEY` env). No external DB needed for MVP.

- GraphQL: `POST /graphql` (SDL: [schema.graphqls](internal/graph/schema.graphqls), matches [api-contract.md](../docs/api-contract.md) §4; `gqlgen.yml` for codegen — stdlib executor dispatches same SDL offline, run `go run github.com/99designs/gqlgen generate` when network available).
- REST: `POST /api/upload/chunk` (multipart: file/deviceId/shopId/chunkSeq/startedAt/durationSec/sampleRate/codec/checksum; 201 new / 200 duplicate / 409 checksum / 403 shop-device / 413 >10MB / 415 codec), `GET /healthz`.
- Providers: `SARVAM_API_KEY` set → RealSarvam (Saaras STT, LLM interface), else MockSarvam deterministic bn-IN/hi-IN/ta-IN fixtures (see [sample-transcripts](../docs/sample-transcripts/)).
- Processing: nightly 00:05 ticker + `triggerProcessing` mutation (idempotent per date, confidence <0.60 → needsReview).
- Postgres path: `internal/store.MemStore` behind `store.Store` interface — add a Postgres impl with tables shops/devices/audio_chunks/sessions/customers/khata_entries/demand_signals/feedback_entries/reports/chat_messages and migrations; no resolver changes needed.
- Audio: `data/audio/<shopId>/<date>/<chunkId>.<ext>` (filesystem store).

Test: `go vet ./... && go test ./...`
