# Galla AI — Hackathon Execution Plan (local-first, Terraform at the end)

| Item | Value |
|---|---|
| Deadline | Submission ~24 hours from 4 Dec 2026, 21:30 IST |
| Cloud access | **Not available for the next 8–10 hours** (GCP credits + `gcloud` arrive ~06:00–08:00 IST, 5 Dec) |
| Team | 1 person + Claude Code (parallel agents in separate git worktrees) |
| Must use | **Gemini Enterprise** (primary). Google Cloud (secondary: hosting) |
| Demo languages | Hindi, Bengali |
| Base branch | `galla-gemini-prototype` |
| Design source | [architecture.md](architecture.md). This plan is the cut-down build for the deadline. |

---

## 1. Strategy

1. **Stage 1, offline (now → cloud ready):** build every service so that it runs and is fully tested **without Google Cloud**. Cloud dependencies sit behind interfaces, and a local **fake Gemini server** stands in for the model in tests and in the local stack.
2. **Stage 2, cloud (cloud ready → submission):** one Terraform-driven command creates the infrastructure, deploys the services and the agent, and then we run the live Gemini tests and the demo.

All Terraform code is written and validated in Stage 1 (`fmt`, `validate`, `tflint`), so Stage 2 is apply-and-verify, not write-and-debug.

### Demo goal (unchanged)

> Owner records a Hindi or Bengali conversation → **Gemini** transcribes it in native script → **Gemini** extracts khata, demand and feedback with evidence → owner **approves** the khata record → owner asks the **Galla agent in Gemini Enterprise** "Who owes me money?" and gets a grounded answer.

**Shown as target design only:** GKE + 4 services on Pub/Sub, Cloud SQL, Identity Platform, DLQ/redrive, Decisions API, ESP32 device, heatmap.

---

## 2. Engineering rules (apply to every phase)

### 2.1 Unit testability

| Rule | How |
|---|---|
| **No hidden I/O in logic** | Business logic is pure functions or methods on structs that receive their dependencies. |
| **Dependencies are interfaces** | Go: `stt.Provider`, `llm.Provider`, `gemini.Doer` (HTTP), `gemini.TokenSource`, `Clock`. Python: tool functions take a `GraphQLClient`. TypeScript: `ApiClient`, `AudioRecorder`, `Storage` passed via context/props. |
| **Config is read once** | Environment variables are read only in `main` / `config` packages and passed down as structs. No `os.Getenv` inside logic. |
| **Endpoints are configurable** | `GEMINI_ENDPOINT` override points the backend at the fake Gemini server; `GALLA_API_URL` points the agent and the mobile app at any backend. |
| **Tests do not use the network** | Go `httptest.Server`, Python `httpx.MockTransport`, Jest mocks. Live tests are behind a build tag / marker (`-tags=live`, `pytest -m live`) and run only in Stage 2. |
| **Table-driven tests, named by behaviour** | e.g. `TestGenerate_RetriesOnlyOn429And503`, `test_tools_never_send_mutation`. |
| **Coverage target** | ≥ 80% lines on `internal/gemini`, `internal/stt`, `internal/llm`, `agent/galla_agent/tools.py`, `mobile/src/lib`. |

### 2.2 Code comments

| Where | What the comment must say |
|---|---|
| Package / module header | Responsibility of the package, what it must never do, and the ADR it implements (e.g. "ADR-021: no database writes"). |
| Every exported function / class | Contract: inputs, outputs, errors and their class (temporary / permanent), side effects. |
| Non-obvious logic | **Why**, not what (e.g. "retry only 429/503: other errors repeat for the same input"). |
| Tests | One line per test case stating the rule it protects. |
| Terraform | Each resource block: purpose and which service uses it; each variable: meaning and example. |

### 2.3 Definition of done (per phase)

Unit tests green in Docker (repo rule: all runs via Docker) · lint clean (`go vet`, `ruff`, `eslint`, `tflint`) · comments per 2.2 · **QA gate (2.4) passed** · phase branch merged into `galla-gemini-prototype` by you.

A phase is marked **✅ Done (QA pending)** when implementation is finished, and **✅ Done — QA passed** after the QA gate.

### 2.4 QA gate (after every implementation)

```mermaid
flowchart LR
    I["Main agent<br/>implements phase"] --> Q1["QA agent<br/>writes test cases:<br/>default behaviour + negative cases"]
    Q1 --> R["Review agent<br/>reviews the QA test cases"]
    R -- "changes needed" --> Q1
    R -- "approved" --> Q2["QA agent<br/>implements + runs the tests (Docker)"]
    Q2 --> REP["QA report to main agent"]
    REP -- "defects" --> F["Main agent fixes"] --> Q2
    REP -- "all pass" --> D["✅ Done — QA passed"]
```

| Step | Agent | Output |
|---|---|---|
| 1 | QA | `qa/<phase>/test-plan.md`: expected **default behaviour** of each feature, and **negative cases** (invalid input, failures, limits, security), each with the expected result |
| 2 | Review | Review verdict on the test plan: coverage gaps, wrong expectations, cases that do not test the contract. Loop until approved |
| 3 | QA | Tests as code (Go/pytest/Jest) under the phase package or `qa/<phase>/`, run in Docker; `qa/<phase>/report.md` with pass/fail and defects |
| 4 | Main | Fixes defects; QA re-runs failing cases until all pass |

---

## 3. Priority order and parallel lanes

```mermaid
flowchart TB
    subgraph S1["Stage 1 — offline (now → ~07:00)"]
        P1["P1 Foundations<br/>contract · config · fake Gemini · test harness"]
        P2["P2 Backend pipeline<br/>Gemini providers · process · tests"]
        P3["P3 Gemini Enterprise agent<br/>ADK tools · agent · tests"]
        P4["P4 Mobile app<br/>Expo · tests"]
        P5["P5 Infrastructure as code<br/>Terraform · Cloud Build · Dockerfiles"]
        P6["P6 Dashboard updates"]
        P1 --> P2 & P3 & P4 & P5
        P2 --> P6
    end
    subgraph S2["Stage 2 — cloud (~07:00 → submission)"]
        P7["P7 Provision & deploy<br/>terraform apply · smoke"]
        P8["P8 Live Gemini validation<br/>fixtures · accuracy"]
        P9["P9 Agent Engine + Gemini Enterprise registration"]
        P10["P10 Integration & rehearsal"]
        P11["P11 Submission"]
        P7 --> P8 & P9
        P8 & P9 --> P10 --> P11
    end
    S1 --> P7
```

| Priority | Phase | Lane | Needs cloud? | Why this priority |
|---|---|---|---|---|
| 1 | P1 Foundations | all | No | Unblocks every lane; freezes the contract. |
| 2 | P2 Backend pipeline | A | No | Core of the demo; everything reads its data. |
| 2 | P3 Gemini Enterprise agent | C | No (build/test) | **Mandatory** product; longest cloud step later, so code must be ready. |
| 3 | P5 Infrastructure as code | B | No (validate only) | Makes Stage 2 one command. |
| 4 | P4 Mobile app | D | No | Demo channel; can be cut to web build if late. |
| 5 | P6 Dashboard updates | A | No | Polish of an app that already works. |
| 6 | P7 → P11 | all | **Yes** | Start the moment credentials arrive. |

Lanes **A, B, C, D run in parallel after P1**. Each lane is its own branch and worktree. Lanes C and D test against the **frozen contract** and the backend in **mock mode** (fake Gemini), so they never wait for Lane A.

---

## 4. Stage 1 — offline phases

### P1 — Foundations (blocking, ~1 h) — ✅ Done — QA passed

| Task | Output | Status |
|---|---|---|
| Freeze the prototype API contract (13 calls) with machine-readable examples; a test runs every example against the real handler and fails on drift | `docs/api-contract.md` §11, `backend/internal/contract/` | ✅ Done |
| One config struct; environment read only in `config.Load` (injectable lookup); Gemini client, STT and LLM receive config, never read env | `backend/internal/config`, `backend/.env.example`, `agent/.env.example`, `mobile/.env.example` | ✅ Done |
| **Fake Gemini server**: real `generateContent` paths (project + express), fixture-based transcribe/extract, labelled chat, bearer-token check, failure injection (`429`, `500`, `503`, `400`, `empty`, `blocked`, `invalid_json`, `delay`), request log, admin API | `backend/internal/fakegemini`, `backend/cmd/fake-gemini` | ✅ Done |
| Local stack: `docker compose up` runs fake-gemini + backend (real Gemini code path) + frontend | `docker-compose.yml`, backend `Dockerfile` target `fake-gemini` | ✅ Done |
| Test harness containers: `backend-test`, `frontend-test`, `agent-test` (pytest + ruff), `tf-check` (terraform fmt) | `docker-compose.yml` profile `test`, `agent/Dockerfile` | ✅ Done |
| Golden fixtures (embedded, shared by fake, unit and integration tests): `hi-credit-suresh`, `bn-credit-ramesh`, `hi-unclear-amount`, `no-speech`; real audio recorded later by you | `backend/internal/fixtures/data/` | ✅ Done |
| Testability refactor pulled forward: `App.Routes()`, `SeedDemo()`, `stt.RenderLines()` | `backend/cmd/server`, `backend/internal/stt` | ✅ Done |

**Unit tests:** config (defaults, every variable, whitespace, invalid values, all errors reported together); fixtures (coverage of cases, excerpts survive the evidence check, validation, unclear amount is null, silence renders empty); fake Gemini (real-client compatibility, fixture selection order, request validation, token, every failure mode, model filter, delay vs client timeout, admin API); contract (well-formed files, agent uses read-only calls only, shape checker); **end-to-end contract run** (upload → process → pending ₹450 khata → approve → dues) against fake Gemini.
**Exit gate:** ✅ `docker compose --profile test run backend-test | agent-test | tf-check` green; ✅ `docker compose up` smoke: `/healthz` `mock=false`, upload `FIXTURE:hi-credit-suresh` → pending ₹300 khata for Suresh; ✅ contract committed in `docs/api-contract.md` §11.
**QA gate:** ✅ passed — 69/69 gate cases ([plan](qa/p1/test-plan.md) · [review](qa/p1/review.md) · [report](qa/p1/report.md)). Defects found and fixed in P1: shop isolation (D-1), data race in `Process` (D-2), chunk-seq reuse acknowledged (D-6), upload validation (D-7), API key in URL/errors (D-8), endpoint validation (D-13). 82 lower-priority cases moved to the P2 backlog (`qa/p1/review.md` §4).
**Known gaps handed to P2:** unit coverage of `internal/gemini`, `internal/stt`, `internal/llm` is measured only through other packages; `gemini` still shells out to `gcloud` for local tokens.

### P2 — Backend pipeline (Lane A, ~3 h) — ✅ Done — QA passed

Branch `p2-backend-pipeline`, uncommitted. P2 refactored the P1 draft for testability, added unit tests, and fixed the P1 QA backlog (`qa/p1/review.md` §4).

| Task | Output | Status |
|---|---|---|
| `gemini.Client` takes `Doer` (HTTP), `TokenSource`, `Sleeper` via options; no env reads, no `exec` inside. Token sources: metadata server (Cloud Run), static (fake/tests), cached + `FirstOf`; `gcloud` (dev only) lives in `cmd/server` | `internal/gemini/gemini.go`, `token.go` | ✅ Done |
| Error classes: `StatusError.Temporary()` only 429/503 (D-12), `TransportError` (temporary, no URL in text), `ErrEmpty`/`ErrBlocked`/`ErrTruncated` permanent; `Retry-After` honoured, capped 30 s (D-9); `finishReason`/`blockReason` decoded (D-10); rune-safe error bodies | `internal/gemini` | ✅ Done |
| `stt.Gemini.Transcribe` → `Result.Lines` + text; one retry on invalid JSON → `ErrInvalidJSON` (D-11); line breaks and tag characters cannot forge a `[X/role]` line (D-21) | `internal/stt` | ✅ Done |
| `EvidenceCheck`: excerpt inside ONE utterance, ≥ 4 letters/digits (D-5); amount must be written in its excerpt, any Indian script digits and `1,20,000` grouping, else amount → null and confidence below review threshold (D-4) | `internal/llm/gemini_provider.go` | ✅ Done |
| Config: id regexes for project/location/models without echoing values (D-14); weak/placeholder `JWT_SECRET` flagged (D-15); one credential mode only (D-16) | `internal/config` | ✅ Done |
| `Process` split: `prepareRun`, `transcribeSession`, `extractSession`, `storeRecords`, `failSession`, `finishJob`; content-hash record IDs (D-23); rune-safe excerpts (D-3); a failed re-run keeps earlier records and transcript (D-19, decision 6); job message `Failed: n of m…`; empty date 0/0 | `cmd/server/pipeline.go` | ✅ Done |
| Pure helpers: `BuildChatContext` (store lock released during the model call, D-22), `CustomerLedger` grouped by customer ID with newest `lastEntryAt` (D-18), `DashboardTotals` consistent with dues (D-17), shop-local dates for uploads, default date and nightly run (decision 5) | `cmd/server/shopdata.go` | ✅ Done |
| GraphQL: `triggerProcessing` date must be `YYYY-MM-DD` → `BAD_USER_INPUT`, unknown shop → `NOT_FOUND`, no job created (D-20); invalid timezone rejected; `OPTIONS /healthz` → 204 no body (D-24) | `cmd/server/main.go` | ✅ Done |
| Harness: `backend-test` on Debian Go 1.22 with `-race`; docs and `.env.example` files mounted, `QA_REPO_ROOT=/repo`, so parity tests run in the standard harness (D-25) | `backend/Dockerfile`, `docker-compose.yml` | ✅ Done |

**Unit tests:**

| Package | Cases |
|---|---|
| `gemini` | regional URL; auth + `x-goog-user-project` headers; retry only 429/503, max 2; no retry on 400; empty candidates → `ErrEmpty`; schema only when set; context cancel stops retries |
| `stt` | model JSON → lines; overlap tag; empty `lines`; invalid JSON → permanent error |
| `llm` | evidence keeps exact excerpts, drops invented, strips speaker tags, normalizes spaces; no model call on empty transcript; exactly one retry on invalid JSON |
| `cmd/server` | chunk order by `StartedAt`/`ChunkSeq`; STT error → `FAILED`, no records; khata `Pending`; pending not in dues; re-process idempotent; `BuildChatContext` marks pending vs approved |
| Integration (no cloud) | backend + fake Gemini: upload → process → records match `expected.json` |

**Exit gate:** ✅ `docker compose --profile test run backend-test` green with `-race` (Go 1.22); ✅ coverage `gemini` 96.6%, `stt` 100%, `llm` 88.3%, `config` 100%; ✅ compose smoke: upload `FIXTURE:bn-credit-ramesh` → pending ₹450 khata (excerpt ৪৫০), bad date → `BAD_USER_INPUT`, `OPTIONS /healthz` → 204.
**QA gate:** ✅ passed — 155/155 cases after one fix round ([plan](qa/p2/test-plan.md) · [review](qa/p2/review.md) · [report](qa/p2/report.md)). Run 1: 127/155; 23 defects fixed:
- P1: D-26 (second genuine credit lost), D-29 (crash when a session is deleted mid-run), D-30 (expired metadata token cached), D-49 (client disconnect cancelled the run).
- P2: D-27, D-28, D-34, D-35, D-36, D-37, D-50.
- P3: D-31, D-32, D-33, D-38, D-39, D-40, D-41, D-42, D-43, D-45, D-48, D-51.

D-52 was withdrawn: it was a full Docker disk, not the product.
**Decisions:** Q-15 a run is not cancelled on disconnect; Q-16 "…Today" totals count only the queried date. **Open:** Q-21 a payment counts on its credit's date (no payment date stored).
**Not fixed (report only):** D-44 `deleteSession` leaves audio files, D-46 no injectable clock, D-47 provider panic leaves the store lock held.

---

### P3 — Gemini Enterprise agent (Lane C, ~3 h build + tests)

| Task | Notes |
|---|---|
| `agent/galla_agent/config.py` | `GALLA_API_URL`, service credentials, model name, `SHOP_ID` |
| `agent/galla_agent/client.py` | `GraphQLClient` (httpx, injected transport); login + token refresh; **query-only** method (rejects any `mutation`) |
| `agent/galla_agent/tools.py` | `get_customer_dues`, `get_pending_khata`, `get_demand(period)`, `get_feedback(period)`, `get_dashboard(date)`; each returns `{"status", "data", "source"}` |
| `agent/galla_agent/agent.py` | ADK `LlmAgent`, Gemini 3.5 Flash, instruction: only tool data, "no data" if missing, never call pending "approved", answer in user's language, cite source |
| `agent/deploy/` | Agent Engine deploy script + Gemini Enterprise registration script (parameterised; run in P9) |
| Requirements pinned (`google-adk==2.16.0`) | — |

**Unit tests (`pytest`, offline):** each tool sends the right query + variables; client refuses mutations; backend error → `status:"error"` (no invented data); pending vs approved preserved; token refresh on 401; agent object builds with all 5 tools and the instruction contains the safety rules.
**Eval set (run live in P9):** 8 questions in Hindi, Bengali, English with expected tool calls, stored as `agent/eval/galla.evalset.json`.
**Exit gate:** pytest green; `adk web` loads the agent locally (model calls need cloud; tools are tested offline).

---

### P5 — Infrastructure as code (Lane B, ~3 h, validate only)

**Orchestration model:** Terraform owns all infrastructure and deployments. One wrapper, `make cloud-up`, runs the steps in order so that one command builds the demo.

```text
deploy/
├── Makefile                 # cloud-up, cloud-down, smoke (orchestration entry point)
├── cloudbuild.yaml          # test → build images → push (called by Terraform step 2)
├── smoke.sh                 # post-deploy checks
└── terraform/
    ├── bootstrap/           # state bucket + enable APIs (local state, run once)
    ├── envs/demo/           # main.tf, variables.tf, terraform.tfvars, backend.tf (GCS state)
    └── modules/
        ├── artifact_registry/
        ├── storage/         # data bucket (Cloud Run volume), audio lifecycle: delete after 30 days
        ├── iam/             # service accounts: api (Vertex AI User, bucket RW), agent (Vertex AI User), build
        ├── secrets/         # JWT secret, agent service login (Secret Manager)
        ├── cloud_run/       # galla-api, galla-web (image tag variable, max-instances=1 for api)
        ├── agent_engine/    # Agent Engine resource for the ADK agent
        └── gemini_enterprise/ # app + agent registration
```

| `make cloud-up` step | What runs |
|---|---|
| 1 | `terraform -chdir=bootstrap apply` — state bucket, enable APIs (`aiplatform`, `run`, `artifactregistry`, `cloudbuild`, `secretmanager`, `storage`, `discoveryengine`) |
| 2 | `terraform -chdir=envs/demo apply -target=module.artifact_registry,module.iam,module.storage,module.secrets` |
| 3 | `gcloud builds submit --config cloudbuild.yaml` → images tagged with the commit |
| 4 | `terraform -chdir=envs/demo apply -var image_tag=<commit>` — Cloud Run services, Agent Engine, Gemini Enterprise registration |
| 5 | `smoke.sh` |

**To verify when cloud is ready:** Terraform support for Agent Engine and for Gemini Enterprise agent registration. If a resource is missing in the provider, that module wraps the documented REST/CLI call in a `terraform_data` + `local-exec` with the same inputs and outputs, so the orchestration stays in Terraform.

**Offline checks:** `terraform fmt -check`, `terraform init -backend=false && terraform validate`, `tflint` for each module and env; `cloudbuild.yaml` and Dockerfiles build locally; `smoke.sh` passes against the local stack.
**Exit gate:** all checks green; `terraform.tfvars.example` documents every variable.

---

### P4 — Mobile app (Lane D, ~4 h)

| Task | Notes |
|---|---|
| `mobile/` Expo (React Native, TypeScript) | Screens: Login, Recorder, Needs review, Dues |
| `src/lib/api.ts` | `ApiClient` (login, GraphQL query/mutation, chunk upload); base URL from config |
| `src/lib/chunker.ts` | 30 s chunks, `chunkSeq`, SHA-256 checksum (same as backend `Checksum`) |
| `src/lib/uploadQueue.ts` | persistent queue, retry with backoff, delete only after acknowledgement (`duplicate:true` counts as ack) |
| Recorder screen | start / pause / stop, recording indicator always visible, **Process now** |
| Needs review screen | pending khata + evidence; Approve / Reject |
| Web build works (`expo export -p web`) | Android-only features behind `Platform.OS` checks |

**Unit tests (`jest-expo`):** checksum equals backend value for a fixture; sequence increments and resets per session; failed upload stays queued and retries; duplicate response removes item; approve sends `confirmExtraction` with the right id; auth header sent; recorder state machine (idle → recording → paused → stopped).
**Exit gate:** tests green; recording from the Android emulator (host mic) appears as pending khata in the local dashboard.

---

### P6 — Dashboard updates (Lane A, ~1.5 h, after P2)

| Task |
|---|
| Every new khata shows **Pending approval** with evidence; Approve / Reject; **Approve all clear** |
| Session view shows transcript lines with speaker labels |
| Failed processing shows "Report delayed — retry", never empty/fake data |
| Banner when `/healthz` reports `mock=true` |

**Unit tests (`vitest`):** pending rows render actions; approve calls `confirmExtraction` and removes the row; dues exclude pending; failed job message; banner only when `mock=true`.

---

### Stage 1 timeline (IST)

| Time | Lane A | Lane B | Lane C | Lane D |
|---|---|---|---|---|
| 21:30–22:30 | **P1 (all)** | | | |
| 22:30–01:30 | P2 | P5 | P3 | P4 |
| 01:30–03:00 | P6 | P5 checks | P3 tests | P4 continue |
| 03:00–06:30 | sleep · you record 3 audio fixtures in the morning | | | |
| 06:30–07:30 | Review + merge all Stage 1 branches; full test run in Docker | | | |

---

## 5. Stage 2 — cloud phases (start when credentials arrive)

### P7 — Provision and deploy (~1.5 h)

| Task |
|---|
| You: `gcloud auth login` + `gcloud auth application-default login`; give project ID; confirm Gemini Enterprise subscription/trial + admin role |
| Fill `terraform.tfvars`; run `make cloud-up` |
| Fix provider gaps found in P5 "to verify" items |

**Exit gate:** `smoke.sh` passes on Cloud Run; `/healthz` shows `mock=false`; data survives a new revision.

### P8 — Live Gemini validation (~1.5 h, parallel with P9)

| Task |
|---|
| Confirm Gemini 3.5 Flash / Flash-Lite in `asia-south1`; otherwise change model/location variables and re-apply |
| `go test -tags=live` with your 3 recorded fixtures; tune prompts only if needed |
| Write measured results to `docs/accuracy.md` |

**Exit gate:** ≥ 2 of 3 fixtures produce the expected records.

### P9 — Agent Engine + Gemini Enterprise (~2 h, parallel with P8)

| Task |
|---|
| Agent deployed to Agent Engine by Terraform (P7); run `adk eval` against it (target ≥ 7/8) |
| Agent registered in Gemini Enterprise; test Hindi, Bengali, English questions in the Gemini Enterprise chat |
| **Fallback** if registration is blocked: `adk web` + in-app Assistant; say so in the submission |

### P10 — Integration and rehearsal (~2 h)

| Task |
|---|
| `deploy/e2e.sh` on cloud: upload fixtures → process → compare with `expected.json` → approve one → agent tool shows the due |
| Mobile release: web export hosted; Android build → APK + Appetize link |
| Demo reset script; rehearse the 5-minute flow 3 times; bug fixes only |

**Exit gate:** e2e passes 3 runs in a row.

### P11 — Submission (~2.5 h)

| Task |
|---|
| Demo video (3–5 min), labelled as a recording of a real run, including the **Gemini Enterprise agent** answering in Bengali and Hindi |
| README "For judges": web URL, demo login, mobile web URL, Appetize link, APK, video |
| Architecture slide: prototype (Cloud Run + Terraform) vs production design (GKE, Pub/Sub, Cloud SQL) |
| Measured accuracy from `docs/accuracy.md` only |

### Stage 2 timeline (IST, 5 Dec)

| Time | Work |
|---|---|
| 07:30–09:00 | P7 |
| 09:00–11:00 | P8 ∥ P9 |
| 11:00–13:00 | P10 |
| 13:00–15:30 | P11 |
| 15:30–21:00 | Buffer (cloud delays, registration approval) |

If credentials arrive later than 08:00, the buffer absorbs it. **Cut order if late:** Appetize/APK → mobile web build → P6 polish → agent eval breadth. **Never cut:** P2, P3, P7, Gemini Enterprise registration (or its documented fallback), the video.

---

## 6. What I need from you

| # | Action | When |
|---|---|---|
| 1 | Approve this plan | Now |
| 2 | Review + merge each phase branch | During Stage 1 |
| 3 | Record 3 short Hindi/Bengali conversations (one with an unclear amount) | Before P8 |
| 4 | GCP project ID, `gcloud` login, Gemini Enterprise admin access | Start of P7 |
| 5 | Android emulator with host microphone input | P4 exit / P10 |

---

## 7. Risks and controls

| Risk | Control |
|---|---|
| Real Gemini behaves differently from the fake | Fake responses copied from the documented response format; P8 live tests early in Stage 2; prompts are config |
| Terraform provider lacks Agent Engine / Gemini Enterprise resources | `terraform_data` + `local-exec` wrapper with the same inputs (P5) |
| Gemini 3.5 not enabled in `asia-south1` | Model and location are Terraform variables; switch and re-apply; state it honestly |
| Agent Engine not in `asia-south1` | Agent region is a separate variable; data stays in Mumbai; state it |
| Gemini Enterprise registration needs admin approval / time | Starts in P7 apply; 5.5 h buffer; documented fallback |
| Credentials arrive late | Stage 2 fits in ~8 h; buffer covers ~5 h of delay |
| Cloud Run restart loses data | Cloud Storage volume; `max-instances=1` |
| Live demo fails | Video of a real run (ADR-036: labelled, never fake output) |

## 8. Honest status lines for the submission

- "Transcription and extraction are live Gemini calls. No sample data is shown."
- "Every credit record waits for the owner's approval."
- "All infrastructure is created by Terraform. The prototype runs as one service on Cloud Run; the production design (GKE, Pub/Sub, Cloud SQL) is in architecture.md."
- Accuracy: only numbers measured on our own recordings.
