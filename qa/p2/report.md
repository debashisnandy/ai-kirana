# P2 Backend pipeline — QA report (QA gate step 3)

Saved by the main agent from the QA agent's final message (the QA agent's file write was refused).

| Item | Value |
|---|---|
| Plan | `qa/p2/test-plan.md` v2: review §2 and §5 applied; Q-15 = a run is not cancelled on disconnect; Q-16 = the contract wins (…Today totals count only the queried date) |
| Code under test | Working tree of `p2-backend-pipeline`, 5 Dec 2026, uncommitted |
| Product code changed by QA | None. New files only; no existing test edited |
| **Result (run 1)** | **155 cases: 127 PASS · 28 FAIL · 0 BLOCKED** |
| Go cases (140) | 113 PASS, 27 FAIL; every failure is an expected defect |
| Docker cases (15) | 14 PASS, 1 FAIL (HAR-D07, intermittent, D-52) |
| **Gate verdict (run 1)** | **NOT PASSED**: P1 defects D-26, D-29, D-30 and D-49 are open |

## 1. Runs

| Group | Command | Result |
|---|---|---|
| G1 | `docker compose --profile test build backend-test && docker compose --profile test run --rm backend-test` | Exit 1; 27 failures, all `TestQA_P2_*` and all expected. All P1 and main-agent tests pass. No data race. About 27 s |
| G1, P2 tests only | `-run TestQA_P2` with `-race` | 12 s (budget < 60 s) |
| Host | `go test -race ./...` (Go 1.26) | Same 27 failures |
| Concurrency repeats | concurrency cases with `-count=10` | Deterministic |
| G2 run 1 | `bash qa/p2/harness_test.sh` | 3 FAIL: D07, N02, N04 |
| G2 run 2 | same, with `SKIP_REG=1` | All PASS |
| Stack only | `stack_test.sh` alone on fresh stacks, twice | All PASS |

Coverage, all tests (G1):

| Package | Coverage |
|---|---|
| `internal/gemini` | 98.3 % |
| `internal/stt` | 100 % |
| `internal/llm` | 88.8 % |
| `internal/config` | 100 % |
| `internal/fakegemini` | 98.2 % |
| `cmd/server` | 86.2 % |

The P2 exit gate (gemini, stt and llm each ≥ 80 %) is met.

## 2. Results per case

| Area | PASS | FAIL (defect) |
|---|---|---|
| GEM (18) | D01–D04, N01–N03, N05–N14 | N04 (D-31) |
| TOK (9) | D01, D02, N02, N03, N06 | N01, N04, N07 (D-30); N05 (D-43) |
| STT (8) | D01, D02, N01, N02, N05, N06 | N03, N04 (D-39) |
| LLM (10) | D01–D03, N01, N04, N06, N07 | N02 (D-42), N03 (D-40), N05 (D-39) |
| CFG (8) | D01, D02, N01, N03–N06 | N02 (D-32) |
| PIPE (24) | D01–D08, N01–N03, N06–N11, N14, N15 | N04 (D-27), N05 (D-26), N12 (D-28), N13 (D-29), N16 (D-49) |
| TZ (8) | D01–D04, D06, N01 | D05 (D-48), N02 (D-34) |
| DUES (13) | D01–D04, N01, N03, N04, N07–N09 | N02 (D-37), N05 (D-35, D-36), N06 (D-38) |
| CHAT (7) | D01, N01–N04, N06 | N05 (D-41) |
| GQL (5) | N01, N03 | N02, N04 (D-33); N05 (D-50) |
| HZ (2) | D01, N01 | — |
| UP (3) | N01 (record), N03 (record) | N02 (D-45) |
| FG (14) | D01, N02–N13 | N01 (D-51) |
| FX (6) | D01, N01–N05 | — |
| CT (5) | D01, N01, N02 (record), N03, N04 | — |
| HAR (14) | D01–D06, N01, N02\*, N03 (7 rows), N04\*, N05, N06, N07 | D07 (D-52, run 1) |
| REG (1) | 01: P1 harness and stack 12/12 PASS; no P1 Go test fails | — |

\* Failed once in harness run 1 (upload returned 500; data changed after a restart). Passed in run 2 and on two fresh stacks. Probably the same cause as D-52, not confirmed.

## 3. Failing tests (run 1)

| Test (`TestQA_P2_…`) | Defect | Actual vs expected |
|---|---|---|
| `GEM_N04_RetryAfter` | D-31 | Retry-After `18446744074` waits 290 ms, expected the 30 s cap |
| `TOK_N01_FirstOfKeepsMetadataLifetime` | D-30 | a token with `expires_in=300` is still served after 5 min, expected a refetch |
| `TOK_N04_ShortOrInvalidLifetime` | D-30 | `expires_in` 0 and −5 are cached, expected not cached |
| `TOK_N05_FirstOf` | D-43 | error text `gemini: no credentials: %!w(<nil>)`, expected a clean message |
| `TOK_N07_401DropsCachedToken` | D-30 | after a 401 the same cached token is sent again, expected a fresh token |
| `STT_N03_InvalidJSONRetry` | D-39 | language from the rejected first answer survives |
| `STT_N04_NonSchemaJSON` | D-39 | `{}` and `null` accepted after 1 call, expected `ErrInvalidJSON` after 2 |
| `LLM_N02_AmountInEvidence` | D-42 | `1,2,3` read as 123 and `4,50` as 450, expected amount null and confidence ≤ 0.30 |
| `LLM_N03_UnclearMarkerKept` | D-40 | `[unclear]` stripped from the excerpt, expected it kept |
| `LLM_N05_InvalidAnswers` | D-39 | khata from the rejected first answer survives; `null`/`{}` accepted |
| `CFG_N02_EndpointForms` | D-32 | `http://fake:8090?`, `…#`, `…/?` accepted |
| `PIPE_N04_RewordedOwnerRows` | D-27 | rejected credit returns as a new pending row |
| `PIPE_N05_SecondGenuineCredit` | D-26 | second genuine ₹100 credit deleted by the re-run |
| `PIPE_N12_UploadDuringRun` | D-28 | chunk uploaded during a run ends DONE/FAILED untranscribed; processed 2 > total 1 |
| `PIPE_N13_DeleteSessionDuringRun` | D-29 | handler panics (`pipeline.go:336`), job stays RUNNING |
| `PIPE_N16_ClientDisconnectDoesNotCancel` | D-49 | client disconnect cancels the run (job FAILED) |
| `TZ_D05_NightlyRunChains` | D-48 | America/Santiago: `at == now`; a date runs twice, others never |
| `TZ_N02_UpdateShopSettingsAtomic` | D-34 | invalid timezone rejected but other fields saved |
| `DUES_N02_MarkPaidPending` | D-37 | paid pending row stays in `needsReview` |
| `DUES_N05_DashboardBoardsAndDate` | D-35, D-36 | rejected rows on dashboard; totals all-time instead of the queried date |
| `DUES_N06_CustomerMatchDeterministic` | D-38 | same-name customer chosen by map order |
| `CHAT_N05_CitationsFromStructure` | D-41 | forged `session:` tokens from text are cited |
| `GQL_N02_MissingDate` | D-33 | missing/empty/null/numeric date runs a job for today |
| `GQL_N04_ReadQueriesBadDate` | D-33 | read queries accept `2026-13-45` |
| `GQL_N05_InvalidInputs` | D-50 | status `BOGUS`, amount −5, paid −5 stored |
| `UP_N02_ConflictDeterministic` | D-45 | duplicate-check answer is 409 only 8/50 times |
| `FG_N01_UnknownPaths` | D-51 | fake answers `/v1beta/…` with plain-text 404 |

## 4. Defects

| ID | Severity | Status | Test |
|---|---|---|---|
| D-26 | P1 | open | PIPE-N05 |
| D-27 | P2 | open | PIPE-N04 |
| D-28 | P2 | open | PIPE-N12 |
| D-29 | P1 | open | PIPE-N13 |
| D-30 | P1 | open | TOK-N01, N04, N07 |
| D-31 | P3 | open | GEM-N04 |
| D-32 | P3 | open | CFG-N02 |
| D-33 | P3 | open | GQL-N02, N04 |
| D-34 | P2 | open | TZ-N02 |
| D-35 | P2 | open | DUES-N05 |
| D-36 | P2 | open (decided: contract wins) | DUES-N05 |
| D-37 | P2 | open | DUES-N02 |
| D-38 | P3 | open | DUES-N06 |
| D-39 | P3 | open | STT-N03, N04, LLM-N05 |
| D-40 | P3 | open | LLM-N03 |
| D-41 | P3 | open | CHAT-N05 |
| D-42 | P3 | open | LLM-N02 |
| D-43 | P3 | open | TOK-N05 |
| D-45 | P3 | open | UP-N02 |
| D-48 | P3 | open | TZ-D05 |
| D-49 (new) | P1 | open: `main.go` passes `r.Context()` to `Process` | PIPE-N16 |
| D-50 (new) | P2 | open: no enum check in `setDemandStatus`, no sign check on amounts | GQL-N05 |
| D-51 (new) | P3 | open: fake answers non-`/v1/` paths with plain-text 404 (test tool only) | FG-N01 |
| D-52 (new) | P3 | tooling, intermittent: stale local image tag after compose build | HAR-D07 |

Not tested: D-44 (pre-P2), D-46 (no injectable clock), D-47 (report only).

## 5. Records (no pass/fail)

- U+0085 stays inside a line (STT-N01).
- Mixed-script digits `৪5০` prove 450.
- `PORT=00080` is kept as written and resolves to 80.
- A 24-byte Bengali `JWT_SECRET` is not flagged as weak.
- An edited approved credit gets 1 new pending row.
- 300 and 300.004 share an ID.
- Timezone `Local` gives 2026-12-04 instead of being treated as invalid.
- Negative dues are listed (Q-17); an overpaid due shows −100.
- `dismiss` → `confirm` → `markKhataPaid` all succeed, and the row stays out of every view (DUES-N09).
- `topDemand` shows rows from other dates.
- Codec matching is case-sensitive: `AUDIO/WEBM` returns 415.
- `audio/ogg` and `audio/mpeg` are stored as `.webm`.
- With two audio parts, the fake uses the last one.
- `GET /__admin/reset` and `GET /__admin/failures` return 405.
- `02-login` is an agent mutation (`readOnly:false`); CT-N03 treats it as the auth bootstrap and excludes it.

## 6. Re-run

```
cd backend && go test -race -count=1 -run TestQA_P2 ./...
docker compose --profile test build backend-test && docker compose --profile test run --rm backend-test
bash qa/p2/harness_test.sh
```

## 7. Fix round (main agent)

All 23 open defects were fixed in production code only; the QA tests are unchanged since step 3. See execution-plan.md P2 for the defect list.

## 8. Re-run after fixes (5 Dec 2026)

| Item | Value |
|---|---|
| Code under test | Working tree of `p2-backend-pipeline` after the P2 fix round (uncommitted) |
| QA files | Unchanged since step 3; they predate every fix, so no assertion was weakened |
| Product code changed by QA | None |
| **Result** | **155 cases: 155 PASS · 0 FAIL · 0 BLOCKED** (140 Go, 15 docker) |
| **Gate verdict** | **PASSED** |

### 8.1 Runs

| Group | Command | Result |
|---|---|---|
| G1 | `docker compose --profile test build backend-test && docker compose --profile test run --rm backend-test` | **Exit 0**; all 11 packages `ok` under `-race`; no data race |
| G1 inside the harness | build, then full run | Exit 0 in 28 s; P2 QA tests alone 13 s (budget < 60 s) |
| G2, run A | `bash qa/p2/harness_test.sh` | 3 FAIL (HAR-N02, N04, one N03 row): full Docker disk (§8.4) |
| G2, run B | same, after pruning the build cache | **0 failures**: HAR-D01…D07, N01…N07, REG-01 all PASS |
| REG-01 | P1 harness and stack | 12/12 PASS; no P1 or main-agent Go test fails |
| D-52 recheck | 3 × `docker compose build --no-cache backend fake-gemini` | Every round: backend entrypoint `["/app/server"]`, fake CMD `["fake-gemini"]`, distinct image IDs |

### 8.2 Coverage (G1, all tests)

| Package | Coverage |
|---|---|
| `internal/gemini` | 98.5 % |
| `internal/stt` | 100 % |
| `internal/llm` | 88.9 % |
| `internal/config` | 100 % |
| `internal/fakegemini` | 98.2 % |
| `internal/contract` | 91.1 % |
| `cmd/server` | 83.6 % |

### 8.3 Per-defect status

| Defect | Status | Verified by |
|---|---|---|
| D-26 | Fixed | PIPE-N05; probe: approved + genuine new same-amount credit → 1 approved + 1 pending, stable over 3 re-runs |
| D-27 | Fixed | PIPE-N04; probe: rejected + reworded copy + genuine new credit → exactly 1 pending |
| D-28 | Fixed | PIPE-N12 (both variants) |
| D-29 | Fixed | PIPE-N13 |
| D-30 | Fixed | TOK-N01, N04, N07 (TOK-D01, D02 still pass) |
| D-31 | Fixed | GEM-N04 |
| D-32 | Fixed | CFG-N02 |
| D-33 | Fixed | GQL-N02, N04; TZ-D06 and CT-N04 still pass |
| D-34 | Fixed | TZ-N02 |
| D-35 | Fixed | DUES-N05 |
| D-36 | Fixed | DUES-N05; Q-21 recorded below |
| D-37 | Fixed | DUES-N02; DUES-N09 still passes |
| D-38 | Fixed | DUES-N06 (200 fresh runs) |
| D-39 | Fixed | STT-N03, N04, LLM-N05 |
| D-40 | Fixed | LLM-N03; FX-N02 still passes |
| D-41 | Fixed | CHAT-N05; CHAT-N01 still correct |
| D-42 | Fixed | LLM-N02 |
| D-43 | Fixed | TOK-N05 |
| D-45 | Fixed | UP-N02 (50 fresh apps) |
| D-48 | Fixed | TZ-D05; probe of all 598 tzdata zones × 7 years: one run per date, no gap or repeat |
| D-49 | Fixed | PIPE-N16 |
| D-50 | Fixed | GQL-N05 |
| D-51 | Fixed | FG-N01 |
| D-52 | **Withdrawn, environment** | §8.4 |
| D-44, D-46, D-47 | Not tested (unchanged) | — |

### 8.4 Environment finding (formerly D-52)

The intermittent stack failures came from the Docker data disk (9.8 GB, 98 % used, 193 MB free): uploads returned `500 store chunk` and an image tag went stale. After `docker builder prune -f` (904 MB of rebuildable cache; no images, containers or volumes removed) the full harness passed and three no-cache builds tagged correctly. About 464 MB is free now; about 4.6 GB of unused images could be reclaimed. Recommendation: the harness should check for ≥ 1 GB free Docker disk before G2.

### 8.5 Records (no pass/fail)

- **Q-21 (open, product owner).** `markKhataPaid` stores no payment date, so `totalRecoveredToday` counts a payment on the credit's date: paying a 12-04 credit on 12-05 shows recovered 200 on `dashboard(12-04)` and 0 on `dashboard(12-05)`.
- Under per-date totals, Σ dues = given − recovered holds only when every row has the queried date (expected, review R5).

### 8.6 Remaining failures

None.
