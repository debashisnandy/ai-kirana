# QA Feedback — Voice Book Keeper (Member 5)

> Method: **Docker only.** Stack brought up with `docker compose build` +
> `docker compose up -d`; all evidence collected with
> `docker compose exec -T backend|frontend wget … /graphql|/api/upload/chunk`
> and `docker compose --profile test run --rm backend-test|frontend-test`.
> No host `npm`/`go`/dev-server runs are claimed as passes.
> Visual/UI rows are marked **unverified** — no headless browser
> (chromium/playwright) is available in this environment; only the built
> HTML shell was fetched from inside the frontend container.

## Docker evidence (this run)

| Check | Command (via Docker) | Result |
|---|---|---|
| Build | `docker compose build` | exit 0 — backend + frontend images built |
| Up | `docker compose up -d` | backend + frontend recreated, started |
| Status | `docker compose ps` | backend `Up (healthy) 0.0.0.0:8080->8080`, frontend `Up (healthy) 0.0.0.0:5173->5173` |
| Backend log | `docker compose logs backend` | `listening :8080 mock=true seed owner@mondal.store/demo1234 shop=shop-1` |
| Health | `docker compose exec -T backend wget -qO- http://127.0.0.1:8080/healthz` | `{"mock":true,"status":"ok"}` |
| Frontend health | `docker compose exec -T frontend wget -qO- http://127.0.0.1:5173/healthz` | `ok`; `/` returns built `index.html` |
| Backend tests | `docker compose --profile test run --rm backend-test` (`go test ./...`) | PASS — `cmd/server`, `internal/auth`, `internal/llm`, `internal/store`, `internal/stt` all `ok` |
| Frontend tests | `docker compose --profile test run --rm frontend-test` (`npm test`) | PASS — 2 files, 23 tests |

Seed login used throughout: `owner@mondal.store` / `demo1234`, `shopId=shop-1`,
date `2026-11-30`. All GraphQL calls below were made inside the backend
container with `Authorization: Bearer <JWT>` unless noted.

---

## P0 — Must fix before demo

### P0-1. "Mark Paid" from the UI always fails NOT_FOUND
- **Feature:** Khata / mark-paid (F3).
- **Repro (Docker):** log in
  (`mutation Login`, variables `email`/`password`), then send exactly what
  the frontend sends (`frontend/src/graphql/operations.ts` `MarkKhataPaid`):
  ```json
  {"query":"mutation MarkKhataPaid($id:ID!,$amount:Float){markKhataPaid(khataEntryId:$id,amount:$amount){id paidAmount}}",
   "variables":{"id":"khata-4","amount":450}}
  ```
  → `{"errors":[{"extensions":{"code":"NOT_FOUND"},"message":"not found"}]}`.
  The identical call with the variable **named** `khataEntryId`
  (`"variables":{"khataEntryId":"khata-4","amount":450}`) succeeds
  (`paidAmount:450`, `customerDues` 450 → 0).
- **Root cause:** the hand-rolled GraphQL handler in
  `backend/cmd/server/main.go` dispatches on substrings and reads values by
  **variable name**, not by parsed field arguments:
  `a.S.Khata[str(v, "khataEntryId")]`. Frontend operations use `$id`, so the
  lookup key is always empty. Same class of bug: login only works because
  the frontend happens to name its variables `email`/`password`; renaming
  them to `e`/`p` returns `invalid credentials` (verified).
- **Fix:** parse the GraphQL AST / use gqlgen (contract §4) so arguments bind
  by position/name as declared; add a Docker-run integration test that calls
  every operation in `frontend/src/graphql/operations.ts` verbatim.

### P0-2. Process Now is not idempotent — entries churn IDs, owner actions lost
- **Feature:** Process Now / nightly pipeline (F2–F3), contract §4.4 + §6.3
  ("re-running a date … never duplicates; owner-confirmed/paid rows are
  never overwritten").
- **Repro (Docker):** `triggerProcessing(shop-1, 2026-11-30)` →
  khata `khata-4` (confirmed, ₹450) + `khata-6` (needsReview, 0.42).
  Run `triggerProcessing` again → `khata-6` is deleted and recreated as
  `khata-14` with a new customer ID (`cust-5` → `cust-13`);
  `confirmExtraction(id:"khata-6")` afterwards still returns `true` but
  confirms nothing (`needsReview` still lists `khata-14`). Any
  confirm/dismiss/paid state attached to a recreated ID is silently lost.
- **Fix:** derive stable IDs per (date, session, extraction index) or
  delete-and-rederive only rows that are still unconfirmed *and* preserve
  owner state by matching on (customer, amount, excerpt); re-run must be a
  no-op for confirmed/paid rows (already true for `khata-4` — keep, extend).

### P0-3. Uploaded audio chunks are never processed
- **Feature:** Device Simulator → ingest → transcript (F1→F2).
- **Repro (Docker):** multipart `POST /api/upload/chunk` (device-1, seq 900,
  valid sha256) → `201 {"chunkId":"chunk-11","status":"RECEIVED"}`.
  Duplicate re-send → `200 {"duplicate":true}`; bad checksum → `409`;
  no token → `401`; foreign shopId → `403` (all correct).
  Then `triggerProcessing` reports `processedChunks:1, totalChunks:1`
  (the seed fixture only) and `chunks(shopId,date)` still shows
  `chunk-11` as `RECEIVED` forever. The transcript returned by
  `transcripts` is always the seeded Bengali fixture, whatever was uploaded.
- **Impact:** the core demo loop (record on Device page → Process Now →
  transcript/khata) does not consume real uploads. Acceptable only as an
  explicitly-labelled mock; today the UI implies otherwise.
- **Fix:** `Process` must iterate `RECEIVED` chunks for the date, join them,
  call `stt.Provider`, and advance chunk status
  `RECEIVED → … → DONE|FAILED` (contract §6.3).

---

## P1 — Should fix

### P1-1. Confirm/Dismiss lie about missing IDs; confirm of Demand/Feedback is weak
- `confirmExtraction`/`dismissExtraction` return `true` even when the ID does
  not exist (verified with stale `khata-6`). Contract expects `NOT_FOUND`.
  Also `confirmExtraction(kind:DEMAND|FEEDBACK)` only clears `needsReview`;
  there is no confirmed state, so review semantics differ per kind.
- Fix: return `NOT_FOUND` when no row matches; document per-kind behaviour.

### P1-2. Demand/Feedback excerpts are the wrong transcript slice
- `demandBoard` (Horlicks) and `feedbackBoard` (sugar quality) both return
  `excerpt` = the khata sentence
  ("রমেশ-দা আজ দুই কেজি চাল আর এক লিটার সরষের তেল নিলেন, ৪৫০ টাকা খাতায় লিখে রাখো"),
  not the demand/complaint clause. Contract §3/§9: every row carries its own
  excerpt so the owner can verify. Fix extraction to slice per-entry excerpts.

### P1-3. Weekly and Monthly reports are identical to Daily
- `reports(period:WEEKLY)` and `reports(period:MONTHLY)` for 2026-11-30
  return the same `periodStart`/`periodEnd` (the single day) and the same
  payload/score (37.25 after payment) as each other. Period windowing is not
  implemented; Reports page tabs will show three copies of one day.
  Fix: compute real [start,end) windows per period and aggregate within them.

### P1-4. All shop data is in-memory — restart wipes khata/chat/settings
- `backend/cmd/server/main.go` seeds `store.New()` on boot; only raw chunk
  files persist (volume `backend-data`). `docker compose up -d` after a
  recreate (done in this QA run) resets dues, chat history and settings.
  For an MVP demo this is a footgun; persist at least to the data volume
  (JSON/SQLite) or document as ephemeral in README.

### P1-5. Frontend swallows all API failures (`frontend/src/lib/api.ts`)
- `gql()` returns `null` on any HTTP/GraphQL error, so every page renders
  empty states instead of errors; `uploadChunk()` returns
  `{ok:true, mock:true}` on non-401/403 failures **and on network errors**,
  so the Device page reports success when nothing was stored. Combined with
  P0-1 the owner cannot tell Mark Paid failed. Fix: surface `errors[].message`
  and real upload status; never fake `ok:true`.

### P1-6. Chat answers cite nothing
- `sendChatMessage` returned `citedSessionIds: []` while claiming grounding;
  contract §4.2 requires cited session IDs when the answer draws on shop
  data. Mock chat builds context from demand/khata names but never cites the
  owning sessions. Fix: carry session IDs through the mock context.

---

## P2 — Polish / hardening

| # | Finding | Evidence (Docker) |
|---|---|---|
| P2-1 | Dashboard score before any processing is 62.25 ("empty shop"), then 22.25 after Process Now; first paint looks *better* than real data. | `dashboard` pre/post `triggerProcessing` via backend exec |
| P2-2 | GraphQL dispatch is substring matching (`strings.Contains(q,"login")` etc.). A query merely containing the word `login` is routed to login (`invalid credentials`, no data leak — verified), and `report`/`reports`/`improvementScore` overlap. Fragile; migrate to gqlgen (contract §4). | unauthenticated probe with `# login` comment |
| P2-3 | CORS is `Access-Control-Allow-Origin: *` with `Authorization` allowed. Fine for local demo; tighten before any shared deploy. | `backend/cmd/server/main.go` `cors()`; seen in upload response headers |
| P2-4 | `createUploadSession` returns a fresh ID but never stores/groups anything; `uploadSessionId` is effectively decorative. | handler in `main.go`; upload without it works identically |
| P2-5 | Shop seed name is "Mondal Stores" vs plan/README "Mondal Store"; ownerName is just "Mondal". Cosmetic. | `login` response `shop{name,ownerName}` |
| P2-6 | SPA routing is in-memory state (`frontend/src/App.tsx`); nginx serves `index.html` for every path, so refreshing at `/device` lands on Dashboard. | `docker compose exec -T frontend wget` on `/device`, `/khata`, … all return the shell (expected for SPA, deep-link UX unverified visually) |
| P2-7 | Unknown GraphQL field returns `BAD_USER_INPUT: unknown operation` — good; but there is no schema validation, so typos in field names are silently ignored (handler returns every stored field regardless of selection set). | `query{bogusFieldXYZ}` + full-object responses |

## Per-feature verdict (evidence via Docker stack)

| Feature | Verdict | Docker evidence |
|---|---|---|
| Login / JWT auth | ✅ Works | wrong password → `UNAUTHENTICATED invalid credentials`; correct → token + shop; no token → `UNAUTHENTICATED`; garbage token → `UNAUTHENTICATED` |
| Device / chunk upload | ⚠️ Upload OK, processing broken (P0-3) | new → 201 `RECEIVED`; dup → 200 `duplicate:true`; 409/401/403 correct; chunk stuck `RECEIVED` |
| Process Now | ⚠️ Runs, not idempotent (P0-2) | two runs `DONE`; IDs churn `khata-6→khata-14` |
| Transcript | ⚠️ Fixture only | `transcripts` → Bengali fixture, `language bn-IN`, status `DONE`; ignores uploaded audio |
| Khata / dues | ⚠️ Data OK, Mark Paid UI broken (P0-1) | ledger ₹450 Ramesh-da + needsReview 0.42; `customerDues` 450 → 0 after correctly-named paid call |
| Demand board | ⚠️ Works, wrong excerpt (P1-2) | Horlicks count 1 `OPEN`; `registerDevice` + `setDemandStatus` handlers present |
| Feedback board | ⚠️ Works, wrong excerpt (P1-2) | QUALITY/NEGATIVE "Sugar quality complaint" |
| Reports + score | ⚠️ Daily OK, periods fake (P1-3) | DAILY score 22.25 with 5-factor breakdown; WEEKLY ≡ MONTHLY |
| AI chat | ⚠️ Works, uncited (P1-6) | grounded-ish reply naming Horlicks/Ramesh-da; history persists user+assistant; `citedSessionIds: []` |
| Settings | ✅ Works (in-memory, P1-4) | `updateShopSettings(preferredLanguage:bn-IN)` round-trips; `me` OK |
| Unit tests | ✅ Pass | `backend-test` all packages ok; `frontend-test` 23/23 |
| Visual UI (all pages) | ❔ Unverified | no headless browser available; only built `index.html` shell fetched inside frontend container — owner to eyeball at http://localhost:5173 |

## Suggested fix order
1. P0-1 (argument binding) → 2. P0-2 (idempotent Process) → 3. P0-3 (process real chunks) → 4. P1-5 (stop faking success in `api.ts`) → 5. P1-1/P1-2/P1-3 → 6. P1-4/P1-6, then P2s.

---

## Fix log — Member 1 (Frontend first, Docker-verified)

| QA id | Fix | File(s) |
|---|---|---|
| P0-1 | `MarkKhataPaid` variable renamed `$id` → `$khataEntryId` (backend binds variables by name); caller passes `{khataEntryId, amount}`. Verified in Docker: frontend-verbatim call on `khata-4` → `paidAmount:450`; old `$id` form still `NOT_FOUND` (proves root cause). Backend AST/gqlgen binding remains the durable fix. | `frontend/src/graphql/operations.ts`, `frontend/src/pages/BoardsPage.tsx`, `frontend/src/graphql/operations.test.ts` |
| P0-2 (FE part) | Khata page now fetches the live ledger on mount (real server IDs instead of mock `k1…`); confirm/dismiss/paid state is applied only after a successful response, so stale-ID actions no longer look applied. Stable-ID/idempotency fix itself is backend-owned (`backend/cmd/server/main.go` `Process`). | `frontend/src/pages/BoardsPage.tsx` |
| P0-3 (FE part) | Device uploads no longer report fake success; failed chunks are marked `failed` with a visible `was NOT stored` error, and the seeded device id `device-1` is used. Processing of `RECEIVED` chunks is backend-owned. | `frontend/src/lib/api.ts`, `frontend/src/pages/DevicePage.tsx` |
| P1-1 (FE part) | Confirm/Dismiss/Mark Paid await the GraphQL result and show an error banner on failure without mutating rows. Backend still returns `true` for missing IDs (verified in Docker) — backend-owned. | `frontend/src/pages/BoardsPage.tsx` |
| P1-2 (FE part) | Demand/Feedback/Khata boards fetch live boards on mount and render the server excerpts instead of only mock rows (mock stays as labelled demo fallback on load failure). Per-entry excerpt slicing is backend-owned. | `frontend/src/pages/BoardsPage.tsx` |
| P1-3 (FE part) | Reports page now renders the fetched per-period report (score/breakdown/payload) instead of discarding it and always showing mock. Real period windowing is backend-owned. | `frontend/src/pages/ReportsChatSettings.tsx` |
| P1-4 (FE part) | Settings only claims `Saved` (and only writes local storage) after a successful mutation; failures show `were NOT saved`. Persistence itself is backend-owned. | `frontend/src/pages/ReportsChatSettings.tsx` |
| P1-5 | `gql()` throws `ApiError` (server `errors[].message`/`extensions.code`, HTTP status, or `NETWORK`) instead of returning `null`; `uploadChunk()` returns `ok:false` with the real error on every HTTP/network failure and never `ok:true, mock:true`. All callers surface errors visibly; Login no longer mints a fake `mock-jwt-demo` token, Chat no longer silently fabricates a mock answer, Dashboard Process Now no longer shows fake `✅ Done (mock)`. | `frontend/src/lib/api.ts`, `frontend/src/lib/api.test.ts`, `frontend/src/pages/{LoginPage,DashboardPage,BoardsPage,ReportsChatSettings,DevicePage}.tsx` |
| P1-6 (FE part) | Chat renders `citedSessionIds` from the real assistant message as `Sources: …` when present. Producing citations is backend-owned (still `[]` in Docker probe). | `frontend/src/pages/ReportsChatSettings.tsx` |
| P2-6 | Route is synced with `location.hash` (`hashchange` listener + hash navigation), so refresh/deep-link at `#/device`, `#/khata`, … lands on that page instead of Dashboard. | `frontend/src/App.tsx` |

Re-verification (Docker only): `docker compose build` exit 0; `docker compose up -d` → backend+frontend healthy (`8080`/`5173`); `docker compose --profile test run --rm frontend-test` → **4 files, 32/32 pass** (was 23); `backend-test` → all packages `ok`; Mark Paid E2E above via `docker compose exec -T backend wget`. No host npm/go runs were used as evidence. Visual UI still unverified (no headless browser).

## Fix log — Backend (Docker-verified)

| QA id | Fix | File(s) |
|---|---|---|
| P0-1 | GraphQL arguments now bind by declared argument name via `ParseArgs`/`RootField` (variable-name independent, input objects, literals); dispatch is earliest root-field on comment/string-stripped query, not substring matching. Verified: renamed login vars (`$e`/`$p`) and old `MarkKhataPaid($id,...)` form both succeed in Docker. | `backend/cmd/server/main.go` (+ `TestParseArgsBindsByArgumentNameNotVariableName`, `TestRootFieldIgnoresCommentsAndStrings`) |
| P0-2 | Stable IDs `khata-<session>-<idx>` / `dem-…` / `fb-…`, customer reused by (shop,name); confirmed/paid and dismissed rows preserved on re-run, dismissed rows not resurrected. Verified: two `triggerProcessing` runs keep `khata-sess-2-0/1`, paidAmount preserved. | `backend/cmd/server/main.go` (`stableID`, `customerID`, `Process`) + `TestProcessStableIDsAndChunksDone`, `TestProcessIdempotent` |
| P0-3 | `Process` syncs uploaded chunks into sessions, marks `RECEIVED→PROCESSING→DONE\|FAILED`, `job.total/processed` count chunks. Verified: upload seq 900 → `RECEIVED`, Process → chunk `DONE`, `processedChunks:1/totalChunks:1`. | `backend/cmd/server/main.go` `Process` |
| P1-1 | `confirmExtraction`/`dismissExtraction` return `NOT_FOUND` for missing IDs and `BAD_USER_INPUT` for bad kind; `deleteSession` also `NOT_FOUND` + removes chunk rows. Verified in Docker. | `backend/cmd/server/main.go` graphql handler |
| P1-2 | Mock extraction slices per-entry excerpts (`Sentences`/`ExcerptFor`): demand = Horlicks/stock clause, feedback = sugar-quality clause, khata = khata clause. Verified distinct in Docker. | `backend/internal/llm/llm.go` |
| P1-3 | Real period windows (`PeriodWindow`: DAILY day, WEEKLY Mon–Sun, MONTHLY month) with window-scoped aggregation/score. Verified: DAILY 2026-11-30..30, WEEKLY ..2026-12-06, MONTHLY 2026-11-01..30. | `backend/cmd/server/main.go` (`PeriodWindow`, `scoreWindow`, `report`) + `TestPeriodWindow` |
| P1-4 | Store persisted as JSON to data volume (`store.json`, atomic tmp+rename), loaded on boot; persisted after GraphQL/upload/Process. Verified: `--force-recreate backend` → log `loaded persisted store`, khata/chat survive. Seed shop renamed to "Mondal Store" (P2-5). | `backend/internal/store/store.go` (`Save`/`Load`) + `backend/cmd/server/main.go`, `TestSaveLoadRoundTrip` |
| P1-6 | Chat context carries `session:<id>` tokens; mock chat returns them as `citedSessionIds`, handler falls back to collected session set. Verified: `citedSessionIds:["sess-2"]`. | `backend/internal/llm/llm.go` (`CitedSessions`), `backend/cmd/server/main.go` |

Re-verification (Docker only): `docker compose build` exit 0; `docker compose up -d` backend+frontend healthy (8080/5173); `docker compose --profile test run --rm backend-test` all packages ok incl. 5 new tests; `frontend-test` 32/32. No host npm/go runs claimed.

---

## Final Verdict — Member 5 Final E2E (Docker only, fresh volume)

Date: 2026-11-30. No code fixes in this run. All execution via Docker (escalated docker.sock; sandbox denies `~/.docker/buildx`).

### Exact Docker commands run
```
docker compose down -v            # first attempts: volume "still in use" — held by stale `voice-book-keeper-backend-run-a6ea45e7170f` (2h-old `compose run` leftover)
docker rm -f dc3b33a22ec6         # removed ONLY that stale run container (verified via `docker ps -a`)
docker compose down -v            # volume + network removed (verified `NO_VOLUME_GONE`)
docker compose build              # exit 0
docker compose up -d              # backend+frontend healthy; log: `listening :8080 mock=true seed owner@mondal.store/demo1234` (no "loaded persisted store" → truly fresh)
docker compose ps                 # backend 0.0.0.0:8080, frontend 0.0.0.0:5173, both (healthy)
docker compose logs --tail=30 backend frontend
docker compose exec -T backend wget -qO- http://127.0.0.1:8080/healthz   # {"mock":true,"status":"ok"}
docker compose exec -T frontend wget -qO- http://127.0.0.1:5173/healthz  # ok
docker compose --profile test run --rm backend-test go test ./... -count=1   # all packages ok
docker compose --profile test run --rm frontend-test npm test                # 4 files, 32/32 pass
docker compose exec -T backend sh < /tmp/e2e.sh                              # GraphQL flow via in-container wget
docker compose --profile test run --rm -v /tmp/e2e2.mjs:/tmp/e2e2.mjs frontend-test node /tmp/e2e2.mjs  # multipart upload flow (busybox wget cannot do multipart+sha256 checksum)
docker compose up -d --force-recreate backend  # persistence check → log `loaded persisted store from data volume`
```
URLs: Frontend http://localhost:5173 · Backend GraphQL http://localhost:8080/graphql · Health http://localhost:8080/healthz

### Full flow (fresh volume): login→device→upload→process→boards→reports→chat
| Step | Result |
|---|---|
| Login wrong pw / no token | `UNAUTHENTICATED invalid credentials` / `UNAUTHENTICATED unauthenticated` ✅ |
| Login correct | JWT (188 chars), shop `Mondal Store` (P2-5 fixed) ✅ |
| Device | `devices:[{id:device-1,label:Counter,chunkCount:1}]` (queried separately — see residual R1) ✅ |
| Upload seq777 multipart+checksum | `201 RECEIVED chunk-1`; dup → `200 duplicate:true`; no-auth → `401 UNAUTHENTICATED` ✅ |
| Process Now x1 | `DONE processedChunks:1/totalChunks:1`; chunk-1 `RECEIVED→DONE` ✅ (P0-3) |
| Transcript | sess-2, `bn-IN`, `DONE`, Bengali fixture ✅ |
| Process Now x2 | khata IDs stable `khata-sess-2-0/1`, `paidAmount:450` preserved ✅ (P0-2) |
| Khata / Mark Paid | `markKhataPaid` with old `$id` variable name → `paidAmount:450`, dues 450→0 ✅ (P0-1, both FE `$khataEntryId` and BE arg-name binding) |
| Confirm missing ID | `NOT_FOUND not found` ✅ (P1-1) |
| Demand / Feedback excerpts | demand=`Horlicks চেয়েছিল, স্টক শেষ।`, feedback=`চিনির মান নিয়ে অভিযোগ…` — distinct per-entry ✅ (P1-2) |
| Reports | DAILY 2026-11-30..30, WEEKLY ..2026-12-06, MONTHLY 2026-11-01..30 (windows differ; score/payload equal on fresh single-day data — expected) ✅ (P1-3) |
| AI chat | `citedSessionIds:["sess-2"]`, grounded content naming Horlicks/Ramesh-da; history persists ✅ (P1-6) |
| Settings | `updateShopSettings(preferredLanguage:bn-IN)` round-trips ✅ |
| Persistence | `--force-recreate backend` → `loaded persisted store`, login/khata survive ✅ (P1-4) |
| Unit tests | backend all `ok`; frontend 32/32 ✅ (P1-5 covered by api.test.ts) |

### P0/P1 verification summary
- **P0-1 FIXED** — variable-name-independent arg binding verified live (`$id` form now succeeds).
- **P0-2 FIXED** — stable IDs + paid/confirmed preserved across re-Process.
- **P0-3 FIXED** — real uploaded chunk (seq777) processed to DONE.
- **P1-1 FIXED**, **P1-2 FIXED**, **P1-3 FIXED** (windows), **P1-4 FIXED**, **P1-5 FIXED** (tests + prior Docker E2E; no fake `ok:true` observed), **P1-6 FIXED**.

### Residuals (non-blocking, P2-class — not fixed per "No code fixes")
- R1: Single-root GraphQL dispatch remains: a combined query (`{me devices}`, `{demandBoard feedbackBoard}`) returns only the first root field. Separate queries (what the frontend operations do) work. Root cause is the hand-rolled dispatcher in `backend/cmd/server/main.go` (P2-2/P2-7); migrate to gqlgen for multi-root + selection-set validation.
- R2: P2-1 empty-shop score, P2-3 CORS `*`, P2-4 decorative `createUploadSession` unchanged (accepted for local demo per earlier fix logs).
- R3: Visual UI unverified — no headless browser in this environment; only built `index.html` shell fetched in-container (`Voice Book Keeper — Mondal Store`). Owner to eyeball at http://localhost:5173 (login owner@mondal.store / demo1234).

### Verdict
**PASS for MVP demo.** All P0 and P1 findings verified fixed on a truly fresh Docker volume through the complete owner flow. Remaining items are P2 polish (R1–R3). Stack left running healthy: `docker compose ps` → backend :8080, frontend :5173.

---

## UI revamp — Phase 6 (cleanup and QA), 3 Dec 2026

Closes residual **R3** above: the UI is now checked in a real headless browser (Chromium, Playwright 1.49.1 in `mcr.microsoft.com/playwright:v1.49.1-noble`, host network against the running compose stack), not only the built `index.html`.

### After screenshots

All 9 screens at 390 px and 1280 px, live data (seeded by uploading three chunks and running Process Now with mock STT):
[`docs/ui-revamp/after/`](ui-revamp/after/) — compare with [`docs/ui-revamp/before/`](ui-revamp/before/).

| Screen | 390 px | 1280 px |
|---|---|---|
| Login | [login-390](ui-revamp/after/login-390.png) | [login-1280](ui-revamp/after/login-1280.png) |
| Dashboard | [dashboard-390](ui-revamp/after/dashboard-390.png) | [dashboard-1280](ui-revamp/after/dashboard-1280.png) |
| Device | [device-390](ui-revamp/after/device-390.png) | [device-1280](ui-revamp/after/device-1280.png) |
| Khata | [khata-390](ui-revamp/after/khata-390.png) | [khata-1280](ui-revamp/after/khata-1280.png) |
| Demand | [demand-390](ui-revamp/after/demand-390.png) | [demand-1280](ui-revamp/after/demand-1280.png) |
| Feedback | [feedback-390](ui-revamp/after/feedback-390.png) | [feedback-1280](ui-revamp/after/feedback-1280.png) |
| Reports | [reports-390](ui-revamp/after/reports-390.png) | [reports-1280](ui-revamp/after/reports-1280.png) |
| AI Chat | [chat-390](ui-revamp/after/chat-390.png) | [chat-1280](ui-revamp/after/chat-1280.png) |
| Settings | [settings-390](ui-revamp/after/settings-390.png) | [settings-1280](ui-revamp/after/settings-1280.png) |

### Docker evidence

```bash
docker compose build                     # backend + frontend images Built
docker run --rm -v "$PWD/backend:/src" -w /src golang:1.22-alpine go test ./...
#   ok cmd/server, internal/auth, internal/llm, internal/store, internal/stt
docker run --rm -v "$PWD/frontend:/app" -w /app node:20-alpine sh -c "npm ci && npx tsc -b && npm test"
#   Test Files 58 passed (58) · Tests 732 passed (732)
docker run --rm -v "$PWD/frontend:/app" -w /app node:20-alpine sh -c "npm run format:check"
#   All matched files use Prettier code style!
docker compose up -d && docker compose ps   # both (healthy)
```

### Browser checks (Chromium)

| Check | Scope | Result |
|---|---|---|
| Horizontal overflow / clipped text | 9 routes × 13 viewports (320×568 … 1920×1080, plus 667×375 and 844×390) × en, bn, ta, ml (hi spot) × 100 / 150 / 200 % text; run as 9 parallel Playwright containers (197 s) | **0** after QA round 2's fixes (before Phase 6: 54, incl. Dashboard and Reports scrolling sideways and every bottom-bar label cut off) |
| Bottom-bar labels | 5 languages × 10 viewports × 3 text sizes, measured in fractional px (Range vs slot content box) | every label on one line, whole, one shared size; Tamil / Malayalam at 320 px sit at the 10 px floor |
| Keyboard focus vs the fixed bottom bar | every Tab stop on 8 routes, phones | never under the bar (QA round 2: 0 of 6,960 stops) |
| axe-core 4.10 (WCAG 2.1 A/AA, contrast included) | 9 routes × 360, 1280 × en, bn | **0 violations** |
| Keyboard: Tab through each page | same | every stop shows a focus outline |
| Tap targets on phones | 9 routes × 360 × en, bn | all ≥ 44 px; primary controls 52 px. (The skip link measures 4 px only while hidden; the Device checkbox sits inside its 52 px label row.) |
| Running animations after load | 9 routes × motion on / reduced | none (the waveform moves only while recording; Spinner/Skeleton only while loading) |
| `backdrop-filter` | source | none |
| Fonts downloaded (Dashboard → Khata → Reports) | en / bn / ta | 147 KB / 220 KB / 198 KB (budgets: 150 KB en, 250 KB bn). English includes Hind Siliguri 400 because the live feedback quote is Bangla. |

QA rounds: round 1 stopped before a verdict (interim findings fixed); round 2 FAIL with two majors (subpixel label ellipsis; Tamil header at 768 px / 200 %) and four minors, all fixed; round 3 PASS (two minors fixed: header alignment, loop-duration tokens); **round 4 PASS** (header: 300 states in 44 s on 10 containers; regression: 936 page loads in 112 s on 10 containers; axe 0; live actions pass). Remaining minors are listed under Phase 6 "Left for later" in `revamp-ui-plan.md` (removed; read it with `git show ebf2114:revamp-ui-plan.md`).

**Phase 6 verdict: PASS.**

Not covered: WebKit, Firefox, real phones, real screen readers, a throttled mid-range Android device (font bytes and the absence of blur / layout animation were checked instead).
