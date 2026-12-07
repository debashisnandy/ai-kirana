# Voice Book Keeper — API & Feature Contract

> **Version:** 1.0 (Agreement Step — pre-code) · **Status:** LOCKED for MVP build
> **Source of truth:** the first product plan, `plan.md` v1.0 (§14 Resolved Decisions), plus the locked decisions in this document. `plan.md` was removed from the repository on 7 Dec 2026; read it with `git show da54c17:plan.md`. The current product scope and design are in [architecture.md](../architecture.md). If this contract and the plan conflict, this contract wins for implementation details.
> **Agreed by:** Member 1 (Frontend Design) + Member 3 (Backend) — joint agreement, single contract, no parallel variants.
> **Rule:** No app code is written against an API not in this file. Changing a type/field here requires updating this file first.

---

## 0. Locked Decisions (do not re-litigate)

| # | Decision | Locked value |
|---|---|---|
| 1 | Scope | **Full MVP** — all of F1–F5 below. No reduced/skeleton variant. |
| 2 | AI provider | **Sarvam AI cloud-first, Mock-first for dev.** Real Sarvam is called **only if `SARVAM_API_KEY` is present** in the backend env; otherwise a deterministic Mock provider runs (see §6). One vendor when real: Saaras STT + Sarvam LLM + Mayura Translate. |
| 3 | Shops / auth | **Single shop, simple JWT login** (email/phone + password → JWT). Data model stays multi-shop ready (`shopId` everywhere). Dashboard-only reports — no WhatsApp/PDF in MVP. |
| 4 | Frontend | **Vite + React + TypeScript**, **SCSS with BEM** naming, **3D-looking design** (CSS perspective/transform/shadows/gradients — not WebGL by default), **GSAP only if needed** (micro-interactions/entrance; not a hard dependency). |
| 5 | Backend | **Go + GraphQL via gqlgen** (preferred). REST only for binary chunk upload + health. |
| 6 | Layout | **`frontend/` and `backend/` are separate top-level folders.** No monorepo tooling in MVP. Shared contract is this file + `backend/internal/graph/schema.graphqls` once generated (must stay in sync with §4). |
| 7 | Audio | Device Simulator (browser mic) records **30–60 s chunks** (or silence > 3 s). Chunks upload via REST; all data reads/writes via GraphQL. |
| 8 | Processing | **Nightly 00:05 local (shop timezone)** + on-demand **Process Now** (`triggerProcessing`). Batch only — no streaming STT. |
| 9 | Trust | Every extracted row carries **excerpt + confidence + session link**. `confidence < 0.60` → **Needs Review**, never auto-enters the confirmed ledger. Chat can suggest, never auto-edit khata. |

---

## 1. Feature Sequence (ONE agreed order)

Build in this order. A feature is not started until the previous feature's QA criteria (§8) pass. F2–F3 share the processing pipeline but are delivered separately so STT can be demoed before extraction exists.

| Order | Feature | Delivers (user-visible) | Depends on | Demo gate |
|---|---|---|---|---|
| **F1** | **Scaffold + Device Simulator** | Running `frontend/` + `backend/` skeletons, login, Device page: mic record/stop, 30–60 s chunking, local chunk list, shop open/close toggle, status pill (Recording/Uploading/Idle) | — | Owner can log in and record chunks locally in the browser |
| **F2** | **Ingest + Transcript** | REST chunk upload → server stores chunks → nightly/Process-Now job → Mock (or real) Saaras STT → transcript stored + Transcript viewer per session/date | F1 | Uploaded day can be processed on demand and its transcript read back via GraphQL |
| **F3** | **Khata / Demand / Feedback (extraction)** | LLM (mock/real) extraction per session → khata entries, demand signals, feedback entries, each with excerpt + confidence; Needs-Review inbox; Khata/Demand/Feedback pages; mark-paid / confirm / dismiss | F2 | A processed session yields reviewable khata/demand/feedback; owner can confirm, dismiss, mark paid |
| **F4** | **Reports + Improvement Score + Dashboard** | Daily/Weekly/Monthly aggregation, Improvement Score (0–100 with factor breakdown), Dashboard home (today at a glance), Reports page with period tabs + score chart | F3 | Dashboard and each report period render from real extracted data (mock data acceptable in dev) |
| **F5** | **AI Chat + Settings** | Grounded AI Chat (answers from shop's own structured data + transcript excerpts, in owner's language), Settings page (shop profile, preferred language, device labels, schedule). Settings' data fields exist from F1; F5 completes the page + chat | F4 | Owner can ask a shop question and get a grounded answer citing shop data; settings persist |

**Out of sequence / not in MVP:** real Uno/ESP firmware, live/streaming transcription, POS/payments, native mobile app, WhatsApp/PDF export, speaker diarization beyond owner-vs-customer heuristic, multi-shop onboarding UI, TTS (Bulbul). See `plan.md` §4.

**Cross-cutting from day one (not separate features):** JWT auth (§7) ships in F1; `shopId` scoping on every query/mutation; idempotent processing (re-running a date overwrites/re-derives that date's outputs, never duplicates); audio retained 30 days then deletable.

---

## 2. System Shape (agreed)

```
Browser (Device Simulator + Dashboard)
  ├─ MediaRecorder → 30–60s chunks (IndexedDB/in-memory queue)
  ├─ REST  POST /api/upload/chunk        → backend ingest (binary)
  └─ GraphQL POST /graphql (JWT Bearer)  → all data, chat, Process Now
Backend (Go)
  ├─ ingest/   chunk store (filesystem now, S3 later) + audio_chunks rows
  ├─ jobs/     cron 00:05 shop-tz + triggerProcessing → pipeline:
  │              RECEIVED chunks → join/normalise (16kHz mono WAV)
  │              → stt.Provider (Mock | Sarvam Saaras) → sessions.transcript
  │              → extract (LLM Provider) → khata / demand / feedback rows
  │              → report/ aggregate → reports + improvement_score
  └─ chat/     LLM Provider + shop-data context (last 30 days)
DB: PostgreSQL (structured) · Audio: local FS (`backend/data/audio/`) in MVP
```

GraphQL is for **data, never blobs**. Audio bytes move only over the REST endpoint in §5.

---

## 3. Conventions

- **IDs:** opaque string IDs (`ID`), server-generated (UUID). Frontend never constructs IDs except client chunk `clientChunkId` for dedupe display.
- **Time:** `DateTime` = RFC 3339 UTC on the wire; `Date` = `YYYY-MM-DD` in the shop's timezone. `startedAt` on a chunk is the device's local capture time sent as UTC.
- **Money:** `amount: Float` in INR (₹), nullable — the LLM must never invent an amount; absent spoken amount stays `null`.
- **Language codes:** Sarvam/BCP-47 codes (`bn-IN`, `hi-IN`, `ta-IN`, `te-IN`, `kn-IN`, `ml-IN`, `mr-IN`, `gu-IN`, `pa-IN`, `or-IN`, `as-IN`, `en-IN`) or `unknown` for auto-detect. Stored on `Session.language` after STT.
- **Confidence:** `Float` 0.0–1.0 on every extracted row. Threshold constant `NEEDS_REVIEW_THRESHOLD = 0.60`, shared by backend (sets `needsReview`) and frontend (badges it) — defined once, referenced by both.
- **Errors:** GraphQL errors use `errors[].message` (human) + `errors[].extensions.code` (machine: `UNAUTHENTICATED`, `FORBIDDEN`, `NOT_FOUND`, `BAD_USER_INPUT`, `CONFLICT`, `INTERNAL`). REST errors use the JSON shape in §5.4.
- **Pagination:** lists return full arrays in MVP (single shop, bounded days). No cursor pagination until a list demonstrably exceeds ~500 rows.
- **Auth header:** `Authorization: Bearer <JWT>` on every GraphQL request and every REST upload (see §7).

---

## 4. GraphQL Contract (draft — becomes `schema.graphqls`)

This is the single agreed schema. gqlgen generates Go types from it; the frontend generates/maintains typed operations in `frontend/src/graphql/` against the identical SDL. Renaming a field here is a breaking change for both sides.

### 4.1 Scalars & enums

```graphql
scalar Date        # YYYY-MM-DD (shop timezone)
scalar DateTime    # RFC 3339 UTC
scalar JSON        # report payload / khata items passthrough (typed on frontend per usage)

enum Period { DAILY WEEKLY MONTHLY }
enum ExtractionKind { KHATA DEMAND FEEDBACK }
enum KhataEntryType { CREDIT PAYMENT }
enum FeedbackCategory { QUALITY PRICE SERVICE CLEANLINESS OTHER }
enum Sentiment { POSITIVE NEUTRAL NEGATIVE }
enum ChunkStatus { RECEIVED STORED PROCESSING DONE FAILED }
enum SessionStatus { PENDING TRANSCRIBING TRANSCRIBED EXTRACTING DONE FAILED }
enum JobState { IDLE RUNNING DONE FAILED }
enum DemandStatus { OPEN FULFILLED DISMISSED }
```

### 4.2 Types

```graphql
type Shop {
  id: ID!
  name: String!
  ownerName: String!
  preferredLanguage: String!          # Sarvam code or "unknown" (auto-detect)
  timezone: String!                    # IANA, e.g. "Asia/Kolkata"
  createdAt: DateTime!
  devices: [Device!]!
}

type Device {
  id: ID!
  shopId: ID!
  label: String!                       # "Counter", "Hot Corner 1"
  lastSeenAt: DateTime
  chunkCount: Int!
}

type AudioChunk {
  id: ID!
  deviceId: ID!
  shopId: ID!
  chunkSeq: Int!
  startedAt: DateTime!
  durationSec: Float!
  sampleRate: Int!
  codec: String!                       # "audio/webm" | "audio/wav" | "audio/ogg"
  checksum: String!                    # sha256 hex of the bytes
  status: ChunkStatus!
  createdAt: DateTime!
}

type Session {
  id: ID!
  shopId: ID!
  deviceId: ID
  date: Date!                          # shop-local day this session belongs to
  startedAt: DateTime
  audioChunkIds: [ID!]!
  transcript: String                   # null until TRANSCRIBED
  language: String                     # detected Sarvam code, null until STT
  status: SessionStatus!
  excerptAudioPath: String             # owner playback (relative, auth-gated), nullable
}

type Customer {
  id: ID!
  shopId: ID!
  name: String!                        # verbatim spoken name, e.g. "Ramesh-da"
  phone: String
  totalDue: Float!                     # computed: sum(CREDIT) - sum(PAYMENT), confirmed rows only
}

type KhataItem { name: String!, quantity: String, unitPrice: Float }

type KhataEntry {
  id: ID!
  shopId: ID!
  customer: Customer!
  sessionId: ID!
  items: [KhataItem!]!
  amount: Float                        # null if not spoken
  type: KhataEntryType!
  dueHint: String                      # "masher seshe", "next week", verbatim; nullable
  excerpt: String!                     # transcript slice this row came from
  confidence: Float!
  needsReview: Boolean!                # confidence < 0.60 or owner-flagged
  confirmed: Boolean!                  # owner-confirmed or above threshold
  paidAmount: Float                    # set by markKhataPaid; null = unpaid
  createdAt: DateTime!
}

type DemandSignal {
  id: ID!
  shopId: ID!
  itemName: String!                    # verbatim, e.g. "Horlicks"
  count: Int!                          # aggregated asks in the queried period
  status: DemandStatus!
  excerpt: String!
  confidence: Float!
  needsReview: Boolean!
  firstSeenAt: DateTime!
  lastSeenAt: DateTime!
  sessionId: ID!
}

type FeedbackEntry {
  id: ID!
  shopId: ID!
  category: FeedbackCategory!
  sentiment: Sentiment!
  text: String!                        # normalised summary
  excerpt: String!                     # verbatim transcript slice
  confidence: Float!
  needsReview: Boolean!
  sessionId: ID!
  createdAt: DateTime!
}

type ScoreFactor { key: String!, label: String!, weight: Float!, value: Float! }  # value 0..100

type Report {
  id: ID!
  shopId: ID!
  period: Period!
  periodStart: Date!
  periodEnd: Date!
  payload: JSON!                       # { totalKhataGiven, totalRecovered, topDemand:[], feedbackThemes:[], cost: {...} }
  improvementScore: Float!             # 0..100
  scoreBreakdown: [ScoreFactor!]!     # sentimentTrend .30, repeatComplaintReduction .25,
                                       # demandFulfilment .20, khataRecovery .15, volumeTrend .10
  generatedAt: DateTime!
}

type Dashboard {
  shopId: ID!
  date: Date!
  totalKhataGivenToday: Float!
  totalRecoveredToday: Float!
  openDuesCount: Int!
  topDemand: [DemandSignal!]!         # top 5 by count today
  latestFeedback: [FeedbackEntry!]!    # latest 5
  needsReviewCount: Int!
  improvementScore: Float
  lastJob: JobStatus
}

type CustomerDue {
  customer: Customer!
  totalDue: Float!
  lastEntryAt: DateTime
  entryCount: Int!
}

type JobStatus {
  id: ID!
  shopId: ID!
  date: Date!
  state: JobState!
  stage: String                        # "stt" | "extract" | "report" | null
  processedChunks: Int!
  totalChunks: Int!
  message: String
  startedAt: DateTime
  finishedAt: DateTime
}

type ChatMessage {
  id: ID!
  shopId: ID!
  role: String!                        # "user" | "assistant"
  content: String!
  language: String
  citedSessionIds: [ID!]!              # grounding: sessions/excerpts the answer drew on (may be [])
  createdAt: DateTime!
}

type AuthPayload { token: String!, shop: Shop!, expiresAt: DateTime! }
type User { id: ID!, email: String!, shopId: ID! }
```

### 4.3 Queries

```graphql
type Query {
  me: User
  shop(id: ID!): Shop
  dashboard(shopId: ID!, date: Date!): Dashboard!
  devices(shopId: ID!): [Device!]!
  chunks(shopId: ID!, date: Date!): [AudioChunk!]!
  sessions(shopId: ID!, date: Date!): [Session!]!
  session(id: ID!): Session
  transcripts(shopId: ID!, date: Date!): [Session!]!        # sessions with transcript != null
  khataLedger(shopId: ID!, from: Date, to: Date, needsReviewOnly: Boolean): [KhataEntry!]!
  customerDues(shopId: ID!): [CustomerDue!]!
  demandBoard(shopId: ID!, period: Period!, date: Date!): [DemandSignal!]!
  feedbackBoard(shopId: ID!, period: Period!, date: Date!): [FeedbackEntry!]!
  needsReview(shopId: ID!): [KhataEntry!]!                   # + demand/feedback surfaced via their boards with needsReviewOnly-style filtering where applicable
  report(shopId: ID!, period: Period!, date: Date!): Report
  reports(shopId: ID!, period: Period!): [Report!]!
  improvementScore(shopId: ID!, period: Period!, date: Date!): Report
  processingStatus(shopId: ID!, date: Date!): JobStatus
  chatHistory(shopId: ID!, limit: Int): [ChatMessage!]!
}
```

Notes: `transcripts` is kept for parity with `plan.md` §8; `sessions` is the fuller form. Both must be implemented (no alias drift — one resolver, two field names). `improvementScore` returns the `Report` for that period so score + breakdown travel together.

### 4.4 Mutations

```graphql
input UpdateShopInput {
  name: String
  ownerName: String
  preferredLanguage: String
  timezone: String
}

type Mutation {
  login(email: String!, password: String!): AuthPayload!                 # only unauthenticated mutation
  registerDevice(shopId: ID!, label: String!): Device!
  createUploadSession(deviceId: ID!): ID!                                # groups a burst; REST upload also works without it (server groups by shop-day)
  markKhataPaid(khataEntryId: ID!, amount: Float): KhataEntry!           # amount null = paid in full
  confirmExtraction(id: ID!, kind: ExtractionKind!): Boolean!            # owner accepts a needs-review row into the ledger/board
  dismissExtraction(id: ID!, kind: ExtractionKind!): Boolean!             # owner rejects it (row retained, flagged dismissed, excluded from totals)
  updateKhataEntry(id: ID!, amount: Float, dueHint: String): KhataEntry! # owner correction; sets confirmed = true
  setDemandStatus(id: ID!, status: DemandStatus!): DemandSignal!
  triggerProcessing(shopId: ID!, date: Date!): JobStatus!                # "Process Now" + nightly job share this path; idempotent per date
  sendChatMessage(shopId: ID!, message: String!): ChatMessage!           # returns the assistant message; user message persisted server-side
  updateShopSettings(shopId: ID!, input: UpdateShopInput!): Shop!
  deleteSession(id: ID!): Boolean!                                       # owner deletes a session + its audio (privacy)
}
```

### 4.5 Subscriptions (optional in MVP)

`processingStatus` polling via Query is the MVP mechanism (refetch every 3–5 s while `state = RUNNING`). A gqlgen subscription `processingStatus(shopId: ID!): JobStatus!` may be added behind the same resolver without changing the types above; the frontend must not depend on it.

### 4.6 Frontend operation names (agreed)

One operation per screen concern, in `frontend/src/graphql/`: `GetDashboard`, `GetKhataLedger`, `GetCustomerDues`, `GetDemandBoard`, `GetFeedbackBoard`, `GetNeedsReview`, `GetReports`, `GetTranscripts`, `GetChatHistory`, `Login`, `RegisterDevice`, `TriggerProcessing`, `MarkKhataPaid`, `ConfirmExtraction`, `DismissExtraction`, `SendChatMessage`, `UpdateShopSettings`. No anonymous operations.

---

## 5. REST Chunk-Upload Contract

GraphQL never carries audio bytes. This is the only binary endpoint in MVP (plus `GET /healthz`).

### 5.1 Endpoint

```
POST /api/upload/chunk
Content-Type: multipart/form-data
Authorization: Bearer <JWT>
```

### 5.2 Form fields

| Field | Type | Required | Notes |
|---|---|---|---|
| `file` | file part | yes | The chunk bytes. Browser: `audio/webm` (MediaRecorder default); server normalises to 16 kHz mono WAV before STT. Max **10 MB** per chunk (≈60 s is far below this; limit guards abuse). |
| `deviceId` | string | yes | Must belong to the JWT's shop, else `403`. |
| `shopId` | string | yes | Must equal the JWT's `shopId`, else `403`. Sent explicitly so the future hardware client (device token) uses the same shape. |
| `chunkSeq` | int | yes | Monotonic per device per shop-day, starting at 0 or 1 (device's choice, consistent within a day). |
| `startedAt` | string (RFC 3339) | yes | Capture start time from the device clock. |
| `durationSec` | float | yes | Actual recorded duration (30–60 nominal; shorter final chunk allowed). |
| `sampleRate` | int | yes | e.g. `48000` (browser) — server resamples; value is recorded, not trusted for decoding. |
| `codec` | string | yes | MIME of `file`, e.g. `audio/webm;codecs=opus` — server stores the base type. |
| `checksum` | string | yes | `sha256` hex of the file bytes, computed client-side. Server recomputes and compares. |
| `uploadSessionId` | string | no | From `createUploadSession`; if absent the server groups by (shop, shop-local date of `startedAt`). |
| `clientChunkId` | string | no | Client-generated UUID for optimistic UI reconciliation; echoed back, not a server ID. |

### 5.3 Success responses

- **New chunk — `201 Created`:**
  ```json
  { "chunkId": "uuid", "status": "RECEIVED", "chunkSeq": 12, "clientChunkId": "uuid-or-null", "duplicate": false }
  ```
  Server side effects: bytes written to `backend/data/audio/<shopId>/<date>/<chunkId>.<ext>`, one `audio_chunks` row (`status = RECEIVED`), `devices.last_seen_at` updated. The client may now delete its local copy.
- **Duplicate — `200 OK`** (same `deviceId` + `chunkSeq` + shop-day **with the same bytes**, or same `checksum` for that device/day): returns the existing `chunkId` with `"duplicate": true`. **Not an error** — safe to retry uploads blindly. No second row, no second file.

### 5.4 Error responses

All errors: `{ "error": { "code": "...", "message": "..." } }` with these codes/statuses:

| HTTP | `code` | When |
|---|---|---|
| 400 | `BAD_REQUEST` | Missing/invalid field, unparseable `startedAt`, `durationSec <= 0` |
| 401 | `UNAUTHENTICATED` | Missing/expired/invalid JWT |
| 403 | `FORBIDDEN` | `shopId`/`deviceId` not owned by the JWT's shop |
| 409 | `CHECKSUM_MISMATCH` | Recomputed sha256 ≠ `checksum` (client should re-send the chunk, not a new seq) |
| 409 | `CHUNK_CONFLICT` | Same `deviceId` + `chunkSeq` + shop-day already stored with **different** bytes. Not an acknowledgement: the client keeps the chunk and alerts (prototype v1, §11.2) |
| 413 | `TOO_LARGE` | File > 10 MB |
| 415 | `UNSUPPORTED_CODEC` | Codec outside `audio/webm`, `audio/wav`, `audio/ogg`, `audio/mpeg` |
| 500 | `INTERNAL` | Storage/DB failure — client retries with backoff |

### 5.5 Client upload behaviour (frontend `lib/` contract)

1. Record with `MediaRecorder`; slice a new chunk every **30–60 s** (default 45 s) or on silence > 3 s if VAD is available; the final partial chunk on Stop is uploaded too.
2. Queue chunks locally (IndexedDB/in-memory) **before** upload; upload sequentially with exponential backoff (1 s → 30 s cap); only delete the local copy after `201`/`200`.
3. Compute `checksum` (SHA-256) before sending; on `409` re-send the same bytes/seq once, then surface an error in the chunk list.
4. Status pill derives from queue state: any chunk recording → `Recording`; queue non-empty & uploading → `Uploading`; else `Idle`. Shop-open toggle OFF stops recording and drains the queue.

### 5.6 Other REST

| Endpoint | Auth | Response |
|---|---|---|
| `GET /healthz` | none | `200 { "status": "ok" }` |
| `POST /graphql` | Bearer (except `login`) | gqlgen handler |
| `GET /audio/:sessionId` (excerpt playback) | Bearer | Streams the session's normalised audio; `404` after deletion/retention expiry. Exact path finalised in F3 when playback ships; the GraphQL field is `Session.excerptAudioPath`. |

---

## 6. Sarvam Mock Interface (Backend)

One provider seam for all AI. **Selection rule (locked):** `SARVAM_API_KEY` present & non-empty in the backend env → real Sarvam clients; otherwise → deterministic mocks. No other flag. The frontend never knows or cares which is active, except a dev-only badge may read `processingStatus.message`/health info — product UI must behave identically either way.

### 6.1 Go interfaces (`backend/internal/...`)

```go
// internal/stt/stt.go
package stt

type TranscriptResult struct {
    Text     string  // full transcript text
    Language string  // detected Sarvam code, e.g. "bn-IN"
    // Raw holds the provider's raw response for caching/re-extraction; mocks store the fixture id.
    Raw json.RawMessage
}

type Provider interface {
    // Transcribe normalises+transcribes one session's joined audio.
    // audioPath is a local WAV path; languageHint is the shop preference or "unknown".
    Transcribe(ctx context.Context, audioPath string, languageHint string) (TranscriptResult, error)
}

// internal/extract/extract.go
package extract

type ExtractedKhata struct {
    CustomerName string     `json:"customerName"`
    Items        []KhataItem `json:"items"`
    Amount       *float64   `json:"amount"`   // nil = not spoken, never invented
    Type         string     `json:"type"`     // CREDIT | PAYMENT
    DueHint      *string    `json:"dueHint"`
    Excerpt      string     `json:"excerpt"`
    Confidence   float64    `json:"confidence"`
}
type ExtractedDemand struct {
    ItemName   string  `json:"itemName"`
    Excerpt    string  `json:"excerpt"`
    Confidence float64 `json:"confidence"`
}
type ExtractedFeedback struct {
    Category   string  `json:"category"`   // QUALITY|PRICE|SERVICE|CLEANLINESS|OTHER
    Sentiment  string  `json:"sentiment"`  // POSITIVE|NEUTRAL|NEGATIVE
    Text       string  `json:"text"`
    Excerpt    string  `json:"excerpt"`
    Confidence float64 `json:"confidence"`
}
type ExtractionResult struct {
    Khata    []ExtractedKhata    `json:"khata"`
    Demand   []ExtractedDemand   `json:"demand"`
    Feedback []ExtractedFeedback `json:"feedback"`
}

type LLMProvider interface {
    Extract(ctx context.Context, transcript string, language string) (ExtractionResult, error)
    Chat(ctx context.Context, systemContext string, history []ChatTurn, message string) (ChatReply, error)
}

// internal/translate (used where reports need normalisation; mock = passthrough)
// Translate(ctx, text, sourceLang, targetLang) (string, error)
```

Extraction output is **schema-validated in Go**; invalid JSON → one retry, then the session is flagged `FAILED` at the extract stage (transcript retained, owner can re-run Process Now). `confidence < 0.60` → `needsReview = true`, excluded from `totalDue`/report totals until `confirmExtraction`.

### 6.2 Mock behaviour (deterministic — this is a contract, not a stub)

- **`MockSTTProvider`:** does not decode audio. It selects a fixture transcript by a stable hash of (file checksum + chunkSeq set), so the **same audio always yields the same transcript** (re-runs are idempotent and demos are reproducible). It cycles/keys over the sample set in `docs/sample-transcripts/` covering at least **Bengali (`bn-IN`), Hindi (`hi-IN`), and one code-mixed Banglish/Hinglish** conversation, each containing a khata line, a stock-out demand, and a feedback line drawn from `plan.md` §1 examples (e.g. Ramesh-da khata, Horlicks demand, chini quality complaint). Language returned = the fixture's language; if `languageHint != "unknown"` and a fixture exists for that hint, it is preferred.
- **`MockLLMProvider` (extract):** rule/fixture-based extraction over the mock transcripts (keyword/name patterns + the fixture's known structure) returning the same `ExtractionResult` shape with realistic excerpts and a **spread of confidences** — including at least one `< 0.60` item per sample set so Needs-Review is exercised in every demo. Same transcript in → same result out.
- **`MockLLMProvider` (chat):** answers from the shop-data context it is handed (dues/demand/feedback aggregates) with templated, language-matched responses; cites the session IDs present in its context. It never fabricates a customer/amount not present in the context — if the context lacks the answer, it says so.
- **Real providers (`SarvamSTTProvider`, `SarvamLLMProvider`):** Saaras for STT (`language_code` = hint or `unknown` auto-detect, WAV 16 kHz mono, raw response cached on the session), Sarvam LLM for extract/chat with the strict-JSON extraction prompt (preserve spoken names/items verbatim, never invent amounts), Mayura for translate where needed. Same interfaces, same result types — swapping is an env change, not a code change at call sites.

### 6.3 Pipeline statuses (shared vocabulary)

Chunk: `RECEIVED → STORED → PROCESSING → DONE | FAILED`. Session: `PENDING → TRANSCRIBING → TRANSCRIBED → EXTRACTING → DONE | FAILED`. Job: `IDLE → RUNNING (stage: stt|extract|report) → DONE | FAILED`. Every stage transition is persisted, so a failed night re-runs idempotently from `triggerProcessing` without duplicating entries (extraction for a date deletes/re-derives that date's unconfirmed AI rows; owner-confirmed/paid rows are never overwritten).

---

## 7. Folder Structures & Auth

### 7.1 Repository layout (agreed — extends plan.md §6)

```
voice-book-keeper/
|-- README.md                       # setup & demo script (F1)
|-- docs/
|   |-- api-contract.md             # THIS FILE
|   |-- demo-script.md              # F5 / hardening
|   `-- sample-transcripts/         # bn/hi/code-mixed fixtures for Mock STT
|-- backend/                        # Go + gqlgen (separate module)
`-- frontend/                       # Vite React TS (separate app)
```

### 7.2 Backend -- Go + gqlgen

```
backend/
|-- go.mod                          # module voice-book-keeper/backend
|-- gqlgen.yml                      # schema: internal/graph/schema.graphqls -> generated/
|-- cmd/server/main.go              # entrypoint: HTTP server + nightly worker (same binary, MVP)
|-- internal/
|   |-- graph/
|   |   |-- schema.graphqls         # MUST match S4 of this contract
|   |   |-- generated/              # gqlgen output (committed-or-generated per gqlgen.yml; never hand-edited)
|   |   |-- resolver.go             # root resolver + DI wiring
|   |   |-- model/                  # gqlgen models (generated/custom)
|   |   `-- resolvers/              # one file per domain: shop, khata, demand, feedback, report, chat, device, job
|   |-- auth/                       # JWT issue/verify, password hash (bcrypt), middleware
|   |-- ingest/                     # REST POST /api/upload/chunk, checksum, dedupe, file store
|   |-- stt/                        # Provider interface; mock_stt.go, sarvam_stt.go
|   |-- extract/                    # LLMProvider interface; mock_llm.go, sarvam_llm.go, prompt + JSON validation
|   |-- report/                     # daily/weekly/monthly aggregation + improvement score
|   |-- chat/                       # grounded chat: context builder (last 30d) + LLM call
|   |-- store/                      # PostgreSQL repos + DB pool (shops, devices, chunks, sessions, khata, demand, feedback, reports, chat)
|   |-- jobs/                       # cron 00:05 shop-tz scheduler + Process-Now pipeline (idempotent)
|   `-- config/                     # env loading (PORT, DATABASE_URL, JWT_SECRET, SARVAM_API_KEY?)
|-- migrations/                     # SQL migrations, numbered; shops/devices/audio_chunks/sessions/customers/khata_entries/demand_signals/feedback_entries/reports/chat_messages
|-- data/audio/                     # gitignored runtime audio store (FS now, S3 later behind ingest interface)
|-- .env.example                    # PORT, DATABASE_URL, JWT_SECRET, SARVAM_API_KEY= (empty = mock), SHOP_TIMEZONE
`-- docker-compose.yml              # optional dev: postgres only (or app+postgres); location agreed here, not repo root
```

Rules: resolvers never call Sarvam directly -- only stt.Provider / extract.LLMProvider. jobs/ is the only caller of the full pipeline; triggerProcessing and the cron share one RunPipeline(shopId, date). Store layer owns SQL; no SQL in resolvers.

### 7.3 Frontend -- Vite React TypeScript + SCSS (BEM)

```
frontend/
|-- package.json                    # vite, react, typescript; gsap ONLY if needed; graphql client: urql or apollo (one, picked in F1, recorded in README)
|-- vite.config.ts
|-- index.html
`-- src/
    |-- main.tsx
    |-- App.tsx                     # router + auth guard
    |-- pages/                      # one folder/file per route
    |   |-- DeviceSimulatorPage.tsx # /device
    |   |-- DashboardPage.tsx       # /
    |   |-- KhataPage.tsx           # /khata (ledger + needs-review inbox + customer dues)
    |   |-- DemandPage.tsx          # /demand
    |   |-- FeedbackPage.tsx        # /feedback
    |   |-- ReportsPage.tsx         # /reports (DAILY/WEEKLY/MONTHLY tabs)
    |   |-- ChatPage.tsx            # /chat
    |   |-- SettingsPage.tsx        # /settings
    |   `-- LoginPage.tsx           # /login
    |-- components/                 # shared UI; one .tsx + one .scss per component
    |   |-- AppShell/  ScoreCard/  NeedsReviewCard/  ChunkList/  StatusPill/ ...
    |-- graphql/                    # operations (.graphql or typed ts) + generated types + client setup
    |-- lib/
    |   |-- recorder.ts             # MediaRecorder chunking 30-60s, VAD/silence split
    |   |-- uploader.ts             # queue, sha256 checksum, REST upload + backoff (S5.5)
    |   |-- auth.ts                 # JWT storage, Authorization header, logout on 401
    |   `-- dates.ts                # shop-timezone Date handling
    `-- styles/
        |-- main.scss               # entry: imports below in order
        |-- _variables.scss         # colour, depth/shadow, radius, spacing tokens
        |-- _base.scss              # reset, typography (multilingual-safe font stack)
        `-- _utilities.scss
```

**Styling rules (locked):** SCSS with **BEM** -- block .device-simulator, element .device-simulator__chunk-list, modifier .status-pill--recording. One SCSS file per component/page, imported by that component; no global class soup; no CSS-in-JS; no Tailwind. **3D-looking design** via CSS only: layered shadows, perspective/translateZ card depth, gradient surfaces, pressed/raised button states -- no WebGL/three.js. **GSAP only if needed** for page/card entrance or score-counter animation; if unused, it is not installed. Mobile-first, large tap targets, bilingual labels (owner language + English) where plan.md requires it.

### 7.4 Auth (single shop, simple JWT -- locked)

- **Flow:** LoginPage -> GraphQL login(email, password) -> AuthPayload { token, shop, expiresAt }. Frontend stores token (memory + localStorage for refresh persistence), sends Authorization: Bearer <JWT> on GraphQL + REST. On 401 / UNAUTHENTICATED -> clear token, redirect /login.
- **Server:** Passwords bcrypt-hashed; JWT HS256 signed with JWT_SECRET, claims { sub: userId, shopId, exp }, 7-day expiry (MVP choice; refresh = re-login). gqlgen middleware verifies every operation except login and GET /healthz; resolvers read shopId from context and reject any shopId argument != claim with FORBIDDEN (defence-in-depth on top of resolver checks).
- **Seed:** one shop + one owner user created by seed/migration step documented in backend README (F1); no public signup, no OTP, no multi-shop onboarding in MVP.
- **Device access:** the Device Simulator page runs in the logged-in browser, so uploads reuse the owner JWT (no separate device token in MVP). registerDevice just labels a logical device (Counter / Hot Corner 1) under that shop. The REST field shape (S5.2) already carries deviceId/shopId so a future hardware device-token can slot in without changing the upload contract.
- **Privacy hooks (in contract now, UI in F3/F5):** deleteSession removes audio + transcript; audio retention default 30 days; no customer phone extraction unless spoken and owner-confirmed.

---

## 8. QA Acceptance Criteria (per feature)

A feature is DONE only when every box passes on a clean checkout using the documented setup. Mock mode (no SARVAM_API_KEY) is the default test environment; real-Sarvam checks are marked [real-only] and skipped without a key.

### F1 -- Scaffold + Device Simulator
- [ ] backend/ boots (Go server serves GET /healthz 200; POST /graphql answers login); frontend/ boots via Vite; README setup works from scratch.
- [ ] Seeded owner can login (wrong password rejected with BAD_USER_INPUT/UNAUTHENTICATED), JWT persists across refresh, logout/401 returns to /login.
- [ ] /device: mic permission denied shows a clear bilingual error and no crash; granted -> Record starts, chunks appear every 30-60s (a shorter final chunk on Stop), each with seq/startedAt/duration.
- [ ] Shop open/close toggle and status pill (Recording/Uploading/Idle) reflect real recorder/queue state; chunks survive a page refresh if IndexedDB queue is used (or limitation is documented in README).
- [ ] BEM SCSS compiles with no global-style leakage; pages render 3D-looking cards/buttons via CSS depth (no WebGL). GSAP absent unless an animation need is recorded.

### F2 -- Ingest + Transcript
- [ ] POST /api/upload/chunk with a valid chunk -> 201; row visible via chunks query; re-POST same deviceId+chunkSeq -> 200 duplicate:true, still one row/file.
- [ ] Bad checksum -> 409 CHECKSUM_MISMATCH; wrong-shop deviceId -> 403; no JWT -> 401; oversize -> 413.
- [ ] triggerProcessing (Process Now) runs the job; processingStatus moves RUNNING -> DONE with stage transitions; transcripts/sessions return a deterministic mock transcript (same chunks re-processed -> identical text, language in {bn-IN, hi-IN, code-mixed fixture}).
- [ ] Nightly path: job scheduled for 00:05 shop timezone (verified by config/log, not by waiting); manual and nightly runs share the idempotent pipeline -- running Process Now twice creates no duplicate sessions/entries.
- [ ] [real-only] With SARVAM_API_KEY set, a Bengali and a Hindi sample transcribe via Saaras with detected language stored; without the key the server logs mock mode and never calls the network for STT.

### F3 -- Khata / Demand / Feedback
- [ ] Processing a sample session yields at least one khata, one demand, one feedback row, each with non-empty excerpt, confidence 0..1, and a resolvable sessionId.
- [ ] A row with confidence < 0.60 appears in Needs-Review (needsReviewCount matches) and is excluded from customerDues totals until confirmExtraction; dismissExtraction removes it from boards/totals permanently; updateKhataEntry correction confirms it.
- [ ] markKhataPaid (full and partial amount) updates that customer's totalDue; PAYMENT-type entries reduce dues; amounts never appear that were not spoken (amount: null case exercised by a fixture).
- [ ] Khata/Demand/Feedback pages render real GraphQL data (no hard-coded lists); demand counts aggregate repeat asks of the same item; feedback shows category + sentiment.
- [ ] Excerpt playback (or transcript context view where audio is unavailable) lets the owner verify a row against its session.

### F4 -- Reports + Improvement Score + Dashboard
- [ ] report for DAILY/WEEKLY/MONTHLY each return period-correct aggregates matching the underlying khata/demand/feedback rows for that window (spot-checked against ledger queries).
- [ ] Improvement Score is 0..100 with scoreBreakdown factors summing (weights) to the S4.2 contract (.30/.25/.20/.15/.10) and every factor value in 0..100; empty-period report renders zero-state, not an error or NaN.
- [ ] Dashboard shows today's khata given/recovered, open dues count, top-5 demand, latest-5 feedback, needs-review count, and score -- all from GetDashboard, consistent with the detail pages for the same date.
- [ ] Reports page period tabs switch without stale data; re-running Process Now for a date refreshes that date's report idempotently.

### F5 -- AI Chat + Settings
- [ ] sendChatMessage returns a grounded assistant answer (e.g. "Ei soptaye sabcheye beshi ki chaichhe lok?" answers from the demand board data); citedSessionIds, when non-empty, resolve to real sessions.
- [ ] Chat never edits khata: asking it to change a due produces a suggestion/ refusal-to-auto-edit, and customerDues are unchanged afterwards; a question with no supporting shop data gets an explicit "not in your data" style answer (mock and real alike).
- [ ] chatHistory persists across refresh in order; answers render in the shop preferredLanguage where the provider supports it.
- [ ] Settings: name/ownerName/preferredLanguage/timezone persist via updateShopSettings and are reflected on reload and in subsequent processing (language hint honoured by the next Process Now run).
- [ ] Full demo walkthrough passes end-to-end in mock mode: login -> record/upload -> Process Now -> review khata -> dashboard/report -> chat answer -> settings change.

---

## 9. Data Model & Env (implementation reference)

PostgreSQL tables follow plan.md S7 -- shops, devices, audio_chunks, sessions, customers, khata_entries, demand_signals, feedback_entries, reports, chat_messages -- plus users (id, shop_id, email, password_hash) and jobs (for JobStatus persistence) required by S7.4. Every extracted row keeps excerpt + confidence + session link. khata_entries.items is jsonb matching KhataItem; reports.payload is jsonb matching Report.payload.

Backend env (.env.example, F1): PORT (default 8080), DATABASE_URL, JWT_SECRET (required, server refuses to boot without it), SARVAM_API_KEY (optional -- empty = mock), SHOP_TIMEZONE (default Asia/Kolkata). Frontend env: VITE_API_BASE_URL (default http://localhost:8080). Neither side hard-codes the other's URL/port outside env/config.

Improvement Score v1 formula (locked weights, plan.md S9): sentiment trend 30%, repeat-complaint reduction 25%, demand fulfilment rate 20%, khata recovery rate 15%, demand/feedback volume trend 10% -- always shipped with the per-factor breakdown.

---

## 10. Agreement

- ONE feature order: F1 -> F2 -> F3 -> F4 -> F5 (S1). ONE GraphQL contract: S4. Any change lands in this file first, then schema.graphqls + frontend operations are regenerated/updated to match.
- Audio moves only via S5 REST; everything else is GraphQL. Mock-vs-real Sarvam is a backend env decision (S6) invisible to the frontend contract.
- No app code exists yet by design: this document is the deliverable of the agreement step. F1 scaffolding starts only after this contract is accepted.

*Agreed: Member 1 (Frontend Design) -- Vite React TS, SCSS/BEM, 3D-looking UI, pages/lib/graphql as S7.3. Member 3 (Backend) -- Go + gqlgen, REST ingest, Sarvam mock/real seam, nightly + Process-Now pipeline as S7.2/S6.*

---

## 11. Prototype v1 contract (frozen 4 Dec 2026, hackathon build)

> **Status: frozen.** This section supersedes §6 (Sarvam mock) and any rule above that conflicts with it. Lanes A (backend/dashboard), C (Gemini Enterprise agent) and D (mobile) build against it in parallel (execution-plan §3). A change needs agreement from all three lanes.

### 11.1 Source of truth

The machine-readable contract is [`backend/internal/contract/examples/`](../backend/internal/contract/examples/): one JSON file per call with the request, an example response, `auth`, `readOnly` and `consumers`. The backend test `TestContract_ExamplesMatchServer_EndToEndWithFakeGemini` runs every file in order against the real handler and fails on any shape drift. Regenerate example responses only after an agreed change: `go test ./cmd/server -run TestContract -update`.

| # | Call | Kind | Auth | Read-only | Consumers |
|---|---|---|---|---|---|
| 01 | `GET /healthz` → `{status, mock, gemini}` | REST | no | yes | dashboard, mobile, agent |
| 02 | `login(email, password)` → `{token, expiresAt, shop}` (agent service account) | GraphQL mutation | no | — | agent |
| 03 | `POST /api/upload/chunk` (multipart) | REST | yes | no | dashboard, mobile |
| 04 | `triggerProcessing(shopId, date)` → `JobStatus` | GraphQL mutation | yes | no | dashboard, mobile |
| 05 | `needsReview(shopId)` → `[KhataEntry]` | GraphQL query | yes | yes | dashboard, mobile, agent |
| 06 | `transcripts(shopId, date)` → `[Session]` | GraphQL query | yes | yes | dashboard |
| 07 | `confirmExtraction(id, kind)` → `Boolean` | GraphQL mutation | yes | no | dashboard, mobile |
| 08 | `customerDues(shopId)` → `[CustomerDue]` | GraphQL query | yes | yes | dashboard, mobile, agent |
| 09 | `khataLedger(shopId)` → `[KhataEntry]` | GraphQL query | yes | yes | dashboard, agent |
| 10 | `demandBoard(shopId, period, date)` → `[DemandSignal]` | GraphQL query | yes | yes | dashboard, agent |
| 11 | `feedbackBoard(shopId, period, date)` → `[FeedbackEntry]` | GraphQL query | yes | yes | dashboard, agent |
| 12 | `dashboard(shopId, date)` → `Dashboard` | GraphQL query | yes | yes | dashboard, mobile, agent |
| 13 | `dismissExtraction(id, kind)` → `Boolean` | GraphQL mutation | yes | no | dashboard, mobile |
| 14 | `signInWithGoogle(idToken)` → `{status, auth, email, displayName}` | GraphQL mutation | no | — | dashboard, mobile |
| 15 | `registerShop(idToken, input)` → `AuthPayload` | GraphQL mutation | no | — | dashboard, mobile |
| 16 | `signInWithPassword(idToken)` → `AuthPayload` | GraphQL mutation | no | — | dashboard, mobile |

### 11.2 Behaviour rules (all lanes)

1. **Every new khata record is pending** (`needsReview: true`, `confirmed: false`) until the owner calls `confirmExtraction` (ADR-018). Only confirmed records count in `customerDues`.
2. **No sample data.** If transcription or analysis fails, the job is `state: FAILED` and no records are created for that session (ADR-016, ADR-036). Clients show "Report delayed — retry", never an empty or invented report.
3. **`/healthz`**: `mock: true` means a provider is the offline Mock. `gemini` is `"google"` (live), `"fake"` (local fake-gemini: real code path, canned model output) or `"mock"`. Clients must show a visible banner for `mock` and `fake` (ADR-036).
4. **Evidence.** `excerpt` is copied word for word from the native-script transcript; records whose excerpt is not in the transcript are dropped by the backend (ADR-021).
5. **`amount` may be `null`** when it was unclear in speech. Clients must render "amount unclear" and must not show 0.
6. **Upload acknowledgement.** HTTP 201, or HTTP 200 with `duplicate: true`, both mean "stored": the client may delete its local copy. Any other status keeps the chunk queued. `checksum` is lowercase hex SHA-256 of the file bytes; a mismatch returns 409 `CHECKSUM_MISMATCH`. Reusing a `chunkSeq` (same device and date) with **different** bytes returns 409 `CHUNK_CONFLICT` and is not an acknowledgement: keep the chunk and alert. `deviceId` must be non-blank and `chunkSeq` an integer ≥ 0 (else 400). A token may upload only to its own shop (else 403).
7. **Agent (Lane C) uses only `readOnly` calls** plus `login`. It never calls a mutation (ADR-021, ADR-026).
8. **Shop isolation.** A token may only address its own shop: another `shopId` returns `FORBIDDEN`; a record id that belongs to another shop returns `NOT_FOUND` (its existence is not revealed).
9. **Errors.** GraphQL errors return `{"errors":[{"message", "extensions":{"code"}}]}` with codes `UNAUTHENTICATED`, `FORBIDDEN`, `NOT_FOUND`, `BAD_USER_INPUT`, `UNAVAILABLE` (assistant/model temporarily down).
10. **Accounts (v3, 6 Dec 2026).** There is no default or seeded account. Shop owners sign in with Google (14): a known owner gets `SIGNED_IN` and a session; a new person gets `NEEDS_REGISTRATION` and nothing is created until `registerShop` (15), which creates one shop per Google account. `login` (02) works only for accounts with a password: the agent's service account, configured by `AGENT_EMAIL`/`AGENT_PASSWORD`/`AGENT_SHOP_ID`. Its token has the role `AGENT`: read-only queries for its shop; every mutation and upload → `FORBIDDEN`. Details: execution-plan v3 §3.
11. **Sessions end with the account (v3 follow-up, 6 Dec 2026).** A token is accepted only while its user still exists, still belongs to the token's shop with the token's role, and that shop exists. Removing the agent account (unsetting `AGENT_*`), deleting a user or a shop, or moving a user to another shop ends its sessions at once: GraphQL `UNAUTHENTICATED`, REST 401. Clients treat that as logged out. Public calls (02, 14, 15, 16) ignore a stale token sent with them.
12. **Judge sign-in (16).** Identity Platform handles the password. The API accepts a verified `password` ID token for the configured judge UID and email. Startup provisions the dedicated shop once. The sign-in mutation exchanges the ID token for an app session. Removing the judge configuration ends access to the shop and leaves its data available for later use.

### 11.3 Local test backend

`docker compose up -d --build` starts `fake-gemini` (:8090), `backend` (:8080) and `frontend` (:5173). The backend runs the real Gemini code path against `fake-gemini`, which returns the golden fixtures in [`backend/internal/fixtures/data/`](../backend/internal/fixtures/data/). Upload a file whose bytes are `FIXTURE:<name>` to select a fixture (`hi-credit-suresh`, `bn-credit-ramesh`, `hi-unclear-amount`, `no-speech`). Failure injection for QA: `POST http://localhost:8090/__admin/failures {"mode":"503","count":1}` (modes: `429`, `500`, `503`, `400`, `empty`, `blocked`, `invalid_json`, `delay`).

## 12. v4 contract — GKE track (frozen in P15, 6 Dec 2026)

Machine-readable source: [`backend/internal/contract/v4/`](../backend/internal/contract/v4/), with 18 JSON Schemas and 40 examples. `go test ./internal/contract/v4/` checks every example against its schema. It also checks event examples against the Go validator (`internal/events`) and GraphQL examples against [`schema.graphqls`](../backend/internal/graph/schema.graphqls). The summary and the reasons are in execution-plan §3.8. Sections 4–11 stay valid for the Cloud Run monolith until P22.

### 12.1 Events (Pub/Sub)

Every message has `schema_version: 1`, `message_id`, `shop_id` and `occurred_at`. Messages carry IDs and object paths only; unknown fields are refused. Every object path sits under the message's shop:

| Prefix | Example |
|---|---|
| `audio/raw/<shop>/<date>/` | uploaded audio |
| `audio/clean/<shop>/<date>/` | audio after personal spans are cut |
| `transcripts/raw/<shop>/<date>/` | voice-service output |
| `transcripts/clean/<shop>/<date>/` | after labels and redaction |
| `analysis/<shop>/<date>/<run>.json` | analysis-service proposals |
| `quarantine/<shop>/` | corrupt audio, kept 30 days |

| Topic | Example |
|---|---|
| `audio.uploaded` | e01 |
| `transcript.ready` | e02 (`line_count: 0` = no speech, no Gemini call) |
| `transcript.cleaned` | e03 (`labeler`: `decisions` or `fallback`) |
| `day.close` | e04 (owner, one shop) · e05 (scheduled, `shop_id: "*"`) |
| `day.ready` | e06 |
| `analysis.ready` | e07 |

Staging topics have the prefix `stg-`. Every subscription dead-letters to `dlq.<subscription>` after 5 attempts.

### 12.2 Signed upload (replaces `POST /api/upload/chunk` in P22)

The upload has three steps:
1. `POST /v1/uploads` (r01). The answer is 201 with a signed `PUT` URL bound to the content type and exact length, valid 15 min, or 200 `{duplicate: true, chunkId}` (r02).
2. The client sends `PUT` to the signed URL.
3. `POST /v1/uploads/{id}/complete` (r03) answers 201 `{chunkId, status: "RECEIVED"}`. Only this answer, or a duplicate, lets the client delete its local copy.

Errors use `{"error": {"code", "message"}}`:

| Status | Code | Example |
|---|---|---|
| 403 | `FORBIDDEN` (the agent token) | r07 |
| 409 | `CHECKSUM_MISMATCH` | r04 |
| 410 | `EXPIRED` | r06 |
| 413 | `PAYLOAD_TOO_LARGE` (over 50 MiB) | r09 |
| 415 | `BAD_AUDIO` | r05 |
| 415 | `UNSUPPORTED_CODEC` | r08 |

### 12.3 GraphQL changes

- **`triggerProcessing` (g01)** now returns the run at once. Clients poll `processingStatus` (g02), which adds `stageCounts`.
- **`KhataEntry`** adds `spokenName`, `reviewReasons`, `candidates` and `evidence` (g03). `evidence.audioUrl` is a signed `GET`, valid 10 min, own shop only.
- **`KhataEntry.customer` is now nullable.** It stays empty while a "Which customer?" (`SAME_NAME`) question is open. This is the one breaking change; the clients adapt in P21.
- **`Session.lines`** (g04) holds each line with its Decisions API label. A `NOT_BUSINESS` line reads `[personal, removed]`.
- **New queries:** `customers` (g05), `heatmap` (g06) and `dailySummaries` (g07). The agent may read them.
- **New mutations:** `approveAllClear` (g08), `selectCustomer` (g09), `addCustomer` (g10) and `addCustomerLabel` (g11). The agent token gets `FORBIDDEN` on every one of them (g12).

### 12.4 Internal HTTP (cluster only, `X-Internal-Token`)

- **record-service** serves `POST /internal/v1/decisions/{approve|reject|approve-all-clear|select-customer|update-khata|mark-paid|set-demand-status|add-customer|add-customer-label}` (i01–i09).
  - Each call carries the shop and the acting user, and each writes `audit_log`.
  - Amounts are in paise.
- **record-service** also serves `GET /internal/v1/shops/{id}/mask-terms` (i10). It returns customer names and labels for transcript-service to mask.
- **analysis-service** serves `POST /internal/v1/chat` (i11) and `POST /internal/v1/report-text` (i12). For report text, the numbers come in from the caller and Gemini writes only the text.

### 12.5 Local stack

`docker compose --profile v4 up -d` adds `postgres:16-alpine` (:5432), the Pub/Sub emulator (:8085) and `fake-gcs-server` (:4443) to the default stack. `fake-gemini` also answers `POST /v1beta/decisions` with fixed, labelled answers: `BUSINESS` 0.95 when that option exists, otherwise the first option at 0.90. Failure injection works the same way, with model `gemini-decision-1`. Integration tests: `docker compose --profile test run --rm backend-integration`.
