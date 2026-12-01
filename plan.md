# Voice Book Keeper — MVP Plan

> Digital voice khata assistant for local rural shops (grocery / kirana) in West Bengal.
> A quiet desk device listens to owner–customer conversations in native language, builds the daily khata, tracks missing-item demand and feedback, and gives the owner a daily / weekly / monthly report + AI chat for ideas.

**Status:** v1.0 — clarifications locked in (see §14 Resolved Decisions)  
**MVP form factor:** Web page (simulates the hardware device) · **Target hardware:** Arduino Uno Rev3 + mic + Wi-Fi module (future)  
**Stack:** Backend — Go + GraphQL · Frontend — React · Separate `backend/` and `frontend/` folders  
**AI Stack:** Sarvam AI (cloud) — Saaras STT + Sarvam LLM/Translate — all Sarvam-supported Indian languages

---

## 1. Problem & Vision

A small grocery owner handles 50–200 customers a day while billing, packing, and talking. Three things leak through:

| Leak | Example (Bengali/Hindi mix) | Cost if missed |
|---|---|---|
| **Khata (credit)** | "Ramesh-da, 2kg chawal ar 1L tel khata-te likhe dao, masher seshe debo" | Money forgotten, disputes |
| **Demand (not in stock)** | "Dada, Horlicks achhe? Nei? Tahole kal ene rekho" | Lost sale, customer goes elsewhere |
| **Feedback** | "Chini-ta ebar bhalo na, aager barer moto na" | Quality issue never fixed, silent churn |

No owner can write all this down mid-rush. **Vision:** a small always-on assistant sits at the counter (one per "hot corner" in bigger stores), captures conversation audio, and by morning hands the owner a clean report: who owes what, what to order tomorrow, what customers complained about, and how the shop is improving. The owner can also *talk/chat with an AI* on top of that data ("Ei soptaye sabcheye beshi ki chaichhe lok?").

## 2. Users & Personas

- **Primary — Shop owner (e.g., "Mondal Store", Nadia):** Bengali-speaking, smartphone-literate, no time to type. Wants: evening khata list, tomorrow's order list, weekly profit/health view.
- **Secondary — Customer:** Never interacts with the device directly; just talks to the owner as usual. (Consent notice in shop — see §11.)
- **Future — Staff / family helper:** Views reports on shared login.

## 3. Core Scenarios (MVP must handle)

1. **Khata entry** — customer buys on credit → system extracts *customer name, items, amount (if spoken), due hint*.
2. **Khata settlement** — "Aager khata-r 300 taka dilam" → marks partial/full payment against that customer.
3. **Stock-out demand** — customer asks for unavailable item → logged as demand signal with frequency count.
4. **Feedback / complaint** — comment on quality, price, behaviour, cleanliness → classified + sentiment-tagged.
5. **General enquiry (noise)** — price asked & available, greetings → transcribed but not surfaced as action items.
6. **Owner AI chat** — owner asks in Bengali/Hindi/English: summaries, suggestions ("Kom budget-e ki notun item tulbo?"), drafting a WhatsApp message to a supplier, etc.

## 4. MVP Scope

### In scope (web-demo MVP)
- Web "device simulator": browser mic recording, chunked upload mimicking the hardware device.
- Chunked audio ingest on server (store now, transcribe later).
- Speech-to-text via **Sarvam AI Saaras** for **all Sarvam-supported Indian languages** (Bengali, Hindi, Tamil, Telugu, Kannada, Malayalam, Marathi, Gujarati, Punjabi, Odia, Assamese, etc.) + code-mixed speech (Banglish/Hinglish/Tanglish…). Language auto-detected per chunk; shop sets a preferred-language hint.
- Nightly batch processing (after 12:00 AM) + on-demand "Process now" button for demo.
- Structured extraction: khata entries, demand, feedback (LLM-based, transcript-driven).
- Daily / Weekly / Monthly reports + Improvement Score.
- AI chat grounded in the shop's own transcripts/reports (RAG over structured data).
- Single shop, single owner login (simple auth) for MVP; data model multi-shop ready.

### Out of scope (MVP)
- Real Uno Rev3 firmware (web page simulates it; §5.4 defines the hardware contract so firmware can drop in later).
- Real-time transcription / live khata (nightly batch is the product promise; live is a stretch goal).
- Payments, billing/POS integration, inventory stock counts.
- Speaker diarization beyond "owner vs customer" heuristic (nice-to-have; see §14).
- Native mobile app (responsive web only).

## 5. System Architecture

```
┌───────────────────────── SHOP ─────────────────────────┐
│  Device (MVP: web page)          Device (future HW)     │
│  Browser mic ──► chunk recorder  Uno Rev3 + Mic + WiFi  │
│        │  audio chunks (30–60s)         │ chunks        │
└────────┼────────────────────────────────┼───────────────┘
         │  HTTPS upload (resumable, chunked)            │
         ▼                                               ▼
┌────────────────────── SERVER (Go) ─────────────────────────────┐
│  GraphQL API (gqlgen)  ◄──── React Frontend (owner dashboard)  │
│       │                                                        │
│       ├── Audio Store (local FS now / S3 later) + metadata DB  │
│       ├── Ingest Service: chunk reassembly, VAD, dedupe        │
│       ├── Nightly Job (00:05): STT → Transcript Store          │
│       │        └── LLM Extraction → Khata / Demand / Feedback  │
│       │        └── Aggregation → Reports + Improvement Score   │
│       └── AI Chat Service: LLM + shop-data context             │
│  DB: PostgreSQL (structured) · Audio: filesystem/S3            │
└────────────────────────────────────────────────────────────────┘
```

### 5.1 Device behaviour (contract — web & hardware identical)
1. Records continuously while "shop open" toggle is ON (hardware: physical button/LED).
2. Splits audio into **chunks of 30–60s** (or on silence > 3s via VAD), each with: `deviceId, shopId, chunkSeq, startedAt, sampleRate, codec`.
3. Stores chunks locally first (browser: IndexedDB / in-memory + OPFS; hardware: SD card).
4. Uploads chunks to server every N minutes or when Wi-Fi available; retries with backoff; server ACKs per chunk so device can delete local copy.
5. Quiet by design: no screen interaction needed during the day; single LED/status (web: status pill — Recording / Uploading / Idle).

### 5.2 Server ingest
- `POST /upload/chunk` (REST, not GraphQL — binary data) or GraphQL multipart; server stores raw chunk + row in `audio_chunks` with status `RECEIVED`.
- Chunks grouped into **Sessions** (one shop-day, or per conversation burst separated by long silence).
- Integrity: checksum per chunk; duplicate `chunkSeq` ignored.

### 5.3 Nightly processing pipeline (after 12:00 AM)
Cron at **00:05 local time** per shop (demo: manual trigger too):
```
RECEIVED chunks → join/wav-normalize → Sarvam Saaras STT (auto language) → raw transcript
  → clean + language tag → LLM extraction (khata/demand/feedback JSON)
  → validate + dedupe vs previous days → persist entries
  → aggregate daily stats → improvement score → report ready (push/WhatsApp later)
```
Each stage writes status so a failed night can be re-run idempotently.

### 5.4 Hardware path (post-MVP, design only)
Uno Rev3 + I2S mic (e.g., INMP441) + ESP8266/ESP32 Wi-Fi (Uno alone has no Wi-Fi/audio headroom — ESP32 may replace Uno; to confirm). Same chunk-upload API, so server needs zero changes.

## 6. Folder Structure

```
voice-book-keeper/
├── plan.md                  # this file
├── README.md                # setup & demo script (to be added)
├── backend/                 # Go + GraphQL
│   ├── go.mod
│   ├── cmd/server/main.go   # entrypoint (API + nightly worker)
│   ├── internal/
│   │   ├── graph/           # gqlgen schema + resolvers (schema.graphqls)
│   │   ├── ingest/          # chunk upload, reassembly
│   │   ├── stt/             # Sarvam Saaras client + provider interface
│   │   ├── extract/         # LLM khata/demand/feedback extraction
│   │   ├── report/          # daily/weekly/monthly aggregation + score
│   │   ├── chat/            # AI chat service
│   │   ├── store/           # PostgreSQL repos, migrations
│   │   └── jobs/            # nightly scheduler
│   ├── migrations/
│   └── .env.example
├── frontend/                # React (Vite + TypeScript)
│   ├── package.json
│   └── src/
│       ├── pages/           # DeviceSimulator, Dashboard, Khata, Demand,
│       │                    # Feedback, Reports, AIChat, Settings
│       ├── components/
│       ├── graphql/         # operations + codegen client (urql/apollo)
│       └── lib/             # audio recorder, chunk uploader
└── docs/
    ├── demo-script.md       # 5-min demo flow for stakeholders
    └── sample-transcripts/  # Bengali/Hindi sample conversations for dev
```

## 7. Data Model (PostgreSQL — draft)

| Table | Key fields |
|---|---|
| `shops` | id, name, owner_name, preferred_language (Sarvam lang code, e.g. `bn-IN`/`hi-IN`/`ta-IN`, default auto-detect), timezone, created_at |
| `devices` | id, shop_id, label ("Counter", "Hot Corner 1"), last_seen_at |
| `audio_chunks` | id, device_id, seq, started_at, duration_sec, file_path, checksum, status |
| `sessions` | id, shop_id, date, audio_path, transcript, language, status |
| `customers` | id, shop_id, name, phone?, total_due (computed) |
| `khata_entries` | id, customer_id, session_id, items (jsonb), amount?, type (CREDIT/PAYMENT), due_hint, confidence, excerpt |
| `demand_signals` | id, shop_id, item_name, count, session_id, excerpt, first/last_seen |
| `feedback_entries` | id, shop_id, category (QUALITY/PRICE/SERVICE/CLEANLINESS/OTHER), sentiment, text, excerpt |
| `reports` | id, shop_id, period (DAILY/WEEKLY/MONTHLY), period_start, payload (jsonb), improvement_score |
| `chat_messages` | id, shop_id, role, content, created_at |

Every extracted row keeps **excerpt + confidence + session link** so the owner can tap and listen/verify — trust is the product.

## 8. GraphQL API (draft outline)

```graphql
type Query {
  shop(id: ID!): Shop
  dashboard(shopId: ID!, date: Date!): Dashboard
  khataLedger(shopId: ID!, from: Date, to: Date): [KhataEntry!]!
  customerDues(shopId: ID!): [CustomerDue!]!
  demandBoard(shopId: ID!, period: Period!): [DemandSignal!]!
  feedbackBoard(shopId: ID!, period: Period!): [FeedbackEntry!]!
  report(shopId: ID!, period: Period!, date: Date!): Report
  transcripts(shopId: ID!, date: Date!): [Session!]!
}
type Mutation {
  registerDevice(shopId: ID!, label: String!): Device!
  createUploadSession(deviceId: ID!): ID!
  markKhataPaid(khataEntryId: ID!, amount: Float): KhataEntry!
  confirmExtraction(id: ID!, kind: ExtractionKind!): Boolean!  # owner corrects AI
  dismissExtraction(id: ID!, kind: ExtractionKind!): Boolean!
  triggerProcessing(shopId: ID!, date: Date!): JobStatus!      # demo / re-run
  sendChatMessage(shopId: ID!, message: String!): ChatMessage!
}
type Subscription { processingStatus(shopId: ID!): JobStatus! }  # optional, polling ok for MVP
```
Audio bytes move over a plain REST endpoint (`POST /api/upload/chunk`, multipart) — GraphQL stays for data, not blobs.

## 9. AI / ML Design — Sarvam AI (Cloud-First, Decided)

**Decision (locked): Cloud APIs first via Sarvam AI.** Sarvam is purpose-built for Indian languages and covers the entire target market with one vendor — STT, LLM, translation, and TTS under one API key/billing. We still keep a thin provider interface (`stt.Provider`, `llm.Provider`) so a future local-Whisper/offline fallback can be added without refactor, but MVP ships Sarvam-only.

| Capability | Sarvam service (MVP) | Usage in this product |
|---|---|---|
| **Speech-to-Text** | **Saaras** (STT / STT-Translate) | Nightly transcription of every audio chunk. Auto language detection + shop `preferred_language` hint. Covers all Sarvam-supported Indian languages: Hindi, Bengali, Tamil, Telugu, Kannada, Malayalam, Marathi, Gujarati, Punjabi, Odia, Assamese, etc., plus Indian English and code-mixed speech. |
| **LLM — Extraction** | **Sarvam LLM** (e.g., Sarvam-M / sarvam-105b class) | One structured prompt per session transcript → strict JSON `{khata:[], demand:[], feedback:[]}` with excerpt + confidence. Prompt instructs the model to preserve spoken names/items verbatim and never invent amounts. |
| **LLM — AI Chat** | **Sarvam LLM** | Owner chat grounded in shop data (see below). Responds in the owner's/shop's language. |
| **Translation** | **Sarvam Translate** (Mayura) | Normalise mixed-language transcripts/excerpts for reports; render dashboard labels/excerpts in owner's preferred language while keeping original excerpt for audit. |
| **TTS (future)** | Sarvam Bulbul | Voice replies / morning audio summary on the device — post-MVP. |

- **STT details:** Chunks sent as WAV (16 kHz mono normalised). `language_code` = shop preference or `unknown` for auto-detect; detected language stored on `sessions.language`. Diarization flag enabled if available on the tier; otherwise owner/customer split is heuristic (see §13). Raw Sarvam response cached alongside transcript for re-extraction without re-paying STT.
- **Extraction (LLM):** One prompt per session transcript → strict JSON `{khata:[], demand:[], feedback:[]}` with excerpt + confidence. Low-confidence (< 0.6) items land in "Needs review" inbox instead of the ledger. JSON schema validated in Go; invalid output retried once, then flagged for manual review.
- **Improvement Score (0–100, draft formula):** weighted blend — feedback sentiment trend (30%), repeat-complaint reduction (25%), demand fulfilment rate (20%), khata recovery rate (15%), demand/feedback volume trend (10%). Shown with per-factor breakdown so it never feels like a black box. *(Formula v1 ships as drafted; tune with real shop data.)*
- **AI Chat:** Sarvam LLM with system context = shop profile + last 30 days of structured data (dues, top demand, feedback themes) + retrieved transcript excerpts. Answers in the owner's language. Guardrail: chat can suggest, never auto-edit khata.
- **Cost control:** Nightly batch only (no streaming STT), transcript cached forever, LLM called once per session (not per chunk), audio deleted after retention window. Per-shop daily cost tracked in `reports.payload.cost` for the owner dashboard later.

## 10. Frontend (React) — Pages

1. **Device Simulator** (`/device`) — the MVP "hardware": big Record toggle, live chunk list, upload status, shop-open/close. This is what sits at the counter during demos.
2. **Dashboard** (`/`) — today at a glance: total khata given, top demand, latest feedback, score.
3. **Khata Book** (`/khata`) — per-customer dues, entries with audio excerpt playback, mark-paid, needs-review inbox.
4. **Demand Board** (`/demand`) — most-asked missing items, ranked — tomorrow's order list (exportable).
5. **Feedback** (`/feedback`) — categorized, sentiment-coloured cards with excerpts.
6. **Reports** (`/reports`) — Daily / Weekly / Monthly tabs, improvement-score chart.
7. **AI Chat** (`/chat`) — conversational assistant in the shop's language (any Sarvam-supported Indian language + English).
8. **Settings** (`/settings`) — shop profile, preferred language (Sarvam code), device labels, processing schedule.

Design: mobile-first, large tap targets, multilingual labels (owner's language + English), works on a cheap Android phone browser.

## 11. Privacy, Consent & Safety

- Visible shop notice ("Apnar kotha dokan-unnoyoner jonno record hote pare") + device LED while recording.
- Audio auto-deleted after N days (default 30) once transcript verified; owner can delete any session.
- No customer phone numbers extracted unless spoken & confirmed by owner.
- All data scoped per shop; **MVP auth (decided): single shop, simple owner login (email/phone + password → JWT)** — no multi-shop onboarding, no OTP in MVP. Data model stays multi-shop ready (`shop_id` everywhere) so tenancy is a config change later, not a migration.

## 12. Milestones & Timeline (indicative)

| Phase | Deliverable | Est. |
|---|---|---|
| **M0 — Setup** | Repo, `backend/` Go+gqlgen skeleton, `frontend/` Vite+React, docker-compose (Postgres), CI lint | 2–3 d |
| **M1 — Device & Ingest** | Web recorder → chunked upload → server stores chunks; device status | 3–4 d |
| **M2 — Transcription** | Nightly job + manual trigger; **Sarvam Saaras** integration (all Indian languages, auto-detect); transcript viewer | 3–4 d |
| **M3 — Extraction** | LLM khata/demand/feedback extraction, needs-review inbox, ledger UI | 4–5 d |
| **M4 — Reports & Score** | Daily/weekly/monthly aggregation, improvement score, dashboard | 3 d |
| **M5 — AI Chat** | Grounded chat page | 2–3 d |
| **M6 — Demo Hardening** | Sample multi-language data (Bengali/Hindi/Tamil), demo script, multilingual UI polish, deploy | 2 d |

## 13. Risks & Mitigations

| Risk | Mitigation |
|---|---|
| Indian-language/code-mixed STT accuracy in noisy shop | Sarvam Saaras is strongest here, but still: test early with real noisy samples across Bengali/Hindi/Tamil (M2 spike); keep audio playback + owner-correction loop |
| LLM hallucinates khata amounts/names | Excerpt + confidence on every row; nothing enters ledger below threshold without owner tap |
| Noisy environment, overlapping speakers | VAD chunking, "hot corner" placement guidance; diarization as stretch |
| Owner trust / privacy backlash | Consent notice, auto-delete, local-first storage, delete-anything control |
| Uno Rev3 too weak for audio+WiFi | Treat Uno as placeholder; ESP32-class board evaluated in hardware phase (§5.4) |
| Cost of Sarvam STT+LLM per shop-day | Batch nightly (cheaper), cache transcripts forever, one LLM call per session; provider interface kept for future local-Whisper fallback |

## 14. Decisions & Open Questions

### ✅ Resolved (locked for MVP v1.0)

| # | Decision | Choice |
|---|---|---|
| 1 | **Languages** | **All Sarvam-supported Indian languages** — not Bengali-only. Auto-detect per chunk + shop preferred-language hint. West Bengal (Bengali) is the launch persona, but the pipeline is pan-India from day one. |
| 2 | **AI provider** | **Cloud-first via Sarvam AI** — Saaras (STT), Sarvam LLM (extraction + chat), Mayura (translate). Single vendor, one API key. Local/open-source deferred; provider interface kept for a future offline fallback. |
| 3 | **Demo scope / auth** | **Single shop, simple login (JWT), dashboard-only reports.** Multi-shop data model retained; WhatsApp/PDF delivery out of MVP. |

### ❓ Still open (non-blocking — defaults assumed, confirm anytime)

4. **Improvement Score:** Draft formula in §9 ships as v1. What would *you* most want it to measure — customer happiness, money recovery, or stock availability?
5. **Khata identity:** Spoken name/nickname only ("Bablu-da") assumed. Should we ever capture phone numbers?
6. **Demo data:** Script synthetic conversations (Bengali + Hindi + Tamil samples) assumed unless you have real shop recordings to share.
7. **Processing trigger:** Nightly 00:05 **plus** "Process now" button for demo (assumed yes).
8. **Devices in demo:** 1 counter device + 1 "hot corner" simulated device (assumed) — confirm if you want more.

---

*Next step: scaffold `backend/` (Go + gqlgen) + `frontend/` (React + Vite), then run the M2 Sarvam Saaras spike on noisy multi-language samples before building the full pipeline. Say **"go"** to start M0.*
