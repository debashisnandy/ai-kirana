# Galla AI — Execution Plan v3 (Google sign-up, no default accounts, cloud deploy)

> **How to use this file.** Each phase in §6 is a self-contained work order for one agent that has
> no other context. An agent reads **§1–§5 (shared context, about 5 minutes)** and then **only its
> own phase**. A phase lists what it may change, what it must not touch, its tests, its exit gate
> and what to report. If a phase needs something that is not written here, the agent stops and
> asks; it does not guess.

| Item | Value |
|---|---|
| Version | v3, 6 Dec 2026. Replaces v2 (same day) and v1 (4 Dec); both are in git history |
| Deadline | Submission at the end of the 4-hour window that started with plan v2. Clock below: **T = approval of v3**, about 3 h 30 min left |
| Team | 1 person (the owner of this repo, "the user") + Claude Code agents |
| Must use | **Gemini Enterprise** (agent). Google Cloud: Cloud Run, Vertex AI (Gemini, Agent Engine), Identity Platform |
| GCP project | `build-with-gemini-516904` (number `745541647796`), billing on, region `asia-south1` |
| Gemini Enterprise app | `build-with-gemini_1796533046641`, location `global` |
| Base branch | `main`. Each phase works on its own branch `p<N>-<slug>` in its own git worktree |
| Design source | [architecture.md](architecture.md) (target design). This plan is the cut-down build |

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
| P12–P14 | ⏳ This plan (§6) | P12 waits for U7 |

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

---

## 4. Phases and lanes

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

---

## 5. What the user does (not an agent)

| # | Action | Needed by |
|---|---|---|
| U1 | ✅ `gcloud auth application-default login`; Terraform and TFLint installed | done |
| U2 | Agent password in the macOS Keychain (never in a file): `security add-generic-password -a "$USER" -s galla-agent-password -w "$(openssl rand -base64 24 \| tr -d '/+=')"` | P10a |
| U3 | Console → Google Auth Platform: OAuth consent screen (External, app "Galla", your test Google accounts added as test users) | P10b |
| U4 | OAuth client **Web** (for Identity Platform's Google provider); give the client id; enter the secret yourself when Terraform asks (`TF_VAR_google_oauth_client_secret` from Keychain like U2) | P10b |
| U5 | OAuth clients **Android** (package `store.galla.voicebookkeeper`, debug SHA-1 from `keytool -list -v -keystore ~/.android/debug.keystore`) and **iOS** (bundle id from `mobile/app.config.ts`) | P8 native |
| U6 | Approve each `terraform apply` | P10, P12 |
| U7 | Sign up the demo owner with Google on the cloud dashboard; give the shop id shown in Settings | P12 |
| U8 | ✅ 4 real recordings in `audio-sample/`; ✅ `audio-sample/expected.md` locked (6 Dec) | done |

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

**Lane B · Depends on:** P10b and the user's shop id (U7) · **Time box:** 45 min

**Goal.** The Galla agent answers in Gemini Enterprise for the demo shop, read-only.

**You need to know.** Agent code `agent/galla_agent/` (config from `GALLA_API_URL`,
`GALLA_API_EMAIL`, `GALLA_API_PASSWORD`, `GALLA_SHOP_ID`); eval set
`agent/eval/galla.evalset.json` (8 questions); deploy scripts `agent/deploy/`; Terraform modules
`agent_engine` and `gemini_enterprise` deploy and register it when `shop_id` is set.

**Do.** Set `shop_id` to the user's shop id in `terraform.tfvars`; `make -C deploy deploy` (API
picks up `AGENT_SHOP_ID`, Agent Engine deploys, registration runs); `adk eval` against Agent
Engine (target ≥ 7/8); ask in Gemini Enterprise in Hindi, Bengali, English "Who owes me money?"
after approving one khata. **Fallback** if registration is blocked: `adk web` against the cloud
API, stated in the submission.

**Done when.** A grounded answer in Gemini Enterprise; the agent token cannot mutate (smoke).
**Hand-off:** eval score, screenshots, any region exception (Agent Engine region, GE `global`).

---

### P13 — End-to-end and rehearsal

**Lane A · Depends on:** P11, P12 · **Time box:** 30 min

**Do.** On the cloud: Google sign-up of a second test account (gets its own empty shop, cannot
see the demo shop) → demo shop: upload an `audio-sample/` clip (or record live) from mobile web and Android (if P8 native
done, else dashboard device simulator) → process → approve → agent shows the due. Demo reset
procedure written in `docs/demo-runbook.md`. Rehearse the 5-minute flow twice; bug fixes only.

**Done when.** The flow passes twice in a row.

---

### P14 — Submission

**Lane A · Depends on:** P13 · **Time box:** 30 min

**Do.** Demo video (3–5 min, labelled as a recording of a real run: Google sign-up, recording,
approval, Gemini Enterprise answer in Bengali and Hindi). README "For judges": dashboard URL,
"sign in with any Google account (test users listed in the consent screen)", mobile web URL,
video link. Architecture slide: prototype (Cloud Run + Identity Platform + Agent Engine +
Terraform) vs production design (architecture.md). Accuracy only from `docs/accuracy.md`.

**Honest status lines:** live Gemini, no sample data; every credit waits for approval; owners
sign up with Google; native app sign-in status as verified in P8; all infrastructure by
Terraform; iOS recording status as verified.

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
7. Cloud SQL instead of the JSON store; then GKE + Pub/Sub per architecture.md.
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
