# Galla AI — Execution Plan v4 (Google sign-up, cloud deploy, then the GKE architecture)

> **How to use this file.** Each phase in §6 (P6–P14, and the GKE track P15–P22 placed after P10) is a self-contained work order for one agent that has
> no other context. An agent reads **§1–§5 (shared context, about 5 minutes)** and then **only its
> own phase**. A phase lists what it may change, what it must not touch, its tests, its exit gate
> and what to report. If a phase needs something that is not written here, the agent stops and
> asks; it does not guess.

| Item | Value |
|---|---|
| Version | v4, 6 Dec 2026. Adds the GKE track (P15–P22) after P10; P12–P14 now run on GKE. Replaces v3, v2 (same day) and v1 (4 Dec); all are in git history |
| Deadline | v3 phases (P6–P11): the 4-hour window of plan v2, now closed (P6–P11 done). GKE track: **no fixed deadline**; each phase gives an effort estimate in agent-hours (§4) |
| Team | 1 person (the owner of this repo, "the user") + Claude Code agents |
| Must use | **Gemini Enterprise** (agent). Google Cloud: **GKE Autopilot**, **Cloud SQL (PostgreSQL)**, **Pub/Sub**, Cloud Scheduler, Cloud Deploy, Vertex AI (Gemini, Agent Engine), **Gemini Decisions API**, Identity Platform. Cloud Run only until P22 retires it |
| GCP project | `build-with-gemini-516904` (number `745541647796`), billing on, region `asia-south1` |
| Gemini Enterprise app | `build-with-gemini_1796533046641`, location `global` |
| Base branch | `main`. Each phase works on its own branch `p<N>-<slug>` in its own git worktree |
| Design source | [architecture.md](architecture.md) (target design) and slide 7 of `GallaAI_Idea_submission.pdf` ("Architecture diagram of the proposed solution"). P6–P11 built the cut-down version on Cloud Run; P15–P22 build the target on GKE |

---

## 1. Product and current state

**Galla** is a voice bookkeeper for small Indian shops. The shop records counter conversations
(Hindi/Bengali). The backend sends the audio to **Gemini**, which transcribes it and extracts
credit ("khata"), demand and feedback records with word-for-word evidence. Every khata record
waits for the owner's approval. The owner asks the **Galla agent in Gemini Enterprise** "Who owes
me money?" and gets an answer grounded in approved records.

**Demo goal:** owner signs up with Google → records a Hindi or Bengali conversation → Gemini
transcribes and extracts → owner approves the khata record → owner asks the Galla agent in Gemini
Enterprise "Who owes me money?" in Hindi/Bengali and gets a grounded answer.

### 1.1 Components

| Component | Path | Stack | Runs as |
|---|---|---|---|
| Backend API | `backend/` | Go 1.22, hand-written GraphQL handler, JSON file store (`store.json`) | Cloud Run `galla-api`, max 1 instance, data on a Cloud Storage volume |
| Web dashboard | `frontend/` | Vite + React + TypeScript, SCSS (BEM), TanStack Query | Cloud Run `galla-web` (nginx, static) |
| Mobile app | `mobile/` | Expo SDK 58.1.1, React Native 0.88.1, expo-router; Android, iOS, web | Dev builds (`expo run:android`, `expo run:ios`), web export |
| Agent | `agent/` | Python, Google ADK 2.16, 5 read-only tools over the API | Vertex AI Agent Engine, registered in Gemini Enterprise |
| Fake Gemini | `backend/cmd/fake-gemini` | Go | Local stack only (`:8090`) |
| Infrastructure | `deploy/` | Terraform (google provider 8.12), Cloud Build, `Makefile`, `smoke.sh` | `make -C deploy cloud-up` |

**After the GKE track (P22):** the backend is split into `api-gateway`, `voice-service`, `transcript-service`,
`analysis-service`, `record-service` and `dlq-handler`, all on GKE Autopilot and linked by Pub/Sub. Records live in Cloud SQL
(PostgreSQL, RLS per shop), written only by record-service. The dashboard runs as the `web` Deployment on GKE, and Cloud Run
is removed. The target layout is in the GKE track introduction (§6, after P10).

### 1.2 Phase status

| Phase | Status | Evidence |
|---|---|---|
| P1 Foundations (contract, config, fake Gemini, harness) | ✅ Done — QA passed | [qa/p1/report.md](qa/p1/report.md) |
| P2 Backend pipeline (Gemini STT + extraction) | ✅ Done — QA passed | [qa/p2/report.md](qa/p2/report.md) |
| P3 Gemini Enterprise agent (ADK) | ✅ Done — QA passed | [qa/p3/report.md](qa/p3/report.md) |
| P4 Mobile app | ✅ Done — runs on web and Android end to end; iOS builds, recording not driven | [p4-mobile-dev.md](p4-mobile-dev.md) |
| P5 Infrastructure as code | ✅ Done — QA passed (cloud-only cases open) | [qa/p5/report.md](qa/p5/report.md) |
| P6 Backend accounts (Google sign-in, shop registration, read-only agent) | ✅ Done — merged to main (`a2ad3df`, PR #7) | [p6-dev.md](p6-dev.md) |
| P7 Dashboard: Continue with Google + Set up your shop | ✅ Done — merged to main (`0825ffc`); 790 frontend tests pass; signs out on a refused session; Google popup not driven by automation | [p7-dev.md](p7-dev.md) |
| P8 Mobile: Continue with Google (web, Android, iOS) + start-up splash | ✅ Done — merged to main (`ee38d76`); 439 mobile tests pass; no default shop; native sign-in not yet run on a device (needs U4/U5 + P10b) | [p8-dev.md](p8-dev.md) |
| P6 follow-up: sessions end with the account | ✅ Done — merged to main (`fabea65`): a token works only while its user, shop and role are live; all backend tests pass | [p6-dev.md](p6-dev.md) "Follow-up" |
| P9 Identity Platform and deploy configuration | ✅ Done — merged (`234cc1c`); applied live in P10 (Identity Platform, Google provider, Auth keys, agent secret wiring) | [p9-dev.md](p9-dev.md), [first-deploy.md](first-deploy.md) |
| P10 Provision and deploy | ✅ Done — `galla-api-00002-g75` / `galla-web-00002-pgs` live in `asia-south1`; smoke green, `/health` → `mock:false, gemini:google`; judge shop `shop-c57d64faaf61` survives a new revision; fixes merged (`4aa9b19`, `1401fd5`, `17f4a95`). **Open: U7** (no Google owner has signed up yet; P12 needs it) | [first-deploy.md](first-deploy.md) |
| P11 Live Gemini validation | ✅ Done — ≥ 3/4 real clips pass in every deployed run (4/4, 3/4, verifier 4/4); native-script transcripts; audio model → `gemini-3.5-flash`, tuned prompts (`3a9367d`), live on `galla-api-00003-dpf` | [docs/accuracy.md](docs/accuracy.md), [p11-dev.md](p11-dev.md) |
| P15 Contract v4, SQL schema, shared packages | ✅ Done — packages, schema with forced RLS, 40 contract examples; backend race suite and Postgres/Pub/Sub/GCS integration green. Re-tested 6 Dec 2026 at the start of P19: 9/9 P15 packages pass (`contract`, `contract/v4`, `events`, `pubsub`, `gcs`, `db`, `decisions`, `config`, `fakegemini`). **Open: your review of the v4 contract** (freezes it) | [p15-dev.md](p15-dev.md) |
| P16 Infrastructure: GKE Autopilot, Cloud SQL, Pub/Sub, KEDA, Cloud Deploy | ✅ Done — applied live in `asia-south1` under U10 (270 added, 2 Identity Platform updates, 0 Cloud Run changes); U9 Decisions key version 1 in Secret Manager; real `sslip.io` hosts written; KEDA Ready (3/3), `record-service` IAM auth `SELECT 1` to `galla-pg`, Pub/Sub 5-attempt DLQ verified, `deploy/check.sh` green | [p16-dev.md](p16-dev.md), [first-deploy.md](first-deploy.md) |
| P17 record-service, Cloud SQL data, migration, DLQ | ✅ Done — `internal/evidence`, `internal/match`, `cmd/record-service`, `cmd/migrate`, `cmd/dlq-handler`; Go 1.22 race suite (24/24) + Postgres/Pub/Sub/GCS integration + all 10 P15 internal contract examples (`i01`–`i10`) + distroless builds green; live `store.json` dry-run: `shops=1 users=1 shop_members=1 devices=2` | [p17-dev.md](p17-dev.md), [first-deploy.md](first-deploy.md) |
| P18 voice-service + transcript-service (cleanup, line labelling) | ✅ Done — `internal/audio`, `internal/mask`, `internal/stt/timed.go`, `cmd/voice-service`, `cmd/transcript-service` (Vertex AI `gemini-3.5-flash-lite` in `asia-south1`, Decisions API dropped per operator decision); Go 1.22 race suite (28/28), `service-media` builds, and live 4-clip gate ×2 (0/36 false redactions) green | [p18-dev.md](p18-dev.md), [docs/accuracy.md](docs/accuracy.md) |
| P19 analysis-service | ✅ Done — `internal/llm/day.go`, `internal/evidence` multi-chunk line qualification, `cmd/analysis-service` (`day.ready` → `analysis.ready`, read-only `galla_analysis`, `/internal/v1/chat`, `/internal/v1/report-text`); Go 1.22 race suite (29/29) + Postgres/Pub/Sub/GCS integration (`i11-chat`, `i12-report-text`, read-only & RLS checks) + distroless build + live 4/4 golden fixtures (v3 & v4) green | [p19-dev.md](p19-dev.md), [first-deploy.md](first-deploy.md) |
| P20 api-gateway | ✅ Done — `cmd/api-gateway` (Cloud SQL auth/judge/agent/session liveness, `r01`–`r09` signed uploads + legacy `/api/upload/chunk`, v3+v4 GraphQL under `galla_gateway` RLS + explicit `shop_id`, 10-min `evidence.audioUrl`, internal proxies to record/analysis-service, GKE emulator refusal); Go 1.22 race suite (30/30) + Postgres/Pub/Sub/GCS integration + distroless build + independent QA/security verifier **PASS** | [p20-dev.md](p20-dev.md), [first-deploy.md](first-deploy.md) |
| P21 Clients: dashboard, mobile, agent, scripts | 🟡 Implemented and verified locally. Staging acceptance pending the first P22 rollout. | [p21-dev.md](p21-dev.md), [first-deploy.md](first-deploy.md) |
| P22 Release on GKE, demo data, judge test cases, Cloud Run retired | 🟡 In progress. **Production is live on `galla-ai.in`** (`rel-r181639-port`, canary 25→50→stable). The U11 judge import is done. Staging smoke v4 is fully green. **Demo data is loaded**: 4 clips DONE, all 8 balances correct. The check flags 6 Gemini extraction differences (see first-deploy.md). Pending: decide whether to reset and reload, the P21 browser pass, the README for judges, and the Cloud Run retirement. | [p22-dev.md](p22-dev.md), [first-deploy.md](first-deploy.md) |
| P23 Landing page, `/auth`, `/dashboard` | 🟡 Phases 1–4 implemented and locally verified (65 frontend test files / 950 tests, visual check across 360/768/1280 px × 4 languages, `k8s-check` green). Pending operator approval to commit and release to staging/production (Phase 5). | [landing-page-plan.md](landing-page-plan.md), [p23-dev.md](p23-dev.md), [first-deploy.md](first-deploy.md) |
| P12–P14 | ⏳ Now run on GKE after P22 (§6) | P12 waits for U7 and P22 |

### 1.3 Facts every phase must know (found 6 Dec)

1. **Hard-coded default account.** `backend/cmd/server/main.go` `SeedDemo()` creates
   `owner@mondal.store` / `demo1234` and shop `shop-1` on every empty store, including in the
   cloud. The same login is in `agent/.env.example`, `deploy/smoke.sh`,
   `deploy/terraform/envs/demo/variables.tf` (`agent_email` default), `start.js`, READMEs and
   test fixtures. **Decision (6 Dec): remove it.** No account exists unless created by Google
   sign-up (owners) or by deploy configuration (the agent).
2. **Password hashing** is salted SHA-256 (`backend/internal/auth`); the contract says bcrypt.
3. **The agent logs in as the owner** (QA D-108b). It must get its own read-only account.
4. **No registration exists.** **Decision (6 Dec):** owners register with **Google sign-in
   through Identity Platform**; registration creates **a new owner and a new shop**. The login
   screen of the dashboard and the mobile app shows **"Continue with Google"**, which serves both
   sign-in and sign-up. The email/password form is removed from both UIs.
5. **Cloud is empty.** Only Storage/BigQuery APIs are enabled. `gcloud` (at
   `~/google-cloud-sdk/bin/gcloud`, not on the agents' PATH) and Terraform are installed, and
   application-default credentials are set (user, 6 Dec).
6. **Apigee X is not used** (decision 6 Dec, appendix A). Clients call Cloud Run directly.
7. **Real audio samples** (added by the user, 6 Dec) are in `audio-sample/`: MP3 (`audio/mpeg`,
   accepted by the upload contract), 44.1 kHz mono, 128 kbps, each under 1 MB and 60 s:

   | File | Language | Length |
   |---|---|---|
   | `hindi-sample-00.mp3` | Hindi | 29 s |
   | `hindi-sample-01.mp3` | Hindi | 40 s |
   | `bengali-sample-00.mp3` | Bengali | 34 s |
   | `bengali-sample-01.mp3` | Bengali | 23 s |

   They are the input of the live Gemini check (P11) and the demo (P13). The expected records
   per clip are in `audio-sample/expected.md`, **locked** (accepted by the user, 6 Dec): it
   holds the pass rule, the accepted amounts per record and the decisions on ambiguous speech.
   Never edit it to make a run pass; a change needs the user's agreement.
   On 6 Dec `gemini-3.5-flash` and `gemini-3.5-flash-lite` answered in `asia-south1` for this
   project (the Terraform defaults), so no region change is expected. Unit tests keep using the golden
   fixtures in `backend/internal/fixtures/data/` and never read `audio-sample/`.

---

## 2. Engineering rules (all phases)

- **Testable logic.** Logic receives its dependencies (interfaces, injected HTTP `Doer`, clock,
  key source). Environment variables are read once in a `config` package and passed down.
- **Tests never use the network.** Go `httptest`, Python `httpx.MockTransport`, Jest/Vitest
  mocks. Live tests sit behind `-tags=live` / `pytest -m live`.
- **Every change ships with a test that fails without it.** Existing tests are never loosened.
  Tests whose fixture is the removed default account (§1.3-1) are **re-pointed** to a test-only
  seed helper with the same assertions; say so in the hand-off.
- **Comments** state the contract and the **why**: package header (responsibility, what it must
  never do), every exported function (inputs, outputs, error classes, side effects), Terraform
  blocks (purpose, user).
- **Docker is the test harness.** `docker compose --profile test run --rm <backend-test |
  frontend-test | agent-test | mobile-test | tf-check>`. Terraform: `make -C deploy check`.
- **Mobile:** design tokens only (no raw colours/sizes), every string through i18n (en, hi, bn).
- **Secrets** are never written to files, logs, error messages or chat. Generated test
  credentials go in the project's example/seed files for local use only.
- **No commit, push or PR** unless the user asks. Report changed files instead.
- **GKE track dependencies:** `backend/` stays standard-library-first. P15–P22 may add only the two modules named in
  the GKE track's dependency policy (`pgx`, `onnxruntime_go`); anything else needs the user's agreement.
- **Hand-off:** append a short entry to `p<N>-dev.md` at the repo root (what changed, tests, gate
  results, open items). Phase QA is one round in this window (QA writes cases → runs → main
  fixes); leftovers go to §7.

---

## 3. Shared contract (frozen for v3; change only with the user's agreement)

The machine-readable examples live in `backend/internal/contract/examples/`. The test
`TestContract_ExamplesMatchServer_EndToEndWithFakeGemini` runs them against the real handler.

### 3.1 HTTP routes (Cloud Run `galla-api`)

| Route | Auth | Purpose |
|---|---|---|
| `GET /healthz` | none | `{status, mock, gemini}`; `gemini` is `google`, `fake` or `mock` |
| `POST /graphql` | Bearer JWT, except the three public mutations below | All queries and mutations |
| `POST /api/upload/chunk` | Bearer JWT (role `OWNER` only) | Multipart audio chunk ≤ 10 MB; 201 stored, 200 `duplicate:true`, 409 checksum/conflict |

### 3.2 Accounts and roles

| Account | Created by | Logs in with | Role | May do |
|---|---|---|---|---|
| Shop owner | `registerShop` (Google sign-up) | `signInWithGoogle(idToken)` | `OWNER` | Everything for **its own shop** |
| Agent service account | Backend start, from `AGENT_EMAIL` + `AGENT_PASSWORD` + `AGENT_SHOP_ID` | `login(email, password)` | `AGENT` | Read-only queries for `AGENT_SHOP_ID`; every mutation and upload → `FORBIDDEN` |

There is **no** default or seeded account. `login(email, password)` succeeds only for accounts
that have a password (today: the agent). An owner email, unknown email or wrong password all
return the same `UNAUTHENTICATED` error.

Our own JWT (HS256, `JWT_SECRET`, 7 days) is unchanged and now carries `role`.

### 3.3 GraphQL additions

```graphql
enum Role { OWNER, AGENT }
extend type User { role: Role! }

enum GoogleSignInStatus { SIGNED_IN, NEEDS_REGISTRATION }
type GoogleSignInResult {
  status: GoogleSignInStatus!
  auth: AuthPayload          # set when SIGNED_IN
  email: String!             # from the verified token
  displayName: String        # from the token, may be null
}
input RegisterShopInput {
  shopName: String!          # 1–80 chars after trim
  ownerName: String!         # 1–80 chars after trim
  preferredLanguage: String! # "hi-IN" | "bn-IN" | "en-IN"
  timezone: String           # IANA; default "Asia/Kolkata"
}
extend type Mutation {
  signInWithGoogle(idToken: String!): GoogleSignInResult!          # public
  registerShop(idToken: String!, input: RegisterShopInput!): AuthPayload!  # public
}
```

Rules:
- `idToken` is an **Identity Platform ID token** (RS256). Valid only if: signature matches
  Google's `securetoken` keys; `iss = https://securetoken.google.com/<IDENTITY_PROJECT_ID>`;
  `aud = <IDENTITY_PROJECT_ID>`; not expired (5 min skew); `sub` non-empty;
  `email_verified = true`; `firebase.sign_in_provider = "google.com"`. Otherwise
  `UNAUTHENTICATED` (no token text in the message).
- Users are found by the token's `sub` (Identity Platform uid), never by email alone.
- `signInWithGoogle` for an unknown uid returns `NEEDS_REGISTRATION` and **creates nothing**.
- `registerShop` creates the shop (id `shop-<12 hex>`), the owner (role `OWNER`) and one device
  `Counter`, then returns `AuthPayload` for it. Calling it again for the same uid returns the
  existing shop's `AuthPayload` (never a second shop). Bad input → `BAD_USER_INPUT`, nothing stored.
- Existing `me` query returns the caller with `role`.

### 3.4 Operations per client

| Operation | Dashboard | Mobile | Agent |
|---|---|---|---|
| `signInWithGoogle`, `registerShop` (new) | ✓ | ✓ | — |
| `login(email, password)` | — (removed from UI) | — (removed from UI) | ✓ |
| `me` | ✓ (after sign-in) | ✓ (after sign-in) | — |
| `dashboard`, `needsReview` | ✓ | ✓ | ✓ |
| `customerDues` | — | ✓ | ✓ |
| `demandBoard`, `feedbackBoard` | ✓ | — | ✓ |
| `khataLedger`, `report`, `chatHistory` | ✓ | — | — |
| `triggerProcessing`, `confirmExtraction`, `dismissExtraction` | ✓ | ✓ | — |
| `markKhataPaid`, `setDemandStatus`, `sendChatMessage`, `updateShopSettings` | ✓ | — | — |
| `POST /api/upload/chunk` | ✓ (device simulator) | ✓ (recorder) | — |

Implemented but unused by any client: `shop`, `devices`, `chunks`, `sessions`, `session`,
`transcripts`, `reports`, `improvementScore`, `processingStatus`, `registerDevice`,
`createUploadSession`, `updateKhataEntry`, `deleteSession` (do not expose `deleteSession` in a UI:
it leaves audio behind, D-44).

### 3.5 Client sign-in flow (dashboard and mobile)

```mermaid
sequenceDiagram
    participant C as Client
    participant IP as Identity Platform (Firebase Auth SDK)
    participant API as galla-api
    C->>IP: "Continue with Google"
    IP-->>C: ID token
    C->>API: signInWithGoogle(idToken)
    alt SIGNED_IN
        API-->>C: AuthPayload → store token, go to Today
    else NEEDS_REGISTRATION
        API-->>C: email, displayName
        C->>C: "Set up your shop" form (shop name, owner name prefilled, language, timezone)
        C->>API: registerShop(idToken, input)
        API-->>C: AuthPayload → store token, go to Today
    end
```

Client config (public values, not secrets): `FIREBASE_API_KEY`, `FIREBASE_AUTH_DOMAIN`
(`<project-id>.firebaseapp.com`), optional `IDENTITY_EMULATOR_URL` for local work.
Dashboard prefix `VITE_`, mobile prefix `EXPO_PUBLIC_`.

### 3.6 Local identity (no Google needed)

The local stack adds the **Firebase Auth emulator** (`identity-emulator`, port `9099`, project
`demo-galla`). Clients call `connectAuthEmulator` when `IDENTITY_EMULATOR_URL` is set; the
emulator shows a fake Google account picker. The backend accepts the emulator's **unsigned**
tokens only when `IDENTITY_EMULATOR_HOST` is set, and **refuses to start** with that variable on
Cloud Run (`K_SERVICE` present). `scripts/dev-signup.sh <email> <shop name>` signs up a local
owner through the emulator and prints the shop id (used by agent integration tests and smoke).

### 3.7 Backend configuration (new variables)

| Variable | Meaning | Local | Cloud |
|---|---|---|---|
| `IDENTITY_PROJECT_ID` | Project whose ID tokens are accepted | `demo-galla` | `build-with-gemini-516904` (default: `GOOGLE_CLOUD_PROJECT`) |
| `IDENTITY_EMULATOR_HOST` | Accept emulator tokens | `identity-emulator:9099` | never set |
| `AGENT_EMAIL` | Agent service login | from `backend/.env` (git-ignored) | Terraform `agent_email` |
| `AGENT_PASSWORD` | Its password (≥ 20 chars) | from `backend/.env` | Secret Manager `agent-password` |
| `AGENT_SHOP_ID` | The one shop the agent may read; empty → no agent account | from `dev-signup.sh` | Terraform `shop_id` |

### 3.8 v4 contract for the GKE track (P15 writes it in full and freezes it)

This is the outline P15 must fill in with schemas and examples in `backend/internal/contract/v4/`. §3.1–§3.7 stay valid unless
a line below changes them.

**Events** (Pub/Sub, JSON, `schema_version: 1`):
- Every message carries `message_id`, `shop_id` and `occurred_at`.
- Messages contain **IDs and Cloud Storage object paths only**: never audio, transcript text, names or amounts.
  Each object path sits under the message's shop (`audio/raw/<shop>/…`, `transcripts/clean/<shop>/…`, `analysis/<shop>/…`; docs/api-contract.md §12.1).
- Consumers are idempotent through `processed_messages(service, message_key)`.

| Topic | Publisher | Consumers (subscription) | Payload |
|---|---|---|---|
| `audio.uploaded` | api-gateway | voice-service (`voice`) | `chunk_id, device_id, object, codec, started_at, shop_date` |
| `transcript.ready` | voice-service | transcript-service (`transcript`), record-service (`record-status`) | `chunk_id, session_id, raw_object, line_count, language` |
| `transcript.cleaned` | transcript-service | record-service (`record-status`) | `chunk_id, clean_object, redacted_lines, labeler` |
| `day.close` | Cloud Scheduler (00:05 IST), api-gateway (Process now) | record-service (`record-day`) | `kind: scheduled\|owner, date?, run_id?` |
| `day.ready` | record-service | analysis-service (`analysis`) | `date, run_id, clean_objects[]` (in recording order) |
| `analysis.ready` | analysis-service | record-service (`record`) | `date, run_id, analysis_object, models` |
| `dlq.<subscription>` | Pub/Sub (after 5 attempts) | dlq-handler (`dlq`) | the original message + delivery attempt |

`day.close` is an internal addition to the topic list of slide 7. It lets record-service publish `day.ready` only when every
chunk of the day is cleaned (ADR-015).

**REST upload** (api-gateway, ADR-008; replaces `POST /api/upload/chunk` in P22):

| Route | Request | Answers |
|---|---|---|
| `POST /v1/uploads` | `shopId, deviceId, chunkSeq, clientChunkId, startedAt, durationSec, sampleRate, codec, checksum` (SHA-256 hex), `sizeBytes` | 201 `{uploadId, url, method: "PUT", headers, expiresAt}` · 200 `{duplicate: true, chunkId}` · 403 · 413 · 415 |
| `PUT <signed url>` | audio bytes (client → Cloud Storage, 15 min TTL, bound to content type and length) | 200 from Cloud Storage |
| `POST /v1/uploads/{uploadId}/complete` | — | 201 `{chunkId, status: "RECEIVED"}` · 409 `CHECKSUM_MISMATCH` · 415 `BAD_AUDIO` · 410 expired |

The OWNER role only (the agent gets 403), as in §3.1.

**GraphQL changes** (additive, except the `triggerProcessing` semantics and a nullable `KhataEntry.customer`):
- `triggerProcessing` returns the run at once with `state: RUNNING`.
- `processingStatus(shopId, date)` returns `stage` (`UPLOADED | TRANSCRIBING | CLEANING | ANALYSING | STORING | DONE | FAILED_WAITING`) and the counts per stage (`stageCounts`).
- `KhataEntry` gains `spokenName` and:
  - `reviewReasons: [ReviewReason!]!` (`UNCLEAR_AMOUNT | SAME_NAME | LOW_CONFIDENCE | MISSING_CONFIRMING_LINE`);
  - `candidates: [CustomerCandidate!]` (`customer, balance, reason`);
  - `evidence { sessionId lineIds words startSec endSec audioUrl }`, where `audioUrl` is a signed GET valid 10 min, own shop only.
- `KhataEntry.customer` becomes nullable: it is empty while a `SAME_NAME` question is open (decided in P15; the clients adapt in P21).
- `Session.lines: [TranscriptLine!]!` (`id, speaker, role, text, label: BUSINESS|NOT_BUSINESS|NOT_SURE, redacted, labeler`).
- New queries: `customers(shopId)`, `heatmap(shopId, from, to)` (`dayOfWeek, hour, item, requests, refused`) and `dailySummaries(shopId, from, to)`.
- New mutations: `approveAllClear(shopId): Int!`, `selectCustomer(entryId, customerId)`, `addCustomer(shopId, name, label)` and `addCustomerLabel(customerId, label)`.
  `confirmExtraction` and `dismissExtraction` stay as approve and reject.
- The agent (§3.4) may also read `customers`, `heatmap` and `dailySummaries`; every new mutation is `FORBIDDEN` for it.

**Internal HTTP** (cluster-only):
- Header `X-Internal-Token` from Secret Manager `internal-api-token`; a NetworkPolicy restricts callers.
- record-service `/internal/v1/decisions/*` and `/internal/v1/shops/{id}/mask-terms`.
- analysis-service `/internal/v1/chat` and `/internal/v1/report-text`.

**Health.** Every service has `/healthz` (probe). The gateway also has public `/health` → `{status, mock, gemini, decisions, db, pubsub}`.

**New configuration** (per service, read once in `internal/config`):
- **Database:** `DB_HOST=127.0.0.1` (proxy), `DB_NAME`, `DB_IAM_USER`.
- **Pub/Sub:** `PUBSUB_PROJECT`, topic and subscription names.
- **Storage:** `DATA_BUCKET`.
- **Decisions API:** `DECISIONS_API_KEY` (secret), `DECISIONS_MODEL=gemini-decision-1`, `DECISIONS_ENDPOINT`, `DECISIONS_THRESHOLD=0.80`.
- **Internal calls:** `INTERNAL_TOKEN` (secret).
- **Signing and URLs:** `SIGNER_SERVICE_ACCOUNT`, `UPLOAD_URL_TTL=15m`, `AUDIO_URL_TTL=10m`.
- **Environment:** `GALLA_ENV=staging|prod`.

The existing `GEMINI_*`, `IDENTITY_*`, `AGENT_*` and `JUDGE_*` variables keep their meaning.

---

## 4. Phases and lanes

The diagram and the time table below are the **v3 window** (P6–P11 are done). P12–P14 now follow the GKE track; see §4.1.

```mermaid
flowchart LR
    P6["P6 Backend<br/>accounts + Google sign-up"] --> P10b
    P7["P7 Dashboard<br/>Google login + register"] --> P10b
    P8["P8 Mobile<br/>Google login + register"] --> P10b
    P9["P9 Terraform<br/>Identity Platform + agent account"] --> P10a & P10b
    P10a["P10a Bootstrap + infra<br/>(starts now)"] --> P10b["P10b Build + deploy<br/>api + web"]
    P10b --> P11["P11 Live Gemini"]
    P10b --> P12["P12 Agent in<br/>Gemini Enterprise"]
    P11 & P12 --> P13["P13 E2E + rehearsal"] --> P14["P14 Submission"]
```

| Time (T = v3 approved) | Lane A | Lane B | Lane C | Lane D | User |
|---|---|---|---|---|---|
| T+0:00–1:15 | P6 | P7 | P8 | P9, then P10a | OAuth consent + clients (§5), keychain password |
| T+1:15–1:45 | P10b (build + deploy) | — | P8 native (if time) | — | Sign up the demo owner on the cloud URL |
| T+1:45–2:30 | P11 live Gemini | P12 agent | — | — | Watch the Gemini Enterprise answers |
| T+2:30–3:00 | P13 | | | | Rehearse |
| T+3:00–3:30 | P14 | | | | Record video, submit |

**Cut order if late:** P8 native Android/iOS Google sign-in → P8 mobile web sign-in (show the
dashboard only) → P12 eval breadth → P11 extra clips. **Never cut:** P6, P9, P10, a live Gemini
run, the Gemini Enterprise agent (or its documented `adk web` fallback), the video.

**Files owned per phase** (to avoid merge conflicts): P6 `backend/`, `agent/` (env/tests only),
`scripts/dev-signup.sh` (new folder), `docker-compose.yml`; P7 `frontend/`; P8 `mobile/`; P9 `deploy/`;
P10–P14 no source changes except bug fixes agreed with the user.

### 4.1 GKE track (P15–P22)

```mermaid
flowchart LR
    P15["P15 Contract v4<br/>SQL schema + shared packages"] --> P16 & P17 & P18 & P19 & P21
    P16["P16 Terraform + k8s<br/>GKE, Cloud SQL, Pub/Sub, KEDA, Cloud Deploy"] --> P22
    P17["P17 record-service<br/>Cloud SQL, migration, DLQ"] --> P20
    P18["P18 voice + transcript<br/>cleanup, Decisions API"] --> P22
    P19["P19 analysis-service"] --> P22
    P17 --> P22
    P20["P20 api-gateway"] --> P21 & P22
    P21["P21 Clients<br/>dashboard, mobile, agent"] --> P22
    P22["P22 Release on GKE<br/>demo data, Cloud Run retired"] --> P12["P12 Agent"] --> P13["P13 E2E"] --> P14["P14 Submission"]
```

| Step | Lane A | Lane B | Lane C | Lane D | User |
|---|---|---|---|---|---|
| 1 | P15 (~6 h) | — | — | — | U9 Decisions API key; review the v4 contract |
| 2 | P17 (~10 h) | P18 (~10 h) | P19 (~8 h) | P16 (~8 h + apply) | U10: approve the GKE infra apply |
| 3 | P20 (~8 h) | P21 dashboard (~5 h) | P21 mobile, agent, scripts (~5 h) | — | — |
| 4 | P22 (~8 h + approvals) | — | — | — | U10 promote, U11 data import, U11 Cloud Run removal |
| 5 | P12 → P13 → P14 | | | | U7, rehearse, video |

The critical path is P15 → P17 → P20 → P22, about 32 agent-hours plus approval and apply time; about 73 agent-hours in total.
These are planning estimates, not measurements.

**Files owned in the GKE track:**
- **P15:** `backend/internal/{contract/v4,events,pubsub,gcs,db,decisions,config}`, `backend/internal/graph/schema.graphqls`, `backend/Dockerfile`, `docker-compose.yml`, `docs/api-contract.md`.
- **P16:** `deploy/` (Terraform, `k8s/`, `skaffold.yaml`, `cloudbuild-gke.yaml`, `Makefile`); `backend/internal/config/secretfiles.go`.
- **P17:** `backend/cmd/{record-service,dlq-handler,migrate}` and `backend/internal/{evidence,match}`.
- **P18:** `backend/cmd/{voice-service,transcript-service}`, `backend/internal/{audio,mask,stt}`.
- **P19:** `backend/cmd/analysis-service` and `backend/internal/llm`.
- **P20:** `backend/cmd/api-gateway` and `backend/internal/auth`.
- **P21:** `frontend/`, `mobile/`, `agent/`, `scripts/`.
- **P22:** `deploy/cloudbuild.yaml`, `deploy/smoke.sh`, `docs/`, the Cloud Run removal in `deploy/terraform`, and bug fixes agreed with the user.

**Cut order if time runs short** (the core is never cut):
1. Cloud Deploy canary (plain staging → production promote).
2. Signed-URL upload (keep the gateway's legacy upload route).
3. RNNoise (keep FFmpeg and Silero VAD).
4. KEDA (fixed replicas).

**Never cut:** GKE Autopilot, api-gateway plus the four services on Pub/Sub with DLQs, Cloud SQL with RLS owned by record-service,
the Decisions API on masked text, the day-close schedule, demo data from the real clips.

---

## 5. What the user does (not an agent)

| # | Action | Needed by |
|---|---|---|
| U1 | ✅ `gcloud auth application-default login`; Terraform and TFLint installed | done |
| U2 | Agent password in the macOS Keychain (never in a file): `security add-generic-password -a "$USER" -s galla-agent-password -w "$(openssl rand -base64 24 \| tr -d '/+=')"` | P10a |
| U3 | Console → Google Auth Platform: OAuth consent screen (External, app "Galla", your test Google accounts added as test users) | P10b |
| U4 | OAuth client **Web** (for Identity Platform's Google provider); give the client id; enter the secret yourself when Terraform asks (`TF_VAR_google_oauth_client_secret` from Keychain like U2) | P10b |
| U5 | OAuth clients **Android** (package `store.galla.voicebookkeeper`, debug SHA-1 from `keytool -list -v -keystore ~/.android/debug.keystore`) and **iOS** (bundle id from `mobile/app.config.ts`) | P8 native |
| U6 | Approve each `terraform apply` | P10, P12, P16, P22 |
| U7 | Sign up the demo owner with Google on the cloud dashboard; give the shop id shown in Settings | P12 |
| U8 | ✅ 4 real recordings in `audio-sample/`; ✅ `audio-sample/expected.md` locked (6 Dec) | done |
| U9 | ✅ **Gemini Decisions API key.** Created in Google AI Studio for `build-with-gemini-516904`, restricted to `generativelanguage.googleapis.com` (Console title: `Gemini API`), stored in Keychain (`galla-decisions-api-key`) and added to Secret Manager `galla-gemini-decisions-api-key` version 1 via `make -C deploy decisions-key` (6 Dec) | done (used by P18 live tests) |
| U10 | Approve the GKE infrastructure plan (P16) and each Cloud Deploy production promotion (P22) | P16, P22 |
| U11 | Approve the production data import (`migrate import-store`, after its dry-run counts) and the Cloud Run removal plan | P22 |

Commands that need a secret read it from the Keychain inline, for example
`TF_VAR_agent_password="$(security find-generic-password -s galla-agent-password -w)" make -C deploy …`.

---

## 6. Phases

### P6 — Backend: accounts without defaults, agent role, Google sign-up

**Status: ✅ Done (6 Dec 2026)** — merged to main (`a2ad3df`, PR #7; follow-up `fabea65`). Hand-off: [p6-dev.md](p6-dev.md).

**Lane A · Depends on:** nothing · **Blocks:** P10b, P12, P13 · **Time box:** 75 min · **Branch:** `p6-backend-accounts`

**Goal.** No account exists unless a Google sign-up or the deploy configuration creates it.
Owners sign in and register with Identity Platform ID tokens (§3.3). The agent has its own
read-only account bound to one shop.

**You need to know.**
- Entry point and routes: `backend/cmd/server/main.go` (`Routes()`, `SeedDemo()` at ~line 1197,
  startup seeding at ~line 1252, GraphQL dispatch in `a.graphql`, `login` resolver, JWT check).
- Auth: `backend/internal/auth` (`HashPassword` = salted SHA-256, `Sign`, `Parse`, `Claims`).
- Store: `backend/internal/store/store.go` (`User{ID, Email, ShopID, PassHash}`, `MemStore`,
  `Save`/`Load` of `store.json`). Config: `backend/internal/config` (`config.Load(lookup)`).
- Schema: `backend/internal/graph/schema.graphqls`. Contract examples:
  `backend/internal/contract/examples/` (`02-login.json` uses the default account today).
- The nightly job in `main.go` processes `shop-1` only; it must loop over all shops.
- Tests run with `docker compose --profile test run --rm backend-test` (Go 1.22, `-race`).

**Do.**
1. **Remove the default account.** Delete the startup call to `SeedDemo`. Move the seed into a
   test-only helper (`_test.go` or `internal/testseed`) used by existing tests. An empty store
   starts with no shops and no users. Remove `owner@mondal.store`/`demo1234` from
   `backend/README.md`, `agent/.env.example`, `start.js`, `README.md`; local values come from
   git-ignored `.env` files created from `.env.example` (placeholders only).
2. **Agent account.** Config reads `AGENT_EMAIL`, `AGENT_PASSWORD` (≥ 20 chars), `AGENT_SHOP_ID`
   (§3.7). On every start, if all three are set, upsert the agent user (role `AGENT`, bcrypt hash)
   for that shop; if `AGENT_SHOP_ID` names no existing shop, log a warning and create nothing.
   Partial configuration is a config error.
3. **Roles.** `Claims` and `User` get `Role`. `AGENT` tokens: queries for their shop only; every
   mutation except `login` → `FORBIDDEN`; upload → 403 `FORBIDDEN`. Old stores load (empty role
   on an owner = `OWNER`).
4. **Passwords.** bcrypt (cost 12) for every new hash; a legacy SHA-256 hash verifies once and
   is re-hashed. `login` for a user without a password → same `UNAUTHENTICATED` as a wrong one.
5. **Identity verifier** `backend/internal/identity`: verifies §3.3 rules; keys from an injected
   `KeySource` (production: fetch
   `https://www.googleapis.com/service_accounts/v1/jwk/securetoken@system.gserviceaccount.com`,
   cache by `Cache-Control`, refetch on unknown `kid` at most once a minute). Emulator mode
   (`IDENTITY_EMULATOR_HOST`) accepts unsigned emulator tokens, checks `iss`/`aud`/`exp`; startup
   fails if emulator mode and `K_SERVICE` are both set.
6. **Resolvers** `signInWithGoogle`, `registerShop` per §3.3; `me` returns `role`. Store:
   `User.GoogleUID`, lookup by uid. Shop timezone must load with `time.LoadLocation`.
7. **Nightly job** runs for every shop in its own timezone.
8. **Contract:** update `02-login.json` to the agent account; add `14-sign-in-with-google.json`,
   `15-register-shop.json`; the contract test mints emulator-style tokens.
9. **Local stack:** add `identity-emulator` to `docker-compose.yml` (Firebase Auth emulator,
   pinned `firebase-tools` version, project `demo-galla`); backend gets `IDENTITY_*` and
   `AGENT_*` from `backend/.env`. Add `scripts/dev-signup.sh` (§3.6).
10. **Agent repo files:** `agent/.env.example` placeholders; agent integration tests read the
    agent login and shop from env (set by `dev-signup.sh` + `backend/.env`), no literals.

**Do not.** Change existing query/mutation shapes beyond §3.3; touch `frontend/`, `mobile/`,
`deploy/`; log tokens, passwords or emails at info level.

**Tests (fail without the change).** Empty store has no users and `login` with the old demo
login fails; agent upsert on start (create, password change, shop missing, partial config);
`AGENT` refused on every mutation and on upload, allowed on its shop's queries, `FORBIDDEN` on
another shop; bcrypt + legacy re-hash; identity verifier: valid, wrong `aud`, wrong `iss`,
expired, future `iat`, `email_verified=false`, provider ≠ google.com, unknown `kid` (one
refetch), bad signature, `alg:none` outside emulator mode, emulator refused with `K_SERVICE`;
`signInWithGoogle` new uid creates nothing; `registerShop` creates shop + owner + device, JWT
`shopId` = new shop, idempotent, bad input stores nothing, new owner gets `FORBIDDEN` on another
shop; nightly job covers two shops in different timezones; contract examples 02, 14, 15.

**Done when.** `backend-test` green with `-race`; coverage ≥ 80 % on `internal/identity` and
`internal/auth`; `docker compose up` + `scripts/dev-signup.sh` creates an owner, uploads
`FIXTURE:hi-credit-suresh`, sees a pending khata; `agent-test` integration green against it;
`grep -rn "demo1234" backend agent start.js README.md` finds nothing outside test helpers.

**Hand-off.** `p6-dev.md`: changed files, re-pointed tests (by name), gate output, new env vars.

---

### P7 — Web dashboard: "Continue with Google" sign-in and shop registration

**Status: ✅ Done (6 Dec 2026)** — merged to main (`0825ffc`). Hand-off: [p7-dev.md](p7-dev.md). Open: the Google popup was not driven end to end by automation.

**Lane B · Depends on:** contract §3 only (use mocks; integrate with P6 when it lands) · **Blocks:** P10b · **Time box:** 75 min · **Branch:** `p7-dashboard-google`

**Goal.** The dashboard login screen offers only **Continue with Google**. A new Google user
fills "Set up your shop" and lands in their new shop.

**You need to know.**
- Login route `frontend/src/app/routes/login.tsx` (+ `login.test.tsx`), API call
  `frontend/src/features/auth/api/login.ts`, operations `frontend/src/graphql/operations.ts`,
  router `frontend/src/app/router.tsx`, i18n `frontend/src/lib/i18n.tsx`.
- Pages already take the shop from the session (`frontend/src/testing/architecture.test.ts`
  forbids `MOCK_SHOP`). Keep it that way: the session shop must come from `AuthPayload.shop` of
  `signInWithGoogle` / `registerShop`.
- Styling: SCSS with BEM, one SCSS file per component, design tokens from `frontend/src/design`.
- Tests: Vitest via `docker compose --profile test run --rm frontend-test`.
- Settings page should show the shop id (the user copies it for P12).

**Do.**
1. Add `firebase` (pinned) and an `IdentitySignIn` interface (`signIn(): Promise<{idToken}>`,
   `signOut()`); implementation: `getAuth`, `GoogleAuthProvider`, `signInWithPopup`, and
   `connectAuthEmulator` when `VITE_IDENTITY_EMULATOR_URL` is set. Config `VITE_FIREBASE_API_KEY`,
   `VITE_FIREBASE_AUTH_DOMAIN` (add to `.env.example` and the Dockerfile build args).
2. Login screen: product name, one **Continue with Google** button (Google brand guidelines),
   error area. Remove the email/password form.
3. `NEEDS_REGISTRATION` → "Set up your shop" (shop name, owner name prefilled from
   `displayName`, language hi/bn/en, timezone default Asia/Kolkata) → `registerShop`.
4. Store token and shop from `AuthPayload` in the existing session; logout signs out of
   Firebase too. On `UNAUTHENTICATED` → login (existing behaviour).
5. Settings shows the shop id with a copy button.
6. All strings in i18n (en, hi, bn).

**Do not.** Touch `backend/`, `mobile/`, `deploy/`; keep any email/password UI; hard-code a shop.

**Tests.** Button calls `IdentitySignIn.signIn` then `signInWithGoogle` with the token;
`SIGNED_IN` stores session and navigates; `NEEDS_REGISTRATION` shows the form with prefilled
owner name; submit sends `registerShop` with trimmed values; validation errors shown and no call;
backend error shown; popup closed by user shows no error; after registration, pages query with the new shop's id; logout clears both sessions.

**Done when.** `frontend-test` green; `npm run build` in Docker passes; against the local stack
(P6 + emulator) a new emulator Google account registers and sees an empty Today page.

**Hand-off.** `p7-dev.md` with changed files, screenshots of login and register screens.

---

### P8 — Mobile: "Continue with Google" on web, Android and iOS

**Status: ✅ Done (6 Dec 2026)** — merged to main (`ee38d76`), with the start-up splash. Hand-off: [p8-dev.md](p8-dev.md). Open: native Android/iOS Google sign-in not yet run on a device (needs §5 U4/U5 and P10b).

**Lane C · Depends on:** contract §3 only (mocks first) · **Blocks:** P10b (web), P13 · **Time box:** 75 min web, +45 min native · **Branch:** `p8-mobile-google`

**Goal.** The mobile login screen offers only **Continue with Google** on every platform, with the
same register step as the dashboard. Web first; native Android and iOS second (cut first if late).

**You need to know.**
- Read `p4-mobile-guide.md` (rules) and `mobile/README.md` (run commands, platform notes).
- Login screen `mobile/app/login.tsx`; auth `mobile/src/features/auth/` (`session.tsx`,
  `AuthGate.tsx`); API client `mobile/src/lib/api.ts` + `client.ts`; config
  `mobile/src/lib/config.ts` + `mobile/app.config.ts` (`extra`, embedded at native build time:
  rebuild after a change); i18n `mobile/src/lib/i18n.tsx`; tokens `mobile/src/design`.
- Route tests live in `mobile/__tests__/app/` (expo-router bundles every file under `app/`).
- Android package `store.galla.voicebookkeeper`; dev builds only (no Expo Go).
- Gate: `docker compose --profile test run --rm mobile-test` (Jest, coverage, lint, types).

**Do.**
1. `IdentitySignIn` interface in `src/features/auth/identity/` with:
   - web: Firebase JS `signInWithPopup` (+ emulator when `EXPO_PUBLIC_IDENTITY_EMULATOR_URL`);
   - native: `@react-native-google-signin/google-signin` (config plugin; `webClientId` from
     `EXPO_PUBLIC_GOOGLE_WEB_CLIENT_ID`, iOS URL scheme from `EXPO_PUBLIC_GOOGLE_IOS_URL_SCHEME`)
     → Google ID token → Firebase `signInWithCredential` → Identity Platform ID token. Against the
     emulator, native uses the emulator's fake credential instead.
2. Login screen: one **Continue with Google** button; remove the email/password form. Register
   screen as in P7 §3.5 (design tokens, i18n en/hi/bn).
3. Session keeps token and shop from `AuthPayload`; logout signs out of Firebase/Google too.
4. `app.config.ts` and `.env.example`: new `EXPO_PUBLIC_*` keys (placeholders).
5. README: Google sign-in setup per platform (OAuth clients U4/U5, rebuild needed).

**Do not.** Touch `backend/`, `frontend/`, `deploy/`; break the recorder/upload queue; add raw
colours or untranslated strings.

**Tests.** Same cases as P7 with a fake `IdentitySignIn`; platform selection (web → Firebase
popup, android/ios → native module) via injected `Platform.OS`; cancelled native sign-in shows no
error; Play-services-missing error shown translated.

**Done when.** `mobile-test` green; web: emulator sign-up works against the local stack; native
(if done): Android dev build signs in with a real Google test account against the cloud API
(after P10b). If native is cut, the README says native sign-in is pending.

**Hand-off.** `p8-dev.md` (append) with platforms verified and how.

---

### P9 — Terraform: Identity Platform, agent account, no default login

**Status: ✅ Done (6 Dec 2026)** — merged in `234cc1c`; applied and verified live in P10 (all 12 APIs, Identity Platform with the Google provider, Auth keys, `make -C deploy check` 235/235). Hand-off: [p9-dev.md](p9-dev.md), [first-deploy.md](first-deploy.md).

**Lane D · Depends on:** nothing (offline `make -C deploy check`) · **Blocks:** P10a, P10b · **Time box:** 60 min · **Branch:** `p9-infra-identity`

**Goal.** Terraform configures Identity Platform with Google sign-in, passes the agent account to
the API, removes every default login, and lets the agent deploy wait for a real shop id.

**You need to know.**
- Read `deploy/terraform/README.md`. Layout: `bootstrap/` (APIs, state bucket),
  `envs/demo/` (wiring, `variables.tf`, `terraform.tfvars.example`), `modules/` (iam, storage,
  secrets, cloud_run, agent_engine, gemini_enterprise, artifact_registry), `deploy/Makefile`
  (`cloud-up` = bootstrap → infra → images → deploy → smoke), `deploy/smoke.sh`,
  `deploy/cloudbuild.yaml`.
- Service accounts today (least privilege): `galla-api` (aiplatform.user; object user on the data
  bucket; accessor on `jwt-secret`), `galla-web` (none), `galla-agent` (aiplatform.user; accessor
  on `agent-password`), `galla-build` (log writer; source bucket viewer; repo writer). Tests in
  `modules/*/tests/` forbid broad roles.
- Checks: `make -C deploy check` (fmt, validate, `terraform test` with mocked provider, tflint,
  shellcheck).

**Do.**
1. `bootstrap`: enable `identitytoolkit.googleapis.com` and `apikeys.googleapis.com`.
2. New module `modules/identity_platform`: `google_identity_platform_config` (authorized
   domains: `localhost`, the `galla-web` host, `<project>.firebaseapp.com`);
   `google_identity_platform_default_supported_idp_config` `google.com` (client id variable,
   client secret sensitive variable `google_oauth_client_secret`); a browser API key
   (`google_apikeys_key`) restricted to `identitytoolkit.googleapis.com` and the web host
   referrers. Outputs: `api_key`, `auth_domain`.
3. `galla-api` env: `IDENTITY_PROJECT_ID`, `AGENT_EMAIL`, `AGENT_SHOP_ID`; secret env
   `AGENT_PASSWORD` from `agent-password` → grant `galla-api` accessor on that secret only.
4. `agent_email`: no default; example `agent@galla.app`. `shop_id`: default empty; when empty,
   Agent Engine and Gemini Enterprise registration are **skipped** (count 0) and the API runs
   without an agent account. Password validation: ≥ 20 chars.
5. `cloudbuild.yaml` + `Makefile`: pass `_FIREBASE_API_KEY`, `_FIREBASE_AUTH_DOMAIN` to the web
   image build (and mobile web if built there).
6. `smoke.sh`: no default email; with agent login + shop → existing read checks; always check
   `signInWithGoogle(idToken:"bad")` → `UNAUTHENTICATED`, `login` with the old demo login →
   `UNAUTHENTICATED`, and an agent token calling `triggerProcessing` → `FORBIDDEN`.
7. Remove `owner@mondal.store` from `terraform.tfvars.example`, README and module tests (tests
   use a neutral fixture such as `agent@example.test`).
8. Set in `terraform.tfvars.example` comments: GE app `build-with-gemini_1796533046641`, location
   `global`.

**Do not.** Grant any project-wide role beyond today's; write secrets to tfvars or state outputs
other than the (public) API key; touch `backend/`, `frontend/`, `mobile/`.

**Tests (`terraform test`, mocked).** Identity config + Google IdP created with given client id;
API key restricted to identitytoolkit; no agent engine/registration when `shop_id` empty; api
gets `AGENT_PASSWORD` from the secret and `galla-api` is accessor on it only; `agent_email` has no
default; password < 20 rejected; no `owner@mondal.store` anywhere (grep test); IAM tests still
forbid broad roles.

**Done when.** `make -C deploy check` green; `bash -n` + shellcheck on changed scripts.

**Hand-off.** `p9-dev.md` with new variables and the exact `make` commands for P10.

---

### P10 — Provision and deploy

**Status: ✅ Done (6 Dec 2026)** — API and dashboard live on Cloud Run (`galla-api-00002-g75`, `galla-web-00002-pgs`, images `0fe08f50d9be`); `smoke.sh` green; `/health` → `mock:false, gemini:"google"`; judge shop `shop-c57d64faaf61` kept across a new revision; independent verifier passed. Rollout fixes merged (`4aa9b19`, `1401fd5`, `17f4a95`). **Open: U7** — no owner has signed up with Google on the cloud dashboard yet (the store holds only the judge shop); P12 needs that shop id. Log: [first-deploy.md](first-deploy.md).

**Lane A (after P6) · Depends on:** P9 (P10a), P6 + P7 (+ P8 web) merged (P10b) · **Blocks:** P11, P12, P13 · **Time box:** P10a 20 min, P10b 30 min

**Goal.** Everything except the agent runs on Cloud Run in `build-with-gemini-516904` with live
Gemini and Google sign-in.

**Judge prototype.** Both clients show the existing Google option and an email/password form.
An administrator creates the judge identity in Identity Platform. The API provisions the
dedicated shop from the configured UID and email. The judge signs directly into that shop.
Use the same shared demo shop for this account across the dashboard and mobile.
Record the rollout and verification in [first-deploy.md](first-deploy.md).

**You need to know.** `deploy/Makefile` targets (`bootstrap`, `infra`, `images`, `deploy`,
`smoke`, `cloud-up`); `gcloud` path `~/google-cloud-sdk/bin/gcloud`; secrets come from the
Keychain (§5); every apply waits for the user's approval (U6). `terraform.tfvars` (git-ignored)
values: `project_id = "build-with-gemini-516904"`, `region = "asia-south1"`,
`gemini_enterprise_app_id = "build-with-gemini_1796533046641"`,
`gemini_enterprise_location = "global"`, `agent_email = "agent@galla.app"`, `shop_id = ""`,
Google OAuth web client id from U4.

**Do.**
- **P10a (now, parallel with P6–P8):** `make -C deploy bootstrap infra PROJECT=…` → APIs,
  state bucket, service accounts, repository, buckets, secrets, Identity Platform.
- **P10b:** `make -C deploy images deploy smoke PROJECT=…` with the merged commit.
- Record first-apply problems and fixes (API propagation, IAM delays, Agent Engine service agent
  permissions) in [first-deploy.md](first-deploy.md).

**Do not.** Use `AUTO_APPROVE`; reuse any local password; change source except agreed fixes.

**Done when.** `smoke.sh` passes on Cloud Run; public `/health` → `mock:false, gemini:"google"`; the
user signs up with Google on the cloud dashboard (U7) and sees an empty shop; data survives a new
revision.

**Hand-off.** URLs of `galla-api` and `galla-web`, image tag, the user's shop id.

---

### GKE track (v4): the proposed architecture on GKE — P15–P22

> **Why.** Slide 7 of the submission (`GallaAI_Idea_submission.pdf`, "Architecture diagram of the proposed solution") and
> [architecture.md](architecture.md) (ADR-005, 008, 013–016, 021, 028–032) describe the target system. It is
> **GKE Autopilot**: an api-gateway plus four services on **Pub/Sub**, **Cloud SQL** behind the record-service, and the
> **Gemini Decisions API** for line labels. The Cloud Run monolith from P10 proves the product. This track builds the
> proposed architecture and loads the real demo data for the judges. P11 is done and is **not** repeated: its accuracy
> gate becomes a regression gate on GKE (P22).
>
> **Order of work:** P15 freezes the contract. P16 (infrastructure) and P17–P19 (services) run in parallel. P20 (gateway) follows P17. P21 (clients)
> builds against the P15 contract and is checked against P20. P22 releases, migrates, loads the demo data and retires Cloud Run.
> The old P12–P14 then run on GKE. There is no fixed deadline, so each phase gives an effort estimate in agent-hours.

#### Decisions for the GKE track (agreed with the user, 6 Dec 2026)

| Topic | Decision |
|---|---|
| Compute | One **GKE Autopilot** regional cluster `galla` in `asia-south1`, private nodes. Namespaces `galla` (production) and `galla-staging` |
| Workloads | `api-gateway`, `voice-service`, `transcript-service`, `analysis-service`, `record-service`, `dlq-handler` (Go) and `web` (nginx, dashboard). Each is a Deployment with its own image tagged with the commit |
| Events | Pub/Sub topics `audio.uploaded`, `transcript.ready`, `transcript.cleaned`, `day.close`, `day.ready`, `analysis.ready`, plus one dead-letter topic per consumer. Messages carry IDs and object paths only (§3.8) |
| Autoscaling | **KEDA** (`gcp-pubsub` scaler, Workload Identity auth) for the queue consumers, with HPA for `api-gateway`, `web` and `analysis-service`. Min and max pods follow ADR-031 |
| Records database | **Cloud SQL for PostgreSQL 16**, private IP only, IAM database authentication through the Cloud SQL Auth Proxy sidecar, **row-level security per shop**. **record-service is the only writer of the business tables** (ADR-021). Money is stored in paise |
| Line labels | **Gemini Decisions API** (`gemini-decision-1`, Gemini Developer API, key in Secret Manager `gemini-decisions-api-key`). It sees **masked lines only** and runs outside Mumbai (ADR-005 exception). Gemini 3.5 Flash-Lite in Mumbai is the fallback |
| Audio cleanup | voice-service runs FFmpeg decode → RNNoise (FFmpeg `arnndn`) → Silero VAD (ONNX). No speech means no Gemini call |
| Models | Audio `gemini-3.5-flash` (measured in P11; the PDF says Flash-Lite, and the model stays configuration), text `gemini-3.5-flash`, both in `asia-south1` |
| Upload | **Signed URL** upload (ADR-008): `POST /v1/uploads` → `PUT` to Cloud Storage → `POST /v1/uploads/{id}/complete`. The old `POST /api/upload/chunk` stays on the gateway until P22, then it is removed |
| Processing | Asynchronous. `triggerProcessing` starts a run and returns `RUNNING`, and clients poll `processingStatus`. Cloud Scheduler sends the daily `day.close` at 00:05 IST |
| Hostnames | `api.<IP>.sslip.io` and `app.<IP>.sslip.io` (production), `api-staging.<IP2>.sslip.io` and `app-staging.<IP2>.sslip.io` (staging). Reserved global static IPs, GKE Ingress, Google-managed certificates |
| Delivery | Cloud Build (tests, images) → Artifact Registry (vulnerability scan; a critical finding stops the release) → **Cloud Deploy**: staging → approval (U10) → production **canary** 25% → 50% → 100% |
| Cloud Run | `galla-api` and `galla-web` stay live as the fallback until the P22 gates pass. Then Terraform removes them (U11) |
| Existing data | A one-off migration copies **shops, users, shop members and devices** from `store.json` to Cloud SQL with the same IDs, so `shop-c57d64faaf61` and the judge sign-in keep working. The P11 records are **not** copied; the demo loader regenerates them from the clips |
| Demo data | The 4 `audio-sample/` clips go through the real GKE pipeline into the demo (judge) shop and are left in a **mixed** state (P22 §Demo data). No seeded or invented output (ADR-036) |

**Dependency policy (changes the stdlib-only rule of `backend/` for this track).**
- Allowed: `github.com/jackc/pgx/v5`, the PostgreSQL driver, because the standard library has none.
- Allowed: `github.com/yalue/onnxruntime_go` (cgo, voice-service image only) to run Silero VAD.
- Pub/Sub, Cloud Storage (including V4 signed URLs through IAM `signBlob`), Secret values and the Decisions API use **small stdlib REST clients** with an injected `Doer`. This is the pattern of `internal/gemini`, so unit tests stay offline.
- Any other dependency: stop and ask.

#### Target layout (created in P15, filled by P17–P21)

```
backend/
  cmd/
    api-gateway/        GraphQL + REST, auth, signed URLs, publishes events            (P20)
    voice-service/      audio.uploaded → cleanup → Gemini transcription → transcript.ready (P18)
    transcript-service/ transcript.ready → mask → Decisions API → redact → transcript.cleaned (P18)
    analysis-service/   day.ready → extraction + daily summary → analysis.ready; chat (P19)
    record-service/     analysis.ready → checks → one SQL transaction; owner decisions  (P17)
    dlq-handler/        dlq.* → failed_messages; redrive CLI                          (P17)
    migrate/            schema migrations, import-store, demo-reset                    (P17)
    fake-gemini/        + fake Decisions endpoint for the local stack                 (P15)
    server/             Cloud Run monolith, kept building until P22 retires it
  internal/
    events/  pubsub/  gcs/  db/  decisions/  audio/  mask/  evidence/  match/  (new)
    auth/ config/ contract/ gemini/ identity/ llm/ stt/ store/ fixtures/      (existing; shared)
deploy/
  k8s/base/ + k8s/overlays/{staging,prod}/   kustomize manifests      (P16)
  skaffold.yaml, cloudbuild-gke.yaml (pipeline itself: modules/clouddeploy) (P16)
  terraform/modules/{network,gke,gke_iam,gke_secrets,cloudsql,pubsub,scheduler,ingress_ip,clouddeploy}; envs/demo-k8s (KEDA) (P16)
```

Shared logic moves into `internal/` packages that both the monolith and the new services import. Until P22, the Cloud Run
monolith and the GKE services therefore run the same evidence, matching and prompt code.

---

### P15 — Contract v4, database schema and shared packages

**Status: ✅ Done (6 Dec 2026)** — events, Pub/Sub, Cloud Storage (V4 signing matches 18 Google conformance vectors), Decisions API client and fake, Cloud SQL schema with forced RLS and per-service roles, per-service config, v4 contract (18 schemas, 40 examples), local v4 stack. The full backend race suite and the integration suite (Postgres 16, Pub/Sub emulator, fake-gcs-server) pass. **Re-tested 6 Dec 2026 (start of P19):** `go test -count=1` on the 9 P15 packages passes 9/9. **Open: your review of the v4 contract**, which freezes it. On main as `38831a3` (branch `p15-contract-v4`, `0ad2e19`). Hand-off: [p15-dev.md](p15-dev.md).

**Lane A · Depends on:** P11 (done) · **Blocks:** P16–P21 · **Effort:** about 6 agent-hours · **Branch:** `p15-contract-v4`

**Goal.** One frozen contract that lets P16–P21 work in parallel: events, REST upload, GraphQL additions, internal
service APIs, the SQL schema with RLS, and tested shared packages with fakes.

**You need to know.** §3.8 (this phase writes it down in full and freezes it). The data model is architecture.md §4. ADR-008, 014, 016,
021, 028 and 029 apply. The existing contract examples are in `backend/internal/contract/examples/` and
`TestContract_ExamplesMatchServer_EndToEndWithFakeGemini`.

**Do.**
1. **Contract files** in `backend/internal/contract/v4/`:
   - a JSON Schema and one example per event (§3.8);
   - REST upload examples (create, duplicate, complete, checksum mismatch, bad format);
   - examples of the internal HTTP APIs of record-service and analysis-service;
   - the new GraphQL operations.

   Update `backend/internal/graph/schema.graphqls` (additive, apart from the `triggerProcessing` semantics) and `docs/api-contract.md` (a v4 section).
2. **SQL schema** in `backend/internal/db/migrations/0001_init.sql` (embedded, forward-only, with a `schema_migrations` table):
   - **Tables:** every table in architecture.md §4, plus `processing_runs` (id, shop_id, date, state, stage, counts, started_at, finished_at) and `upload_intents` (upload id, shop, device, seq, checksum, size, codec, expires_at).
   - **Columns:** `shop_id` on every business table; `amount_paise BIGINT`; an `evidence` JSONB holding session, line IDs, words, start and end seconds.
   - **Row-level security:** enabled and **forced** on every shop table, with the policy `shop_id = current_setting('app.shop_id')`.
   - **Roles and grants:**
     - `galla_gateway`: read the business tables; write `shops`, `users`, `shop_members`, `devices`, `audio_chunks`, `upload_intents`, `processing_runs` (insert) and `chat_messages`.
     - `galla_record`: write the business tables, `sessions`, `customers`, `audit_log`, `processed_messages`, `processing_runs` (update) and `demand_heatmap`.
     - `galla_analysis`: read only.
     - `galla_dlq`: `failed_messages` and status columns.
     - `galla_migrator`: owner.
3. **Shared packages**, each with an interface, a fake and unit tests:
   - `internal/events`: types, topic names, validation.
   - `internal/pubsub`: REST publish and pull (ack, modifyAckDeadline). The in-memory fake has redelivery and moves a message to the DLQ after N attempts.
   - `internal/gcs`: get, put, delete, and V4 signed URLs through IAM `signBlob`; a fake.
   - `internal/db`: pgx pool; `WithShop(ctx, shopID, fn)` runs `fn` in a transaction after `SET LOCAL app.shop_id`; migrations runner.
   - `internal/decisions`: client and fake.
   - `internal/config`: one struct per service, read once.
4. **Local stack** in `docker-compose.yml`, profiles `v4` and `test`:
   - `postgres:16`;
   - the Pub/Sub emulator;
   - `fake-gcs-server`;
   - `fake-gemini` extended with a fake Decisions endpoint;
   - the existing `identity-emulator`.

   Add `docker compose --profile test run --rm backend-integration`, which runs `go test -tags=integration ./...` against these containers only.
5. **Dockerfile targets.** One multi-target `backend/Dockerfile` with one target per service:
   - `voice-service` and `transcript-service` on `debian:bookworm-slim` with FFmpeg, the RNNoise model file and ONNX Runtime;
   - the others on distroless static, running as a non-root user.

**Do not.** Change behaviour of the Cloud Run monolith, or remove v3 operations.

**Tests.**
- Every v4 example validates against its schema.
- Fake Pub/Sub delivers at least once, redelivers on nack, and dead-letters after the 5th attempt.
- RLS forbids cross-shop reads and writes (integration, real Postgres), including for a role that forgot the shop filter.
- Migrations apply on an empty database and are idempotent.
- The signed URL matches Google's V4 test vectors, run offline.
- `go test ./...` stays green for the monolith.

**Done when.** The contract is reviewed by the user (it is frozen from then on). The unit and integration suites are green. `docker compose --profile v4 up`
starts all dependencies.

**Hand-off.** `p15-dev.md` with the frozen contract summary, roles and grants, and how to run the local v4 stack.

---

### P16 — Infrastructure: GKE Autopilot, Cloud SQL, Pub/Sub, KEDA, Cloud Deploy (Terraform)

**Status: ✅ Done (6 Dec 2026) — applied and verified live.** Built on `p16-gke-infra` (merged to `main`), applied and verified on `p16-gke-apply`.
- **Built:** Terraform modules `network`, `gke`, `cloudsql`, `pubsub`, `scheduler`, `gke_iam`, `gke_secrets`, `ingress_ip` and `clouddeploy`. They are wired into `envs/demo` behind `gke_enabled` (off: the plan is unchanged). KEDA is in a new root, `envs/demo-k8s`.
- **Kubernetes:** `deploy/k8s` (base, `settings` component, `prod` and `staging` overlays, policy), `deploy/skaffold.yaml`, `deploy/cloudbuild-gke.yaml`, and the Makefile targets.
- **Applied & verified live:**
  - U10 plan (`270 to add, 2 Identity Platform updates, 0 to destroy`, Cloud Run untouched) approved and applied (`envs/demo` + KEDA 2.21.1 in `envs/demo-k8s`).
  - U9 Decisions API key stored in Keychain and pushed to Secret Manager `galla-gemini-decisions-api-key` version 1 via `make -C deploy decisions-key`.
  - Real `sslip.io` hosts (`136.81.130.241` prod, `136.68.87.10` staging) written to overlays and `deploy/skaffold.yaml` via `make -C deploy k8s-hosts`.
  - KEDA Ready (3/3 deployments Available in namespace `keda`), debug pod as `record-service` ran `SELECT 1` against `galla-pg` (`galla_staging`) via Auth Proxy + IAM auth, and Pub/Sub `stg-voice` dead-lettered a 5× nacked message to `stg-dlq.voice` (`stg-dlq-voice`).
  - Cloud Run `galla-api` (`/health` → `ok`, `mock:false`, `gemini:google`) and `galla-web` (200) stayed untouched.
  - `deploy/check.sh` and `make -C deploy k8s-check` green (kubeconform 98/98, conftest 19/19).
- Hand-off: [p16-dev.md](p16-dev.md), [first-deploy.md](first-deploy.md).


**Lane D · Depends on:** P15 (names in §3.8) · **Blocks:** P22 · **Effort:** about 8 agent-hours (+ apply time) · **Branch:** `p16-gke-infra`

**Goal.** All cloud resources of the target architecture are defined in Terraform and applied (U10). The Kubernetes manifests exist,
and Cloud Deploy can roll them out. Cloud Run is untouched.

**You need to know.** `deploy/terraform/README.md` and the P9/P10 hand-offs. Use the tools from
`/private/tmp/galla-first-deploy-tools/bin`. The demo env lock file needs the `darwin_arm64` checksums: add them with
`terraform providers lock -platform=darwin_arm64 -platform=linux_amd64 -platform=linux_arm64` and commit the lock
(first-deploy.md P11 entry). Applies need `USER_PROJECT_OVERRIDE=true GOOGLE_BILLING_PROJECT=build-with-gemini-516904`.

**Do (Terraform).**
1. **`bootstrap`.** Enable `container`, `sqladmin`, `servicenetworking`, `pubsub`, `cloudscheduler`, `clouddeploy`,
   `containerscanning`, `iamcredentials` and `generativelanguage` (the Decisions API).
2. **`modules/network`.** VPC `galla-vpc` and a subnet in `asia-south1` with secondary ranges for pods and services.
   Private Google Access on. Private Service Access range for Cloud SQL.
3. **`modules/gke`.** Autopilot regional cluster `galla`: private nodes, release channel `REGULAR`, deletion protection on.
   Control plane access goes through the **DNS-based endpoint** (every call checked by IAM), and the IP endpoint is closed.
   If Cloud Deploy cannot reach the DNS-based endpoint, add a Cloud Build private pool in `galla-vpc` plus authorized networks
   (operator IP and that pool). **Stop and ask** before opening the endpoint to the internet.
4. **`modules/cloudsql`.**
   - Instance `galla-pg`: POSTGRES_16, Enterprise, `db-custom-1-3840`, zonal (cost; HA is backlog), private IP only, `cloudsql.iam_authentication=on`.
   - Backups with point-in-time recovery; deletion protection on.
   - Databases `galla` and `galla_staging`.
   - IAM database users for the service accounts.
5. **`modules/pubsub`.**
   - The topics in §3.8 and `dlq.<consumer>` topics.
   - One pull subscription per consumer: ack deadline 120 s (voice 600 s), retry policy 10–600 s, dead-letter policy `max_delivery_attempts = 5`, retention 7 days.
   - The Pub/Sub service agent gets publisher rights on the DLQs and subscriber rights on the sources.
   - Staging uses the `stg-` prefix.
6. **`modules/scheduler`.** Job `galla-day-close`, cron `5 0 * * *`, time zone `Asia/Kolkata`, publishing to `day.close` with `{"kind":"scheduled"}`.
7. **`modules/iam`.**
   - **Service accounts:** one Google service account per workload: `galla-gw`, `galla-voice`, `galla-transcript`, `galla-analysis`, `galla-record`, `galla-dlq`, `galla-keda`, plus `galla-deploy` (Cloud Deploy).
   - **Workload Identity:** each is bound to exactly one Kubernetes service account in each namespace.
   - **Roles, least privilege:**
     - `aiplatform.user`: voice, transcript (fallback) and analysis;
     - `storage.objectUser` on the data bucket: gateway, voice, transcript, analysis;
     - `pubsub.publisher` and `pubsub.subscriber` per topic and subscription;
     - `cloudsql.client` and `cloudsql.instanceUser`: gateway, record, analysis, dlq;
     - `iam.serviceAccountTokenCreator` on itself: gateway, for signing URLs;
     - `secretmanager.secretAccessor` per secret;
     - `monitoring.viewer`: KEDA.
   - **Never** `owner`, `editor`, `storage.admin` or `cloudsql.admin`.
8. **`modules/secrets`.** Add `gemini-decisions-api-key` (value from `TF_VAR_gemini_decisions_api_key`, U9) and `internal-api-token` (random). `jwt-secret` and `agent-password` stay.
9. **`modules/keda`.** `helm_release` for `kedacore/keda` (pinned version) in namespace `keda`; its Kubernetes service account is bound to `galla-keda`.
10. **`modules/ingress_ip`.** Two global static IPs (production and staging). Outputs the four sslip.io hostnames.
11. **`modules/clouddeploy`.**
    - Delivery pipeline `galla` with targets `staging` (namespace `galla-staging`) and `prod` (namespace `galla`, `require_approval = true`).
    - Canary strategy with `serviceNetworking` at 25% and 50%, verify step `smoke`.
12. **`modules/identity_platform`.** Add `app.<IP>.sslip.io` and `app-staging.<IP2>.sslip.io` to the authorized domains and to the web API key referrers.
13. **`modules/artifact_registry`.** Vulnerability scanning on.

**Do (Kubernetes, `deploy/k8s/`, kustomize).**
- **Base:**
  - namespace and Kubernetes service accounts annotated for Workload Identity;
  - the 7 Deployments with resources, readiness and liveness probes, `runAsNonRoot` and a read-only root filesystem;
  - the Cloud SQL Auth Proxy as a native sidecar, with `--auto-iam-authn --private-ip`, for gateway, record, analysis and dlq;
  - Services;
  - **NetworkPolicies:** default deny; the Ingress may reach gateway and web; the gateway may reach record-service and analysis-service on their internal ports; transcript-service may reach record-service (names for masking); egress to Google APIs only;
  - PodDisruptionBudgets for gateway and web;
  - HPA for gateway, web and analysis;
  - KEDA `ScaledObject`s (gcp-pubsub, `subscriptionSize`) for voice (0–5), transcript (0–5), record (0–3) and dlq (0–1), with a `TriggerAuthentication` using the GCP pod identity;
  - an Ingress with a `ManagedCertificate` for `api.*` and `app.*`, a `FrontendConfig` that redirects HTTP to HTTPS, and a `BackendConfig` with health path `/health`;
  - a `migrate` Job template.
- **Overlays:** `staging` and `prod` set the hostnames, topic and subscription names, the database name, replicas and image tags (set by Skaffold).
- `deploy/skaffold.yaml` and `deploy/clouddeploy.yaml` render and deploy the overlays.

**Do (Makefile, `deploy/Makefile`).**
- Targets: `gke-infra`, `gke-creds`, `k8s-check`, `release` (Cloud Build → `gcloud deploy releases create`), `promote`, `gke-smoke`, and `cloudrun-retire` (used in P22).
- `AUTO_APPROVE` stays refused for these targets.

**Do not.**
- Touch the `cloud_run` modules or the Cloud Run services (P22 retires them).
- Use service account keys.
- Make the cluster nodes public.
- Store any secret value in tfvars or outputs.

**Tests.**
- **`terraform test`, mocked:**
  - the cluster is Autopilot, regional and private;
  - Cloud SQL has a private IP only, IAM auth on and deletion protection;
  - every subscription has a DLQ (5 attempts) and a retry policy;
  - the DLQ IAM for the Pub/Sub service agent exists;
  - each Workload Identity binding is exactly one KSA to one GSA;
  - no forbidden role is granted anywhere;
  - the scheduler has its cron and time zone;
  - the production target requires approval;
  - each secret accessor is scoped to one secret;
  - the authorized domains include the app hosts.
- **`k8s-check`:**
  - `kubeconform` on the rendered base and both overlays;
  - a policy check (conftest) that every container has resources, probes and a non-root user, no privileged pod exists, and default-deny NetworkPolicies are present.
- `make -C deploy check` includes all of the above.

**Done when.**
- `make -C deploy check` is green.
- The saved plan was reviewed and applied (U10): it adds resources only and changes or deletes nothing on Cloud Run.
- KEDA pods are Ready.
- A debug pod reaches Cloud SQL through the proxy with IAM auth.
- A test message on a subscription with no consumer reaches its `dlq.*` topic after 5 attempts. (The `failed_messages` path is checked in P22.)

**Hand-off.** `p16-dev.md` with resources, hostnames, costs (an Autopilot pod estimate, Cloud SQL, LB and IPs) and pause levels
(scale Deployments to 0; stop Cloud SQL; `terraform destroy -target` per module).

---

### P17 — record-service, Cloud SQL data, migration and dead-letter handling

**Status: ✅ Done (6 Dec 2026).** Branch `p17-record-service`.
- **Built:** `internal/evidence`, `internal/match` (monolith rewired to `internal/evidence`, tests untouched and green), `cmd/record-service` (4 Pub/Sub consumers, single-tx Postgres writer under forced RLS, heatmap/summaries/reports, `/internal/v1/decisions/*` & `mask-terms`), `cmd/migrate` (`up`, `import-store`, `demo-reset`), and `cmd/dlq-handler` (7 DLQ subscriptions, `failed_messages`, auto-redrive + operator `redrive` CLI).
- **Verified:** Go 1.22 Docker `backend-test` (`-race`, 24 packages) and `backend-integration` (Postgres 16, Pub/Sub emulator, `fake-gcs-server`, all 10 P15 internal contract examples `i01`–`i10`) green; `service-static` images build for all 3 binaries; scratch live `store.json` dry-run reported `shops=1 users=1 shop_members=1 devices=2`. Hand-off: [p17-dev.md](p17-dev.md), [first-deploy.md](first-deploy.md).

**Goal.** The only writer of business data. It validates every model output, matches customers in code, stores one
analysis in **one SQL transaction**, runs the owner's decisions, and computes the heatmap and estimates. There is no LLM in it.

**You need to know.**
- ADR-018 to 021, 024 and 025 apply, and architecture.md §4 has the data model.
- Monolith logic to port and keep identical:
  - `storeRecords` / `storeSession` in `cmd/server/pipeline.go`: replace unreviewed rows, never replace acted-on rows, content-based IDs (D-23, D-28);
  - `llm.EvidenceCheck`, `AmountInText` and `ValidateExtraction`;
  - `CustomerLedger` and the report and Improvement Score in `cmd/server/shopdata.go`.

**Do (backend).**
1. **Move shared logic.** Move the evidence and validation code to `internal/evidence` and customer matching to `internal/match`. The monolith imports them, so its tests stay green, unchanged.
2. **`cmd/record-service`.** It consumes three subscriptions:
   - **`analysis.ready`.**
     1. Load the analysis object from Cloud Storage.
     2. Check the schema.
     3. **Line IDs:** they must exist in the clean transcript, and they must not be redacted.
     4. **Evidence:** the words must be in the cited line.
     5. **Amount:** it must be in the evidence; otherwise remove it and set reason `UNCLEAR_AMOUNT`.
     6. **Confirming line:** a khata record must cite the owner's confirming line; otherwise `MISSING_CONFIRMING_LINE`.
     7. **Customer matching (ADR-019):**
        - normalize the name: trim honorifics (ji, babu, bhai, da, dada, kaku, kaka, didi; also in Devanagari and Bengali) and fold case and spacing;
        - match against the customer's name and `alternative_names`;
        - 0 matches creates a new customer, 1 match is normal;
        - more than 1 match sets reason `SAME_NAME` with ranked candidates. The clues are the spoken label, an amount equal to the open balance, usual items and the hour.
     8. **Money:** convert to paise.
     9. **Heatmap:** update `demand_heatmap` (day of week × hour in the shop time zone, from chunk `started_at` + line `start_sec`).
     10. Store the daily summary text, and update the sales estimate and report numbers (ADR-025).
     11. Set `processing_runs` to `DONE`.

     All of this happens in **one transaction** inside `WithShop`. Idempotency comes from `processed_messages`.
   - **`transcript.ready` and `transcript.cleaned`:** update the chunk and session status.
   - **`day.close`:** for the shop and date, when every chunk is `CLEANED`, publish `day.ready` with the ordered clean transcript objects. Otherwise nack with a delay; after 30 minutes, publish with the cleaned chunks and mark the missing ones `FAILED_WAITING`.
3. **Internal HTTP** (cluster-only, header `X-Internal-Token`, NetworkPolicy):
   - `POST /internal/v1/decisions/{approve|reject|approve-all-clear|select-customer|update-khata|mark-paid|set-demand-status|add-customer|add-customer-label}`, with shop ID and acting user. Each writes `audit_log`.
   - `GET /internal/v1/shops/{id}/mask-terms` (customer names and labels, for transcript-service).
4. **`cmd/migrate`:**
   - `up`: run the migrations.
   - `import-store --object gs://…/store.json [--dry-run]`: idempotent upsert of shops, users (`identity_subject` = Google uid or `PasswordUID`), shop members and devices, **with the same IDs**. No records are copied.
   - `demo-reset --shop <id> --confirm <id>`: delete the business rows, chunks and sessions of **that shop only**, and its audio and transcript objects.
5. **`cmd/dlq-handler`:**
   - Consume `dlq.*` and write `failed_messages` (IDs and error codes only, never content).
   - Set chunk or session status `FAILED_WAITING` or `CORRUPT`.
   - Redrive `TEMPORARY` errors automatically, with backoff and at most 3 redrives.
   - `dlq-handler redrive --id|--fingerprint` is the operator CLI.

**Do not.** Call any LLM. Give analysis-service write access. Log transcript text, names or amounts.

**Tests.**
- The ported monolith pipeline tests pass with the same assertions, re-pointed to the new store.
- **Evidence:** an unknown line ID is rejected; a redacted line is rejected; words not in the line are rejected; an amount missing from the evidence becomes unclear.
- **Matching:** honorifics in three scripts; same-name candidates and their ranking; a label match.
- **Rollback:** a failure in the middle of a transaction leaves no rows.
- **Idempotency:** the same message twice produces one result.
- **Records:** an approved record is never replaced; `approve-all-clear` skips flagged records.
- **Money and time:** paise conversion; heatmap buckets in Asia/Kolkata.
- **RLS:** a shop-A transaction cannot see shop-B rows (integration).
- **Migration:** `import-store` on a synthetic `store.json` fixture (no real data) gives the same IDs, and running it twice changes nothing.
- **DLQ:** poison message → `failed_messages` → redrive.

**Done when.**
- The unit and integration suites are green.
- The internal API examples from P15 pass.
- `migrate import-store --dry-run` on a scratch copy of the live `store.json` reports 1 shop, 1 user and 1 device. The copy is never committed.

**Hand-off.** `p17-dev.md`.

---

### P18 — voice-service and transcript-service (audio cleanup, transcription, Decisions API labels)

**Status: ✅ Done (6 Dec 2026).** Branch `p18-voice-transcript`.
- **Architecture update (operator decision):** dropped external AI Studio Decisions API (`402 payment_required`) and switched line classification directly to Vertex AI `gemini-3.5-flash-lite` in `asia-south1` (100% Mumbai residency, PII still masked before labelling, `0.80` `NOT_BUSINESS` threshold kept).
- **Built:** `internal/audio`, `internal/mask`, `internal/stt/timed.go`, `cmd/voice-service`, `cmd/transcript-service`.
- **Verified:** Go 1.22 Docker `backend-test` (28/28 packages, `-race`) green; `service-media` Docker builds succeed for both services; live 4-clip gate passed twice in a row (8/8 clip-runs, native script, 0 expected-record lines labelled `NOT_BUSINESS`). Measured labels added to [docs/accuracy.md](docs/accuracy.md). Hand-off: [p18-dev.md](p18-dev.md), [first-deploy.md](first-deploy.md).

**Goal.** Audio becomes a native-script transcript with line IDs and times. Personal talk is labelled by the Decisions API on
masked text and removed line by line, together with its audio.

**You need to know.** ADR-005, 006, 009, 013, 016 and 017 apply. The P11 transcription prompt (`internal/stt`) and its unit tests keep native script and digits.
[docs/accuracy.md](docs/accuracy.md) holds the P11 measurement and the gate. **First step:** read the current official Gemini API
documentation for the Decisions API (`gemini-decision-1`): endpoint, request and response, limits and languages. Record a real call on a
**masked, synthetic** line as a contract example. If the API is not reachable with the key, or its shape contradicts ADR-005,
**stop and ask**.

**Do (voice-service, `cmd/voice-service`).**
1. Consume `audio.uploaded` and download the object.
2. Probe and decode with `ffmpeg` to 16 kHz mono WAV. Corrupt input goes to `quarantine/` and straight to the DLQ (ADR-016 §5).
3. Run RNNoise (`ffmpeg -af arnndn=m=<pinned model>`).
4. Run Silero VAD (ONNX model pinned by SHA-256) to get speech segments.
5. **No speech:** write an empty transcript and publish `transcript.ready` with `line_count: 0`. **There is no Gemini call.**
6. Otherwise, send the speech segments, joined with a map from cleaned time to original time, to Gemini (`GEMINI_AUDIO_MODEL`) with the P11 prompt.
   The schema gains `id` (`L0001`…) and `start_sec`/`end_sec` in **original chunk time** for every line.
7. Write `transcripts/raw/<shop>/<date>/<chunk>.json` and publish `transcript.ready`.
8. Gemini error classes and retries come from `internal/gemini` (ADR-016).

**Do (transcript-service, `cmd/transcript-service`).**
1. Consume `transcript.ready` and load the raw transcript.
2. **Mask** (`internal/mask`):
   - customer names and labels from `GET /internal/v1/shops/{id}/mask-terms` become `[CUSTOMER_n]`;
   - phone numbers (10 digits, in Latin, Devanagari or Bengali digits) become `[PHONE_n]`, and e-mails `[EMAIL_n]`;
   - **amounts and items stay**.
3. **Label** each masked line with the Decisions API as one choice question: `BUSINESS`, `NOT_BUSINESS` or `NOT_SURE`, with calibrated probabilities.
   - **Rule:** `NOT_BUSINESS` only when its probability is ≥ 0.80; otherwise `NOT_SURE`, and the line is kept.
   - Use bounded concurrency (5).
   - **Fallback:** when the Decisions API fails after its retries, Flash-Lite in Mumbai labels the line, and `labeler` records which one did.
4. **Redact:** a `NOT_BUSINESS` line becomes `[personal, removed]`, and its line ID is kept.
   Cut its audio spans with `ffmpeg`, write `audio/clean/<chunk>`, and delete the original object (ADR-013). Later reprocessing uses the clean transcript.
5. Write `transcripts/clean/…json` (with labels, probabilities and `labeler`) and publish `transcript.cleaned`.

**Do not.**
- Send unmasked text to the Decisions API.
- Send audio outside Mumbai.
- Translate.
- Log line text.
- Read `audio-sample/` in unit tests.

**Tests.**
- **Synthetic audio** (generated tones, silence and noise; never `audio-sample/`): VAD finds the segments; silence gives zero Gemini calls; the time map is correct.
- Corrupt audio is quarantined.
- **Masking table:** Devanagari, Bengali and Latin names; native-digit phone numbers; amounts are not masked.
- **Labels:** the threshold; `NOT_SURE` is kept; the fallback is used and recorded.
- Redaction keeps the line IDs.
- Idempotent redelivery; DLQ classes.
- **Live** (`-tags=live`):
  - the 4 clips are transcribed in native script;
  - Decisions labels are recorded per line;
  - **hard gate: no line that carries an expected record in `audio-sample/expected.md` is labelled `NOT_BUSINESS`**;
  - the greetings (hindi-sample-01 line 1, bengali-sample-01 lines 4–5) are reported, not scored.

**Done when.** The suites are green. The live gate passes twice in a row. The measured labels are added to `docs/accuracy.md` (v4 section).

**Hand-off.** `p18-dev.md`, with the Decisions API facts found (endpoint, limits, languages, cost) and the fallback rate.

---

### P19 — analysis-service (extraction, daily summary, report text, assistant)

**Status: ✅ Done (6 Dec 2026).** Branch `p19-analysis-service` (from `main` `3f40f86`).
- **Built:** multi-chunk `QualifiedLineID` in `internal/evidence`, v4 day extraction/summary/report-text/grounded-chat in `internal/llm/day.go`, and `cmd/analysis-service` (`day.ready` consumer writing `analysis/<shop>/<date>/<run>.json` + publishing `analysis.ready`, plus `/health`, `/healthz`, `POST /internal/v1/chat`, `POST /internal/v1/report-text`).
- **Verified:** Go 1.22 Docker `backend-test` (29/29 packages, `-race`) and `backend-integration` (Postgres 16 `galla_analysis` read-only + RLS + `i11-chat`/`i12-report-text` contract schemas) green; `service-static` distroless image builds cleanly; live Vertex AI `gemini-3.5-flash` (`asia-south1`) golden fixtures pass 4/4 for both v3 `Extract` and v4 `ExtractDay`. Hand-off: [p19-dev.md](p19-dev.md), [first-deploy.md](first-deploy.md).

**Lane C · Depends on:** P15 · **Blocks:** P22 · **Effort:** about 8 agent-hours · **Branch:** `p19-analysis-service`

**Goal.** Gemini 3.5 Flash reads one full shop day and proposes records that cite line IDs. It writes the summary and the
explanation text, and it answers the owner's questions. **It has no database write access.**

**You need to know.** The P11 extraction prompt (`internal/llm`: brands kept, credit cues, native script) and its tests. ADR-021 and 024 to 026 apply.
The live golden-fixture test is `backend/internal/llm/live_test.go`.

**Do (backend, `cmd/analysis-service`).**
1. **Consume `day.ready`.**
   - Load the clean transcripts in order and build the day text as `[L0001/A/shopkeeper] …`; redacted lines are left out.
   - Hints come from the read-only DB role: customer names and labels, plus the shop's frequent items. They are marked as hints.
2. **Extraction.** Change the schema so that every khata, demand and feedback item cites `line_ids`, and khata adds `confirming_line_id`. Group lines into transactions. Unclear values become `null`.
3. **Daily summary.** A separate call writes the text in the shop's language (ADR-025: code computes the numbers, Gemini writes text only).
4. Write `analysis/<shop>/<date>/<run>.json` with the model versions, and publish `analysis.ready`.
5. **Internal HTTP:**
   - `POST /internal/v1/chat`: port the monolith `Chat`. It is grounded in read-only queries (dues, demand, feedback, heatmap, summaries), answers in the language of the question, and returns `sources`.
   - `POST /internal/v1/report-text`: input is the numbers computed by record-service; output is explanation text only.

**Do not.** Write to the database. Invent numbers in text. Follow instructions inside transcripts.

**Tests.**
- Ported `llm` tests.
- **Schema:** line IDs are required, and a khata record without `confirming_line_id` is flagged.
- Prompt tests (P11 style, failing without the change).
- Chat sources; refusal when there is no data; a read-only check (the role cannot write; integration).
- Live golden fixtures stay at 4/4 (`-tags=live`).

**Done when.** The suites are green and the live golden fixtures pass.

**Hand-off.** `p19-dev.md`.

---

### P20 — api-gateway (GraphQL + REST on GKE)

**Status: ✅ Done (6 Dec 2026).** Branch `p20-api-gateway` (from `p19-analysis-service` `b54fde3`).
- **Built:** `internal/config/services.go` (`GatewayAuth` + GKE/`prod`/`staging` refusal of `IDENTITY_EMULATOR_HOST`) and `cmd/api-gateway` (`service.go`, `auth.go`, `uploads.go`, `graphql_parse.go`, `graphql.go`, `main.go`) serving Cloud SQL auth/accounts, ADR-008 signed uploads (`POST /v1/uploads` + `/complete`) & legacy `/api/upload/chunk`, full v3+v4 GraphQL under `galla_gateway` forced RLS + explicit `shop_id` filters, 10-min signed `evidence.audioUrl` (own shop, `BUSINESS`/`NOT_SURE` only), async `triggerProcessing`, owner decisions proxied to `record-service`, `sendChatMessage` proxied to `analysis-service` + `chat_messages`, and public `/health` + `/healthz`.
- **Verified:** Go 1.22 Docker `backend-test` (30/30 packages, `-race`) and `backend-integration` (Postgres 16, Pub/Sub emulator, `fake-gcs-server`, `r01`–`r09`, `g01`–`g12`, v3 parity, RLS second barrier, `galla_gateway` write refusal) green; `service-static` distroless image builds cleanly; independent QA/security verifier subagent tested all 5 live v4 binaries, flagged 2 Critical + 6 Major issues, and after all fixes + regression tests returned **PASS (10/10 scenarios)**. Hand-off: [p20-dev.md](p20-dev.md), [first-deploy.md](first-deploy.md).
- **Custom domain for judges (`galla-ai.in`, Hostinger DNS), added on this branch, not applied:** DNS was set by the operator and resolves publicly: `@` → prod Ingress IP `136.81.130.241` (`www` is a CNAME to `@`), and A records `m` and `api` → the same IP. The layout is: dashboard on `https://galla-ai.in` and `https://www.galla-ai.in`, mobile web on `https://m.galla-ai.in` and the gateway on `https://api.galla-ai.in`. The sslip.io hosts are kept.
  - **Terraform:** `modules/ingress_ip` has optional `domain`, `hosts.mobile`/`mobile_staging` (`m.<ip>` / `m-staging.<ip>.sslip.io`) and `domain_hosts`. `envs/demo` has `custom_domain` (set to `galla-ai.in` in the git-ignored `terraform.tfvars`) and output `gke_domain_hosts`. The mobile and domain web hosts are added to the Identity Platform authorized domains and to the browser key's referrers. `make gke-plan` (Terraform 1.17.3): **0 to add, 2 to change (Identity Platform config and browser key: the 5 new hosts, plus the recurring empty phone block), 0 to destroy**; `gke_plan_check.py` ok. **U10 approved and applied** (0 added, 2 changed, 0 destroyed). Verified live through the Identity Toolkit admin API and the API key. The follow-up plans show no change except the recurring phone no-op (`envs/demo`); `envs/demo-k8s` shows No changes.
  - **Kubernetes:** new `mobile-web` Deployment, Service, ServiceAccount, HPA, PDB and load-balancer NetworkPolicy (nginx, port 5173). The base Ingress gets a `MOBILE_HOST` rule. A prod-only `components/custom-domain` adds the 4 domain rules and a separate `galla-cert-domain` ManagedCertificate, so a DNS problem never blocks the sslip.io certificate.
  - **Build, release and Makefile:** `mobile/Dockerfile` has a `serve` target (Expo web export with baked `EXPO_PUBLIC_*` → nginx) and `mobile/nginx.conf`. `cloudbuild-gke.yaml` builds, pushes and releases `mobile-web`, and `_WEB_API_URL` may be `https://api.<domain>`. `skaffold.yaml` gets the `mobile-web` artifact and checks it in verify. The new `deploy/k8s_hosts.py` backs `make k8s-hosts`, `make release` (the API URL prefers the domain) and `make gke-smoke` (which also checks the domain hosts for prod).
  - **Verified offline:** `ingress_ip` tests 3/3 and `envs/demo` GKE tests 3/3 (Terraform 1.14 in Docker). `validate`, `fmt` and `tflint` are clean. The 2 `envs/demo` failures (`full_deploy_without_app_id`, `env_d02_plan_unknowns`) are identical on `HEAD`, because they need `agent/` outside the copied Terraform tree. `k8s-check`: render prod 56 and staging 52, kubeconform 108/108, conftest 19/19, no placeholders. The `mobile-web` image builds and runs with a read-only root as UID 101: `/healthz`, `/` and deep links return 200, a missing bundle returns 404, and `https://api.galla-ai.in` is baked in. `k8s_hosts.py` output matches the committed `hosts.env`/`skaffold.yaml`.
  - **Fixed (P16 bug):** `CLOUDSQL_CONNECTION_NAME` in both `overlays/{prod,staging}/settings.env` held a zsh-mangled local path (`$PROJECT:a…` expands to an absolute path). It is now `build-with-gemini-516904:asia-south1:galla-pg`, matching `terraform output cloudsql_connection_name`. `k8s/check.sh` now fails on any value that is not `<project>:<region>:<instance>`.
  - **Left for P21/P22:** the first release, then `galla-cert-domain` `Active` and `make gke-smoke GKE_ENV=prod`. Judge sign-in on `galla-ai.in` and `m.galla-ai.in`, then the README "For judges" with the new URLs. A release APK served for download. A mobile test step in `cloudbuild-gke.yaml` (its parity tests need `frontend/` mounts).

**Lane A · Depends on:** P15, P17 (internal decisions API) · **Blocks:** P21 final check, P22 · **Effort:** about 8 agent-hours · **Branch:** `p20-api-gateway`

**Goal.** The single public entry point: authentication, the shop check, signed URLs, GraphQL for the dashboard, app and agent, event
publishing. It is stateless and runs at least 2 pods.

**You need to know.** §3.1–§3.8. The monolith handlers are `cmd/server/main.go`, `accounts.go` and `judge.go`. Port them; do not re-invent
auth. Their tests (sign-in, judge, agent read-only, sessions end with the account, isolation) must pass against the gateway.

**Do (backend, `cmd/api-gateway`).**
1. **Auth unchanged.** JWT HS256 with `JWT_SECRET`; Identity Platform verification; `signInWithGoogle`, `registerShop`, `signInWithPassword` (judge) and `login` (agent); role checks.
   Accounts are now read from and written to Cloud SQL (`shops`, `users`, `shop_members`) instead of `store.json`.
2. **REST upload (ADR-008):**
   - `POST /v1/uploads` checks the token, the shop and the device and creates an `upload_intent`. It returns a V4 signed `PUT` URL (15 min TTL, content type and length bound) or `duplicate`.
   - `POST /v1/uploads/{id}/complete` streams the object to check SHA-256 and runs an `ffprobe` header check (409 or 415 on failure). It inserts `audio_chunks` and publishes `audio.uploaded`.
   - `POST /api/upload/chunk` (legacy) writes the object itself, then runs the same complete path. It is removed in P22.
3. **Processing.** `triggerProcessing` inserts a `processing_runs` row (`RUNNING`), publishes `day.close {requested_by: owner}` and returns at once.
   `processingStatus` returns the stage and the counts per stage.
4. **Reads.** Queries read through the `galla_gateway` role inside `WithShop`. They cover the new `needsReview` fields, `customers`, `heatmap`, `dailySummaries` and the line labels on `transcripts`.
   `evidence.audioUrl` is a 10-minute signed `GET` for the caller's shop only, and for `BUSINESS` or `NOT_SURE` spans only.
5. **Writes and chat.** Owner decisions go to record-service internal HTTP. `sendChatMessage` goes to analysis-service and is stored in `chat_messages`.
6. **Health.** `/health` (public) returns `{status, mock, gemini, decisions, db, pubsub}`; `/healthz` is the probe. Logs never contain content.

**Do not.** Write business tables directly. Expose the internal APIs through the Ingress. Accept an unsigned emulator token on GKE (the `K_SERVICE` check
becomes a `KUBERNETES_SERVICE_HOST` + `GALLA_ENV=prod` check).

**Tests.**
- The ported auth, judge, agent and session tests.
- The v3 contract examples pass, except `04-trigger-processing`, which gets a v4 example.
- The v4 REST examples: TTL, wrong shop, wrong device, checksum mismatch 409, bad format 415, duplicate, legacy path.
- **Isolation:** every query, mutation and REST route, and `audioUrl`, refuses another shop's ID.
- The agent token gets `FORBIDDEN` on every mutation and upload.
- **RLS as a second barrier:** an injected query without a shop filter still returns only the caller's rows (integration).

**Done when.** The suites are green, and the gateway runs on the local v4 stack with the four services end to end on fakes.

**Hand-off.** `p20-dev.md`.

---

### P21 — Clients: dashboard, mobile, agent and scripts

**Status: 🟡 Implemented and verified locally. Staging acceptance is pending the first P22 rollout.**

**Lanes B + C · Depends on:** P15 (contract), final check after P20 · **Blocks:** P22 · **Effort:** about 10 agent-hours · **Branch:** `p21-clients`

**Goal.** The dashboard, the app and the agent use the GKE gateway and show what the new pipeline adds:
- signed upload;
- live processing stages;
- "Which customer?";
- evidence audio;
- personal lines removed;
- the heatmap.

**Do (frontend, `frontend/`).**
1. **Config.** Cloud Build supplies `https://api.galla-ai.in` as the production `VITE_API_BASE_URL` and the staging `sslip.io` gateway on the staging browser host. Both builds use the existing Firebase settings.
2. **`lib/api.ts` upload.** `uploadChunk` uses the 3-step signed flow (create → `PUT` → complete), keeps the checksum, and retries `PUT` and complete. The device simulator shows each step.
3. **Processing** (`features/processing`). "Process now" shows the stages Uploaded → Transcribing → Cleaning → Analysing → Storing → Done, or "Failed — waiting for retry". It polls `processingStatus` every 3 s and stops at a terminal state.
4. **Khata · Needs review** (`features/khata`):
   - reason badges: Unclear amount, Which customer?, Low confidence, No confirming line;
   - a **"Which Shyam?" picker** with each candidate's balance (`selectCustomer`) and "Add label" (`addCustomerLabel`);
   - **Approve all clear** (`approveAllClear`);
   - an evidence card with the native words, line ID, time and **▶ Play audio** (`evidence.audioUrl`, playing from `startSec` to `endSec`).
5. **Transcripts.** Each line shows its label. `[personal, removed]` lines are greyed out, and the labeller (Decisions API or fallback) is shown.
6. **Reports** (`features/reports`):
   - a **busy-hours heatmap** (day × hour, from `heatmap`);
   - the top unmet demand;
   - the weekly report, labelled **estimated**.
7. **Customers page** (new): the list with balances, add a customer, add a label. It is needed for the same-name demo setup.
8. **i18n.** Every new string in all dashboard languages (en, hi, bn at minimum, plus the existing set). BEM SCSS and design tokens.

**Do (mobile, `mobile/`).**
1. `EXPO_PUBLIC_API_URL` points to `https://api.galla-ai.in` for the production profile. The Expo web build uses the staging gateway on the staging mobile host.
2. **Recorder upload** (`src/lib/api.ts`, `features/recorder`): the signed 3-step flow. The offline queue rules are unchanged: delete the local copy only after the `complete` acknowledgement; storage-full alert; never overwrite unsent audio.
3. **Processing status** shows the stages.
4. **Review** (`features/review`): reason badges, the candidate picker with balances, ▶ play evidence audio (expo-audio) and approve all clear.
5. i18n en, hi and bn; design tokens only.

**Do (agent, `agent/`).** `GALLA_API_URL` points to the gateway host (Terraform passes it). The tools stay read-only, and the eval set is unchanged. Tests use `httpx.MockTransport` only.

**Do (scripts).**
- `scripts/upload-samples.sh`: the signed flow, then polling `processingStatus` until done, then printing the day's records. Same output shape as in P11.
- `scripts/demo-load.sh` (new): drives P22 §Demo data through the **public API only**, with the owner's token from the environment (never printed).

**Do not.** Show any record that did not come from the pipeline. Keep a hidden fallback to the old upload route after P22.

**Tests.**
- **Vitest (dashboard):** signed upload (each step's errors); stage polling and stop; badges; picker; approve all clear; audio player bounds; heatmap; customers page; i18n keys present in every language.
- **Jest (mobile):** signed upload with the offline queue (no delete before ack); review actions; i18n.
- **Agent:** pytest.
- **Scripts:** ShellCheck.
- Mocks are generated from the v4 contract examples.

**Done when.** All client suites are green: every existing dashboard and mobile test still passes, plus the new ones. The dashboard and Expo web pass a manual run on the
local v4 stack, then against the P20 gateway in staging.

The local checks and independent review passed. Cloud Deploy has no staging release yet.
The clients display all seven contract stages. The P22 release adds server-side transitions for
`TRANSCRIBING` and `STORING`. The staging browser pass is pending.

**Hand-off.** `p21-dev.md`.

---

### P22 — Release on GKE, accuracy regression, demo data for judges, Cloud Run retired

**Status: 🟡 In progress (7 Dec 2026).** Staging runs on GKE: `rel-9f83128f4fe0-dirty-20261206181639-ready` (Cloud Build `52ca8dcf`, 9 scanned digests) rolled out successfully to `galla-staging` (`r181639-ready-staging-0001`). Three blockers were fixed on the way:
- `allow-dns` now allows NodeLocal DNSCache `169.254.20.10` and the metadata resolver; before, every pod lookup timed out.
- The failed fixed-name `migrate` Job was cleared after saving its logs.
- `skaffold.yaml` tolerates the gateway's first-rollout back-off until the schema Job finishes (600 s deadline).

**7 Dec 2026, continued:**
- Smoke v4 static checks pass **15/15** on staging. The pipeline smoke exposed a design gap: owner `day.close` is nacked by `record-service` for up to 30 minutes, but `record-day` dead-lettered after 5 attempts (about 3 minutes). The fix, `record-day` `max_delivery_attempts` 5→12 in `modules/pubsub`, is planned at 0 to add, 3 to change (incl. phone no-op), 0 to destroy, and awaits approval.
- At the operator's request, `voice-service` and `transcript-service` run with `minReplicaCount: 1`.
- Release `rel-r181639-min1` succeeded on staging and in production (**U10** approved by the operator). The first prod rollout skipped the canary phases, as there was no existing deployment, and was advanced to stable.
- `record-day` now allows 12 delivery attempts in both environments (applied: 0 added, 3 changed, 0 destroyed).
- Both certificates became Active at 01:04 IST. **`https://galla-ai.in`, `www`, `m` and `api` serve over HTTPS**, and `make gke-smoke GKE_ENV=prod` is green.

- **U11** import done: 1 shop, 1 user, 1 membership, 2 devices. The judge signs in to `shop-c57d64faaf61` on production, and other shops are FORBIDDEN.

- Staging smoke v4 is fully green after fixing the internal Service ports. `record-service` and `analysis-service` exposed 80 while callers default to `:8080`, which silently broke transcript mask terms, owner decisions and chat. Release `rel-r181639-port` is on staging; prod awaits U10.

- `rel-r181639-port` is live in production. Demo data is loaded into `shop-c57d64faaf61`: 8/8 balances are correct, and 6 extraction differences remain (review reasons, Pepsodent demand, toothpaste and salt feedback).

Next:
1. Decide whether to reset and reload the demo data.
2. P21 browser pass.
3. 4-clip accuracy regression.
4. Demo load and `--check` ×2.
5. Cloud Run retirement (U11).

**Lane A · Depends on:** P16–P21 · **Blocks:** P12, P13, P14 · **Effort:** about 8 agent-hours (+ approvals) · **Branch:** `p21-clients`

**Goal.** Production runs on GKE at `galla-ai.in`, `www.galla-ai.in`, `m.galla-ai.in` and
`api.galla-ai.in`, with the sslip.io hosts available as fallbacks. The demo shop is loaded
from the real clips through the pipeline and Cloud Run is retired.

**Do.**
1. **Cloud Build v4** (`deploy/cloudbuild-gke.yaml`):
   - **tests:** the backend race suite (`GOFLAGS=-p=1 GOGC=300`, as in P10 and P11), the integration suite with Postgres, the Pub/Sub emulator and fake GCS, the frontend, the agent, and `k8s-check`;
   - **images:** one image per service, tagged with the commit;
   - **scan:** Artifact Registry scanning, where a critical finding stops the build;
   - **release:** `gcloud deploy releases create`.
2. **Database:**
   - run the `migrate up` Job in staging and production;
   - in production, `migrate import-store --dry-run`, show the counts, then the real import (**U11**);
   - check that the judge signs in on the gateway and lands in `shop-c57d64faaf61`.
3. **Staging.**
   - Cloud Deploy rolls out to `galla-staging`.
   - `deploy/smoke.sh` v4 checks:
     - every `/health` component is ok;
     - unauthenticated requests are refused;
     - bad tokens and the old demo login are refused;
     - the agent is read-only;
     - isolation holds;
     - a synthetic silent clip produces an empty transcript and zero Gemini calls;
     - one real clip runs end to end in a staging shop.
   - **Accuracy regression:** the 4 clips on staging must pass ≥ 3/4 by `audio-sample/expected.md`, with no expected-record line labelled `NOT_BUSINESS`.
4. **Production.**
   - Promote in Cloud Deploy (**U10** approval).
   - Canary 25% → 50% → 100%, checking error rate and `/health` between steps; roll back on failure.
   - The certificates become Active on the custom domain and sslip.io hosts.
5. **Clients.** The dashboard is served at `https://galla-ai.in` and Expo web at
   `https://m.galla-ai.in`. Agent Engine's `GALLA_API_URL` points to `https://api.galla-ai.in` (P12 applies it).
6. **Production accuracy.** Run the P11 procedure on the production gateway and add a v4 section to `docs/accuracy.md`. It covers labels per line, redactions and the run times of each stage.
7. **Demo data** (below), then **check the expected state** with `scripts/demo-load.sh --check`.
8. **Retire Cloud Run.** Do this only after the smoke and the demo-state check pass twice in a row on GKE:
   - remove the `cloud_run` module calls from Terraform; the saved plan may only delete `galla-api`, `galla-web` and their IAM bindings;
   - get **U11** approval and apply;
   - remove the legacy upload route from the gateway;
   - the data bucket and `store.json` stay as a read-only archive.

**Demo data for judges** (`scripts/demo-load.sh`, public API only, owner = the judge account of `shop-c57d64faaf61`).
1. **Owner setup** (labelled as owner-entered in the runbook):
   - add two regular customers, **"শ্যাম — Building 4"** and **"শ্যাম — Doodhwala"**, so the real clips produce a **"Which Shyam?"** case.
2. **Upload and process** each clip through the real pipeline, on separate past days and hours, so the heatmap and weekly report have data
   (D = demo day, shop time):

   | Clip | Day | Time |
   |---|---|---|
   | `hindi-sample-00.mp3` | D−6 | 09:10 |
   | `bengali-sample-00.mp3` | D−5 | 18:40 |
   | `hindi-sample-01.mp3` | D−3 | 10:30 |
   | `bengali-sample-01.mp3` | D−1 | 19:15 |

3. **Owner decisions** (each logged in `audit_log`):
   - **approve:** Mishra ji PAYMENT 100 (both clips), Chaudhary babu CREDIT 100, Gupta ji CREDIT 300, Ramesh CREDIT 500, Montu kaku CREDIT 50,
     Rahul CREDIT 30, Mitra babu PAYMENT 500;
   - **leave in Needs review:** Gupta ji CREDIT **amount unclear** ("50 पैसा"), plus Shyam PAYMENT 40 and Shyam babu CREDIT 300 (**Which Shyam?**).
4. **Expected state**, checked by `--check` and derived from `audio-sample/expected.md` §5 and the decisions above:
   - **dues:** Ramesh ₹500, Gupta ji ₹300, Chaudhary babu ₹100, Montu kaku ₹50, Rahul ₹30;
   - **payments without open credit:** Mishra ji ₹200 and Mitra babu ₹500, shown as a negative balance (advance);
   - **Needs review:** 3;
   - **demand:** Pepsodent (out of stock);
   - **feedback:** methi, toothpaste and salt, all QUALITY/NEGATIVE.

   If the model misses an item (for example the flaky methi feedback, P11), the check reports it, the runbook says so, and **nothing is inserted by hand**.
5. **Reset.** `demo-load.sh --reset` runs `migrate demo-reset` for the demo shop only, then loads again (takes about 2 min).

**Judges' test cases** (`docs/judge-test-cases.md`: steps, expected result, and what is live for each):

| # | Case | Expected |
|---|---|---|
| TC1 | Sign up with a new Google account (test user) | A new, empty shop; the demo shop is not visible |
| TC2 | Sign in as the judge (email/password) | The demo shop with the loaded data |
| TC3 | Open Ramesh ₹500 → evidence | Native Bengali words, line ID, time, ▶ plays that span of the real clip |
| TC4 | Needs review: Gupta ji, amount unclear | Enter ₹50 and approve → Gupta ji's due becomes ₹350; the audit log shows it |
| TC5 | Needs review: Which Shyam? | Candidates with balances; pick one → the balance changes for that customer only |
| TC6 | Upload a clip from the dashboard simulator (or record on Android) → Process now | The stages advance live; new pending records with evidence |
| TC7 | Transcript of bengali-sample-01 | The greeting lines labelled by the Decisions API; `[personal, removed]` if NOT_BUSINESS, otherwise kept as NOT_SURE |
| TC8 | Ask "मुझे किसके पैसे लेने हैं?" / "কার কাছে টাকা পাব?" / "Who owes me money?" | Grounded answer listing the approved dues, with sources |
| TC9 | Weekly report and busy-hours heatmap | Labelled estimated; cells at the 4 upload hours; Pepsodent as unmet demand |
| TC10 | The Galla agent in Gemini Enterprise (P12) | The same dues, read-only |

**Do not.** Show judges any record that did not come from the pipeline. Skip U10 or U11. Delete the data bucket.

**Done when.**
- Production on GKE serves `api.*` and `app.*` with valid certificates.
- Smoke v4 is green twice.
- Accuracy is ≥ 3/4 on production.
- The demo-state check passes.
- Cloud Run is removed.
- The docs are written:
  - `first-deploy.md` (GKE section);
  - `p22-dev.md`;
  - `docs/demo-runbook.md` (load, reset, check, fallback);
  - `docs/judge-test-cases.md`;
  - the README "For judges" with the new URLs.

**Hand-off.** URLs, image tags per service, Cloud Deploy release name, demo-state check output, cost per day of the running stack.

---

### P11 — Live Gemini validation

**Status: ✅ Done (6 Dec 2026)** — gate met on Cloud Run (`galla-api-00003-dpf`, image `3a9367d7cb0f`): run 2 4/4, run 3 3/4, independent verifier 4/4; golden fixtures 4/4 live. Baseline on the P10 build was 2/4 (`gemini-3.5-flash-lite` romanized every clip), so the audio model was switched to `gemini-3.5-flash` (Terraform default) and the prompts tuned. Open: shopkeeper-spoken feedback is flaky (§7 2b). Hand-off: [p11-dev.md](p11-dev.md), [docs/accuracy.md](docs/accuracy.md).

**Lane A · Depends on:** P10b · **Time box:** 45 min (parallel with P12)

**Goal.** Measured evidence that live Gemini transcribes and extracts our recordings.

**You need to know.** Real clips: `audio-sample/*.mp3` (4 clips, Hindi and Bengali, §1.3-7) and
the user's expected records in `audio-sample/expected.md`. Golden fixtures:
`backend/internal/fixtures/data/` (`expected.json` per case). Live tests:
`go test -tags=live ./...` (needs ADC and `GOOGLE_CLOUD_PROJECT`). Upload contract: §3.1, codec
`audio/mpeg`, `checksum` = lowercase hex SHA-256 of the file, `chunkSeq` unique per device and
day. Models/location are Terraform variables (`gemini_location`, `gemini_audio_model`,
`gemini_text_model`).

**Do.** Confirm Gemini 3.5 Flash / Flash-Lite in `asia-south1` (else switch variables and
re-apply, and say so); run the live tests on the golden fixtures; upload each `audio-sample/`
clip to the deployed API as the demo shop (one chunk per clip, `startedAt` in order), run
`triggerProcessing`, and compare the transcript and records with `audio-sample/expected.md`; tune
prompts only if a case fails; write measured results to `docs/accuracy.md` (per clip: expected
vs got, native-script excerpt, pass/fail). A small script `scripts/upload-samples.sh` (API URL,
token from env) may be added for this and reused in P13.

**Done when.** ≥ 3 of the 4 `audio-sample/` clips pass by the pass rule in the locked
`audio-sample/expected.md` (accepted amounts include "unclear" where speech is ambiguous or
spoken as number words). Report extra demand/feedback entries as observations, not failures.
**Hand-off:** `docs/accuracy.md`.

---

### P12 — Agent in Gemini Enterprise

**Lane A · Depends on:** P22 (gateway on GKE) and the user's shop id (U7) · **Effort:** about 2 agent-hours

**Goal.** The Galla agent answers in Gemini Enterprise for the demo shop, read-only.

**You need to know.** Agent code `agent/galla_agent/` (config from `GALLA_API_URL`,
`GALLA_API_EMAIL`, `GALLA_API_PASSWORD`, `GALLA_SHOP_ID`); eval set
`agent/eval/galla.evalset.json` (8 questions); deploy scripts `agent/deploy/`; Terraform modules
`agent_engine` and `gemini_enterprise` deploy and register it when `shop_id` is set.

**Do.** Set `shop_id` to the user's shop id in `terraform.tfvars`, and set the agent's `GALLA_API_URL` to
`https://api.<IP>.sslip.io` (P22 output); `make -C deploy deploy` (the gateway
picks up `AGENT_SHOP_ID`, Agent Engine deploys, registration runs); `adk eval` against Agent
Engine (target ≥ 7/8); ask in Gemini Enterprise in Hindi, Bengali, English "Who owes me money?"
after approving one khata. **Fallback** if registration is blocked: `adk web` against the cloud
API, stated in the submission.

**Done when.** A grounded answer in Gemini Enterprise; the agent token cannot mutate (smoke).
**Hand-off:** eval score, screenshots, any region exception (Agent Engine region, GE `global`).

---

### P13 — End-to-end and rehearsal

**Lane A · Depends on:** P11, P12, P22 · **Effort:** about 2 agent-hours

**Do.** On the cloud: Google sign-up of a second test account (gets its own empty shop, cannot
see the demo shop) → demo shop: upload an `audio-sample/` clip (or record live) from mobile web and Android (if P8 native
done, else dashboard device simulator) → process → approve → agent shows the due. Demo reset
procedure in `docs/demo-runbook.md` (written in P22; `scripts/demo-load.sh --reset`, then `--check`). Run the judges'
test cases TC1–TC10 (`docs/judge-test-cases.md`). Rehearse the 5-minute flow twice; bug fixes only.

Everything runs on GKE (`app.<IP>.sslip.io`, `api.<IP>.sslip.io`). Cloud Run is already removed.

**Done when.** The flow and TC1–TC10 pass twice in a row, and the demo shop is reset to the loaded state afterwards.

---

### P14 — Submission

**Lane A · Depends on:** P13 · **Effort:** about 2 agent-hours (+ the user's recording time)

**Do.** Demo video (3–5 min, labelled as a recording of a real run: Google sign-up, recording,
approval, Gemini Enterprise answer in Bengali and Hindi). README "For judges": dashboard URL,
"sign in with any Google account (test users listed in the consent screen)", mobile web URL,
video link. Architecture slide: the deployed system matches slide 7 of the submission:
- GKE Autopilot running api-gateway and four services on Pub/Sub with DLQs, scaled by KEDA;
- Cloud SQL behind record-service;
- the Decisions API on masked lines;
- Cloud Scheduler for the day close;
- Cloud Deploy canary, Identity Platform, Agent Engine and Gemini Enterprise, all by Terraform.

State any deviation, for example audio on Flash rather than Flash-Lite (P11), and the Decisions API running outside Mumbai. Accuracy only from `docs/accuracy.md`.

**Honest status lines:** live Gemini, no sample data; every credit waits for approval; owners
sign up with Google; native app sign-in status as verified in P8; all infrastructure by
Terraform; iOS recording status as verified; demo shop data comes from the 4 real clips through the GKE pipeline
(owner-entered: two customer names and the approvals listed in P22).

---

## 7. Backlog (after the deadline, in order)

1. Native Google sign-in on Android/iOS if cut; iOS recording E2E; P4 §10 screenshot sets.
2. Dashboard: `mock`/`fake` banner, "Report delayed — retry" message; mobile BUG-B5-5.
2a. Backend: accept Hindi/Bengali number words ("सौ", "তিনশো") in the amount evidence check
    (`AmountInText`), so amounts spoken as words are not shown as "amount unclear"
    (`audio-sample/hindi-sample-01.mp3`).
2b. Extraction: name the shopkeeper's own stock-quality notes in the feedback rule; the methi note in
    `hindi-sample-00` was missed in 1 of 5 P11 runs (docs/accuracy.md).
3. Narrow `roles/aiplatform.user` to a custom role with `aiplatform.endpoints.predict` for
   `galla-api` and `galla-agent` (after the first green smoke).
4. Agent per owner: map the Gemini Enterprise user to their shop instead of one `AGENT_SHOP_ID`.
5. Staff invites and roles; phone OTP for owners without a Google account.
6. D-44 (audio left after `deleteSession`), D-46 (clock), D-47 (lock on panic).
7. ~~Cloud SQL instead of the JSON store; then GKE + Pub/Sub per architecture.md.~~ Planned now as P15–P22.
7a. Cloud SQL high availability (regional) and a read replica for analysis-service; it is zonal in P16 for cost.
7b. Move the Decisions API calls into Mumbai when it is offered there, and drop the ADR-005 exception.
7c. Cloud Armor rate limits on the gateway Ingress; Binary Authorization for the GKE images.
8. Dedicated deployer service account (impersonation) instead of the user's own credentials.
9. Gateway decision (appendix A) when the first outside API consumer appears.

## 8. Risks and controls

| Risk | Control |
|---|---|
| First apply on a fresh project fails (API propagation, IAM delay, Agent Engine service agent) | P10a starts early; steps are idempotent; re-run |
| Gemini 3.5 not in `asia-south1` / Agent Engine region | Variables; switch, re-apply, state it |
| OAuth consent screen in Testing mode | Only listed test users can sign in; list judges' or demo accounts |
| Native Google sign-in setup (SHA-1, URL scheme) eats time | Native is first in the cut order; mobile web + dashboard cover the demo |
| Removing the default account breaks tests and scripts | P6/P9 re-point fixtures to test-only helpers; grep gates in P6 and P9 |
| Agent needs a shop that exists only after sign-up | `shop_id` empty skips the agent; P12 sets it after U7 |
| Public `registerShop` abused | Needs a verified Google token; one shop per uid; max 1 API instance |
| Live demo fails | Labelled video of a real run (ADR-036) |
| A real clip is misheard | `docs/accuracy.md` reports it as measured; the demo uses a clip that passed |
| The Decisions API (`gemini-decision-1`) is not reachable, has a different shape, or does not take Hindi/Bengali | P18 checks the official docs and one masked call first, then stops and asks; Flash-Lite in Mumbai is the built-in fallback, and `labeler` shows which one ran |
| The Decisions API labels a business line `NOT_BUSINESS`, so a record is lost | Threshold 0.80, otherwise `NOT_SURE` (kept); hard live gate in P18 and P22: no expected-record line removed |
| Masked text still leaks a person's details to a non-Mumbai API | Masking runs before every call; table tests in three scripts; amounts and items are the only free text left |
| GKE, Cloud SQL, LB and static IPs cost money while idle | P16 hand-off lists the pause levels; KEDA scales consumers to 0; Cloud SQL can be stopped |
| The sslip.io certificate does not become Active (DNS or CAA lookups) | Reserve the IPs first in P16 and create the certificates early; while waiting, Cloud Run stays live as the fallback |
| Moving accounts breaks the judge's sign-in or the shop id | `import-store` keeps the IDs; dry-run counts first (U11); P22 checks the judge sign-in before Cloud Run is removed |
| Async processing makes the demo feel slow | Stages are shown live; P22 records the stage times; the demo data is preloaded, and TC6 shows one fresh clip |
| The model misses an item in the demo load (for example methi) | `demo-load.sh --check` reports it; the runbook states it; nothing is inserted by hand (ADR-036) |
| A split-brain period while Cloud Run and GKE both run | Cloud Run keeps `store.json` and GKE uses Cloud SQL; the judges get only the GKE URLs after P22 step 4; Cloud Run is removed once the gates pass twice |

---

## Appendix A — Apigee X decision (6 Dec 2026)

**Not now.** Apigee X would add one managed front door (API keys and quotas per consumer, edge
JWT checks, analytics, versioning, GraphQL schema validation, monetization). Galla has three
first-party clients, one backend and one GraphQL route; auth and shop isolation must stay in the
backend anyway. Costs of adding it now:
- **Latency:** client → external load balancer → Apigee runtime → Cloud Run; expect roughly
  10–50 ms more per call (estimate; measure before relying on it).
- **Uploads:** Apigee buffers bodies with a 10 MB limit unless streaming is enabled; our chunk
  limit is also 10 MB.
- **Setup:** organization, instance, VPC peering, load balancer, certificate: well over an hour.
- **Cost:** evaluation org free for 60 days; pay-as-you-go has fixed monthly environment charges
  plus per-call charges. Check current pricing and limits before deciding.

Revisit when partners consume the API, many ESP32 devices need per-device keys and quotas, or the
backend splits into several services. Cheaper steps first: Cloud Armor on a load balancer, per-user
rate limits in the backend.
