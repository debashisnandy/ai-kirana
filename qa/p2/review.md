# P2 Backend pipeline: review of the QA test plan (step 2 of the QA gate)

| Item | Value |
|---|---|
| Plan reviewed | `qa/p2/test-plan.md` v1 (152 cases, 22 suspected defects D-26 … D-47, 9 questions Q-12 … Q-20) |
| Checked against | `docs/api-contract.md` §4.2, §8, §11.2 rules 1–9; `architecture.md` ADR-016, 018, 019, 020, 021, 036; execution-plan §2.1 and the P2 table; product-owner decisions (500 is permanent, every khata pending, no sample data, decision 5 shop timezone, decision 6 failed re-run keeps rows, express mode accepts any key, multi-fixture out of scope); code in `backend/` (uncommitted working tree, 5 Dec 2026) |
| **Verdict** | **PASS WITH CHANGES.** QA applies §2 and §5 and goes on to step 3 with no second review round. |
| Cases approved to run | **155**: all 152 plan cases (with the changes in §2) and 3 new cases (§5). No case is removed. One table row is removed (the direct-call variant of PIPE-N13). |
| Defects | 22 suspected + 1 new (D-48). **CONFIRMED 21**, **NEEDS DECISION 1** (D-36), **NOT A DEFECT 0**. One more row (D-46) is a testability finding and not a product bug. See §3. |
| Blocking for the P2 QA pass | D-26, D-29 and D-30 (severity P1). P2-severity defects must be fixed or waived by the main agent in the report. P3 defects go to the backlog. |

## 1. Summary of findings

1. **Expected behaviour is mostly right.** The §2 summaries match the ADRs and the frozen contract:
   - retry only on 429/503 and transport errors; 500 is permanent;
   - every khata is pending;
   - a failed run keeps earlier rows and transcript;
   - no sample data;
   - shop-local dates.

   Eight expectations are wrong or cannot be observed, and §2 fixes them. The most important:
   - **TOK-D01.** The cache boundary is off by one. At exactly t0+44 min the cache refetches (`token.go:124`, `now.Before(expires)` is false at equality).
   - **STT-N01.** Its last assertion cannot be observed. `EvidenceCheck` removes the leading `[B/shopkeeper] ` from the *excerpt* (`gemini_provider.go:89-90`, `:132`), so the excerpt is found inside A's line and is **kept**, as LLM-N07 itself says.
   - **PIPE-N02.** It runs "As N01", which uses a stub LLM, but three rows inject failures on the TextModel of the fake. With a stub LLM those injections are never reached and the rows pass for the wrong reason.
   - **CHAT-N05.** The customer-name row cannot trigger D-41. The context writes `customer="session:sess-999"` as one token (`shopdata.go:183`).
   - **CHAT-N01.** `citedSessionIds` comes from the provider's return value (`main.go:1021`, `:1031`). A capturing stub decides what is cited, so the row only tests the stub.
   - **HAR-N05.** Go's server sends **no** `Content-Length` on a 204 (verified with `net/http/httptest`). The expectation `Content-Length: 0` fails for the wrong reason.
2. **All 22 suspected defects were checked against the code.** 21 are confirmed; D-36 needs a decision. Two descriptions need corrections:
   - **D-29.** From the HTTP trigger there is no deadlock. The panic happens while `S.Mu` is held (`pipeline.go:88` → `:238`, or `:335` → `:336`), and the handler's deferred `S.Mu.Unlock()` (`main.go:737`) releases it. The visible effects are a dropped response and a job stuck `RUNNING`. In the nightly goroutine (`main.go:1181-1189`, no `recover`) the panic **ends the process**.
   - **D-47.** It is reachable only through a panic *inside a provider call*. In D-29 the panic happens while the lock is held, so D-29 stays recoverable over HTTP.
3. **New defect D-48 (found while checking TZ-D05 (c)).** In a time zone that skips local midnight, `time.Date(…, 0, 5, …)` resolves *backwards* to 23:05 of the previous day. Verified with `America/Santiago`, 2026-09-06: `NightlyRun` returns `at == now`, and the nightly loop then re-runs 2026-09-04 continuously for about an hour. 2026-09-05 is never processed.

   The plan's expectation for TZ-D05 (c) is correct and will fail. Severity is P3, because prototype shops use `Asia/Kolkata`, which has no DST.
4. **Determinism.** The plan follows the rules: `WithSleeper`, `blockingSTT`/`blockingLLM` channels, no `time.Sleep`. Three things still conflict with them:
   - **200 ms HTTP client timeouts** in PIPE-N16 and CHAT-N03 (c). These are real waits, and their timing depends on the scheduler under `-race`.
   - **Wall-clock pass criteria ("< 1 s")** in PIPE-N13, PIPE-N16 and CHAT-N03 (a). Replace them with "answers while the stub is still blocked" plus a watchdog (§2, rule R3).
   - **A recovered panic leaves `S.Mu` locked** in the PIPE-N13 direct-call variant, so the test hangs instead of failing. Remove that variant.
5. **Setup traps that would make a test pass or fail for the wrong reason:**
   - `prepareRun` skips chunks with an empty `Path` (`pipeline.go:152`). Seeded chunks without a path are never transcribed, and PIPE-D03, N12 and N13 would pass without testing anything.
   - Seeded khata rows must set `NeedsReview` to match `Confirmed`, or I3 fails because of the setup.
   - DUES rows must be dated on the queried date, so I1 holds under either answer to D-36.
6. **Missing cases.** Three are added in §5:
   - an end-to-end run in **express mode** (decision: any key). The client is tested (GEM-D03) and the fake is tested (FG-N13), but no app runs in express mode;
   - `confirmExtraction` after `dismissExtraction` (Q-18 has no case);
   - mutation input validation (`setDemandStatus` accepts any string, `main.go:996`; negative amounts in `updateKhataEntry` / `markKhataPaid`).
7. **Backlog mapping (P1 review §4) is complete.** All 82 IDs are mapped, area by area: CFG 11, GEM 15, FG 14, FX 7, CT 7, UP 2, PIPE 18, HZ 2, HAR/STK 6. The P1 notes are carried over:
   - FG-N22 runs under `-race` (now FG-N12);
   - only the `#fragment` row of CFG-N05 (now CFG-N02);
   - P1 PIPE-N10 `[P2]` (now PIPE-N01);
   - HAR-N02 and STK-N03 are merged (now HAR-N01);
   - the `AUDIO/WEBM` row (now UP-N01).
8. **Behaviour versus implementation.** Most cases assert behaviour. Three assert implementation details and are corrected in §2:
   - PIPE-N15 checks "runs of different shops are serialised by `procMu`";
   - PIPE-D07 checks the exact ID format `prefix-session-sha256[:6]`;
   - HAR-D03 greps `*_qa_test.go`, which also matches the P1 QA files.

## 2. Required changes

### 2.1 Rules for the whole plan

| # | Change |
|---|---|
| R1 | **File naming.** Every P2 QA Go file ends in `_p2_qa_test.go`. Rename `token_qa_test.go`, `stt_qa_test.go`, `shopdate_qa_test.go`, `dues_qa_test.go`, `chat_qa_test.go`, `pipeline_race_qa_test.go`, `fakegemini_concurrent_qa_test.go` and the others. HAR-D03 can then find exactly the P2 files, and P1 files stay untouched. Test functions are `TestQA_P2_<Area>_<Behaviour>`. |
| R2 | **No real timeouts.** PIPE-N16 and CHAT-N03 (c): instead of a 200 ms HTTP client timeout, send the request with a context that the test cancels when the stub signals "entered". Then assert the server-side state after the handler returns (`httptest.Server.Close()` waits for handlers, or use a "handler done" channel from the stub). |
| R3 | **No wall-clock pass criteria.** "Answers < 1 s" becomes: *the call completes while the blocking stub is still holding its release channel*, guarded by a 5 s `select` watchdog that fails the test. This applies to PIPE-N13, PIPE-N16 and CHAT-N03 (a). Keep `wall time < …` in GEM-N01 and PIPE-N07 only as a watchdog (≥ 5 s): the sleeper count is the real assertion. |
| R4 | **Seeded chunks** (`qaStubApp`) must have a non-empty `Path` to a real temp file (`t.TempDir()`). `prepareRun` skips chunks with `Path == ""` (`pipeline.go:152`). Each such case also asserts the number of transcribe calls, so a skipped chunk is noticed. |
| R5 | **Seeded khata** (DUES, CHAT): pending rows have `NeedsReview:true, Confirmed:false`; approved rows have `NeedsReview:false, Confirmed:true`. Every row has `CreatedAt` on the date passed to `dashboard(date)`. With this, I1 holds whether D-36 is decided as "all-time" or "per date". |
| R6 | **Expected failures must fail cleanly.** A case that fails because of a confirmed defect may not hang or kill the test binary. Use the HTTP path (net/http recovers handler panics). Never `recover` a panic from `Process` and then touch the store. |
| R7 | **G1-full** needs `docker compose --profile test build backend-test &&` in front of it as well: the test image COPYs the sources (`Dockerfile:15-17`). |
| R8 | **Q-15, D-36 and Q-20 are not decided yet** (§4). Their rows are "record", never pass/fail, until the product owner decides. |

### 2.2 Per case

| Case | Change |
|---|---|
| P2-GEM-N04 | HTTP-date rows: `Client.once` uses the real `time.Now()` (`gemini.go:273`), and HTTP dates have 1 s resolution. Use now+20 s → wait in **[15 s, 20 s]**. Keep `18446744074` → 30 s as the D-31 row; it fails today with 290.448384 ms (verified). The `99999999999` row passes: the wrapped value is still > 30 s. |
| P2-GEM-N12 | Q-13 is decided (§4). Row (a): assert `IsTemporary(err) == false`, exactly **1** token fetch, **0** HTTP calls and **0** sleeper calls. Do not just "record". |
| P2-GEM-N14 | Serve the 64 MiB + 1 body from a streaming reader (`io.MultiReader` of a JSON prefix + `io.LimitReader(repeatByte('a'), …)`), not from a 64 MiB slice in the test. It must finish within the 60 s budget under `-race`; if it does not, report it and skip it with `testing.Short()`. |
| P2-TOK-D01 | **Wrong boundary.** Calls at t0, at t0+44 min − 1 ns and at t0+44 min. Expected fetches: at t0 and at t0+44 min only. |
| P2-TOK-N04 | Expected for `expires_in` 0 and −5: **not cached** (each call fetches). Today 45 min are used (`token.go:135-137`): report it under D-30. The 30 s row already refetches today (lifetime − 1 min < 0). |
| P2-STT-N01 | Replace the last clause. Expected: `Text` has exactly 1 line when split on `\n`; it starts with `[A/customer] `; **no line of `Text` starts with `[B/`**. Do not assert anything about `EvidenceCheck` here: LLM-N07 covers it. U+0085: `oneLine` does not map it (`stt.go:177`), so it stays inside the line. Assert only the `\n` split and record whether U+0085 is present. |
| P2-LLM-N01 | Split the `\n` row: (i) two fragments taken from **two different lines** and joined by `\n` → dropped; (ii) one phrase from a single line with one space replaced by `\n` → **kept**, because `normSpace` turns `\n` into a space (`gemini_provider.go:132,157`). |
| P2-LLM-N06 | (c) Also assert that the sleeper saw exactly 1 wait (2 s). |
| P2-PIPE-D03 | R4. Also assert the number of transcribe calls (6). |
| P2-PIPE-D05 | Q-20 is accepted (§4). Assert that `transcripts(date)` returns 1 session with `transcript: ""` and `status: DONE`. |
| P2-PIPE-D07 | Assert ID **equality or inequality** only. Do not assert the format `prefix-session-sha256[:6]` (§2.6 of the plan): that is an implementation detail. Keep the `300` / `300.004` row as "record". |
| P2-PIPE-N02 | **Wrong setup.** The TextModel rows (`500`, `invalid_json`×2, `blocked`) run on plain `qaP2App` with the real `llm.Gemini` against the fake, which extracts the `hi-credit-suresh` fixture, so run 1 + confirm works. Only the "invalid feedback category" row uses a stub LLM. Each row asserts the fake request log: it must show that the injected failure was actually served. |
| P2-PIPE-N03 | Name the calls: `setDemandStatus(D1, "FULFILLED")`, `dismissExtraction(D2, DEMAND)`, `dismissExtraction(F1, FEEDBACK)`. A and C are CREDIT. F2 is re-created with the same ID; its `createdAt` may change (it is deleted and re-inserted, `pipeline.go:250-253, 279-287`). Exclude `createdAt` from the F2 comparison. |
| P2-PIPE-N05 / N04 | Add a note for the main agent. The D-26 fix must keep N04 passing. Match approved rows as a **multiset**: first the exact ID matches, then each remaining approved row with the same customer, type and amount absorbs at most **one** new record. |
| P2-PIPE-N12 | R3 and R4. The mechanism is confirmed: an upload appends the new chunk to the live session (`main.go:452-458`), then `storeRecords` / `failSession` mark every chunk of the session (`pipeline.go:289-295, 327-331`). |
| P2-PIPE-N13 | **Delete the direct-call variant.** After a recovered panic `S.Mu` is still locked, and the test hangs (R6). HTTP variant: the client gets a transport error or an empty response today (D-29). Expected: the call returns a job in state DONE or FAILED; then `processingStatus` is not `RUNNING`; `deleteSession` returned `true` while STT was blocked (R3). |
| P2-PIPE-N14 | `confirmExtraction` in parallel may run before any khata exists: `true` or `NOT_FOUND` are both accepted. Every other expectation stays. |
| P2-PIPE-N15 | Delete "Record that runs of different shops are serialised by `procMu`": that is an implementation detail. Keep only the isolation assertions. |
| P2-PIPE-N16 | R2, R3, R8. Expected (to assert): earlier records and transcript kept; no sample data; the next `needsReview` answers while the stub is still blocked or after the cancel (no lock held). Record only: the job state and whether a disconnect cancels the run (Q-15). |
| P2-TZ-D05 | (c) Make it precise. Loop with `now = at` from 2026-09-03 for 5 iterations. Assert: `at.After(now)` every time; dates 09-03, 09-04, 09-05, 09-06 each appear exactly once. Expected to fail today (D-48). |
| P2-TZ-N02 | The rows are verified against Debian tzdata: `asia/kolkata`, `IST`, `+05:30`, `" Asia/Kolkata"` → errors; `Asia/Calcutta` → valid. No change, apart from naming D-34 as the expected failure. |
| P2-DUES-* | R5. |
| P2-DUES-N05 | Split it. Assert that no dismissed rows are in `topDemand` / `latestFeedback` (D-35). Record only the date filter and the money totals (D-36, R8). |
| P2-DUES-N06 | P3. Note that the pipeline never creates two customers with the same name (`customerID` reuses the first exact match, `main.go:302-311`), so the map-order row needs seeded duplicates. Keep it. |
| P2-CHAT-N01 | The capturing stub must return `llm.CitedSessions(sysCtx)` as its cited list, as both real providers do (`gemini_provider.go:282`, `llm.go:205`). Otherwise `citedSessionIds` only reflects the stub. |
| P2-CHAT-N03 | R2 for (c), R3 for (a). |
| P2-CHAT-N05 | Replace the name row with customer `Ram session:sess-999` (a space before `session:`). Keep the evidence row. Both fail today (D-41). |
| P2-HZ-D01 | Add: no body, and `Content-Length` absent or `0`. |
| P2-HAR-D01 | Drop the 4th step (the full `backend-test` run): HAR-D03 runs it. Keep `CGO_ENABLED=1`, the Debian check, and `-race` in the image `CMD` (`docker inspect`). |
| P2-HAR-D03 | Replace the `**` glob (it needs `globstar`) with `grep -rn --include='*_p2_qa_test.go' 'time.Sleep(' backend` (R1). Expected: no match. |
| P2-HAR-N03 | Before each injected row, run one DONE run for that date. Otherwise "earlier records kept" is vacuous. Use a different date per row. |
| P2-HAR-N05 | **Wrong expectation.** `OPTIONS /healthz` → 204, empty body, and **no** `Content-Length` header (or `0`). Go omits it on 204 (verified). |

## 3. Suspected defects: verification

Severity: **P1** must be fixed before P2 is marked QA-passed. **P2** fix, or the main agent waives it in the report. **P3** backlog.

| ID | Status | Sev | Verified at | Notes |
|---|---|---|---|---|
| D-26 | **CONFIRMED** | **P1** (data loss) | `pipeline.go:240-244` deletes unconfirmed rows; `:258` skips when `approvedKhataExists`; `:302-310` matches on customer (EqualFold), type and amount only | The second genuine ₹100 credit disappears on any re-run after the first is approved, so the owner never reviews it. Fix: multiset matching (§2.2, PIPE-N05). |
| D-27 | **CONFIRMED** | P2 | `pipeline.go:241` keeps dismissed rows; `:257-258`: a new excerpt gives a new ID, and `approvedKhataExists` ignores dismissed rows (`:304`) | A rejected credit comes back as pending. The same happens to an approved row whose amount was edited (`main.go` `updateKhataEntry` keeps the old ID). No money effect, because the row is pending. |
| D-28 | **CONFIRMED** | P2 | `main.go:452-458` (an upload appends to the live session); `pipeline.go:289-295, 327-331`; `Total` comes from the snapshot (`:140`) | A new chunk is marked DONE without being transcribed, and `processedChunks > totalChunks`. The content is not lost: the next run re-transcribes every chunk of the session. |
| D-29 | **CONFIRMED** (description corrected, §1.2) | **P1** (crash) | `pipeline.go:238, 326, 336` (nil session); `main.go:1068-1078` (`deleteSession` does not take `procMu`); `main.go:1181-1189` (no `recover`) | Nightly run: the process exits. HTTP: the response is dropped and the job stays `RUNNING`. No deadlock (`main.go:737`). |
| D-30 | **CONFIRMED** | **P1** (Stage 2 blocker) | `main.go:1164-1165`: `Cached(FirstOf(...))`; `token.go:90-91` returns `TokenFunc`, which does not implement `expiringToken` (`:132`), so 45 min apply (`:129`); `expires_in ≤ 0` also gives 45 min (`:135`); a 401 never clears the cache | Not reached in the local or fake stack (static token), so it does not block demo flows. It blocks Cloud Run. |
| D-31 | **CONFIRMED** | P3 | `gemini.go:322-326`: `time.Duration(s)*time.Second` wraps → 290.448384 ms (verified) | Clamp `s` before multiplying. |
| D-32 | **CONFIRMED** | P3 | `config.go:124-131`: for `http://fake:8090?`, `RawQuery==""` with `ForceQuery` true; for `#`, `Fragment==""`; for `/?`, `Path=="/"` (verified); `gemini.go:180-189` | Every call goes to `/`, gets 404 and FAILED. The failure is loud, nothing leaks. Fix: reject `ForceQuery`, `RawFragment` and a trailing `#` / `?` in the raw string. |
| D-33 | **CONFIRMED** | P3 | `main.go:725-730`; `argStr` returns `""` for null, a missing variable or a number (`main.go:656-660, 677-682`) | `triggerProcessing(date:null)` processes today. Other `Date` arguments only return empty results (no 500). |
| D-34 | **CONFIRMED** | P2 | `main.go:1048-1063`: name, owner and language are written before `LoadLocation` is checked; the persist is deferred (`:738`) | A rejected request still changes the shop. |
| D-35 | **CONFIRMED** | P2 | `main.go:757-778`: no `!Dismissed` filter (and no date filter) | Contract §8 (line 588): "removes it from boards/totals permanently". `demandBoard` and `feedbackBoard` do filter. |
| D-36 | **NEEDS DECISION** | P2 | `shopdata.go:130-154`; `main.go:755, 786` | Contract §4.2 names the fields `…Today`, and the acceptance line 596 says "today's … consistent with the detail pages for the same date". The P2 task (D-17) made them all-time so they match dues. See Q-16. |
| D-37 | **CONFIRMED** | P2 | `main.go:905-917` sets `Confirmed` and not `NeedsReview=false`; `needsReview` lists it (`:786-790`); `DashboardTotals` does not count it (`shopdata.go:133`) | I3 breaks; the row is in the review list and in dues at the same time. |
| D-38 | **CONFIRMED** | P3 | `main.go:302-311` | Case-sensitive name match. Map order matters only with seeded duplicates. ADR-019 (owner picks among same-name customers) is out of P2 scope. |
| D-39 | **CONFIRMED** | P3 | `stt.go:115-128`, `gemini_provider.go:242-251` (decode target reused; verified: `language` survives); `null` / `{}` decode without error | ADR-021: "JSON matches the schema → one retry". With `responseSchema` set, Gemini rarely does this. Records that survive from a rejected answer still pass the evidence check and stay pending. |
| D-40 | **CONFIRMED** | P3 | `gemini_provider.go:86-94` is applied to excerpts at `:132, 143, 149` | A `[unclear] ` prefix is removed, which hides the uncertainty from the owner. The stored excerpt is still a transcript substring. |
| D-41 | **CONFIRMED** | P3 | `llm.go:185-197` scans the whole context; `%q` evidence keeps spaces, so `session:x` becomes its own token (`shopdata.go:183-194`); `main.go:1021, 1031` | Only IDs leak, and only if they were spoken. Fix: cite the `sessions` list from `BuildChatContext`. |
| D-42 | **CONFIRMED** | P3 | `gemini_provider.go:205` | `1,2,3` → 123 and `4,50` → 450. The row stays pending (rule 1), so this is low risk. |
| D-43 | **CONFIRMED** | P3 | `token.go:96-100`: `errors.Join(nil, nil)` is nil → `%!w(<nil>)` | Cosmetic: the error is still non-nil. |
| D-44 | **CONFIRMED** (pre-existing) | P2 | `main.go:1068-1078`: chunk rows deleted; files under `DATA_DIR/audio`, khata, demand and feedback are kept | Contract line 564: "deleteSession removes audio + transcript" (privacy). Not a P2 change. Report it and hand it to the phase that owns privacy. |
| D-45 | **CONFIRMED** | P3 | `main.go:38-44` (first match in map order), `:422-431` | Either answer is safe: the bytes are already stored as the seq-0 chunk. Fix: prefer the seq match (409). |
| D-46 | **CONFIRMED** (testability) | P3 | `main.go:728, 1186`; `pipeline.go:59, 89, 95` call `time.Now()` | Breaks execution-plan §2.1 ("`Clock`" is an injected dependency). |
| D-47 | **CONFIRMED** (report only) | P3 | `main.go:901-903, 1020-1022` | Only a panic inside `STT` / `LLM` (lock released) causes `unlock of unlocked mutex`. Not tested (R6). |
| **D-48 (new)** | **CONFIRMED** | P3 | `shopdata.go:45-52` | Where local midnight is skipped (`America/Santiago`, 2026-09-06), `time.Date(…,0,5,…)` gives 23:05 of the previous day. `NightlyRun` returns `at == now`, `main.go:1186-1188` spins re-processing 09-04, and 09-05 is never processed (verified). Fix: when the result is not after `n`, step forward by days and check that `at.Day()` is the target day. Case: TZ-D05 (c). |

Also seen, not separate defects (report them as observations):
- **UP-N03.** The stored extension is `.webm` for `audio/ogg` and `audio/mpeg` (`main.go:433-436`). The codec is stored and sent to STT, so it works.
- **Demand `count`.** It is always 1 (`pipeline.go:276`), so `topDemand` "by count" carries no information.

## 4. Answers to the plan's questions

| Q | Answer |
|---|---|
| Q-12 | **Decided: 500, 502 and 504 are permanent.** ADR-016 §2: "at most 2 extra tries, only for 429/503". The "Unknown → temporary" row of the ADR-016 table belongs to the Pub/Sub layer, not to the in-process retry. P1 QA tests depend on it. GEM-N03 asserts it. |
| Q-13 | **Decided for P2: not retried in-process.** The same ADR-016 rule applies. The session FAILS, earlier results are kept, and the next "Process now" or nightly run retries. GEM-N12 (a) asserts `IsTemporary == false`. Revisit for Stage 2 together with D-30. |
| Q-14 | **Confirmed.** ADR-021 "Amount is in the evidence → remove the amount, request review", and rule 5. Amount `null`, confidence ≤ 0.30, row pending; the owner enters the amount. |
| Q-15 | **Needs a product-owner decision.** Recommended default: the run should outlive the request (`context.WithoutCancel(r.Context())` plus a server-side timeout). A phone that locks mid-request should not fail the day. Until then, PIPE-N16 is record only (R8). |
| Q-16 | **Needs a product-owner decision (D-36).** Recommended default: the contract wins. `totalKhataGivenToday` / `totalRecoveredToday` count approved rows of `date`, and `openDuesCount` stays all-time. Under that answer, I1 holds only when all rows share one date: R5 makes the QA cases valid either way. |
| Q-17 | **List negative dues** in `customerDues` with their negative value. ADR-020 says a balance is the plain sum of approved credits minus payments, with no clamping. `openDuesCount` counts only due > 0 (already the code). DUES-N01 asserts this. |
| Q-18 | Contract §8 says a dismiss is **permanent**. Required: after a dismiss, `confirmExtraction` never brings the row back into dues, `needsReview`, boards or totals (true today). The return value is recorded; the preferred answer is `BAD_USER_INPUT`. New case DUES-N09 (§5). |
| Q-19 | **Accepted for the prototype.** `ErrTruncated` is permanent, the session is FAILED, earlier results are kept, and there is no sample data (rule 2). Report it as a known limitation for long days (splitting extraction per chunk is future work). |
| Q-20 | **Accepted** (decision 7). The empty DONE session with `transcript: ""` may appear in `transcripts`; clients show "no speech". PIPE-D05 asserts it. |

## 5. New cases

| ID | Pri | Case (steps) | Expected | Type | File |
|---|---|---|---|---|---|
| P2-PIPE-D08 | P1 | App wired the way `main` does in **express mode**: `config.Load` with `GEMINI_API_KEY=any-key`, `GEMINI_ENDPOINT=<fake>`, no project; fake with `RequireToken:"t"`. Upload `FIXTURE:hi-credit-suresh`, then trigger. | DONE; pending Suresh ₹300; the fake log shows the express path for both models (no `/projects/`); no request has `Authorization`; `/healthz` returns `mock:false, gemini:"fake"` (decision: any key is accepted). | integ | `backend/cmd/server/pipeline_p2_qa_test.go` |
| P2-DUES-N09 | P1 | Pending khata 300 → `dismissExtraction` → `confirmExtraction(KHATA)` → `markKhataPaid(100)` | After each step: the row is absent from `customerDues`, `needsReview` and the chat `khata_due` lines; totals unchanged; I1–I3 hold. Record the return values (Q-18). | integ | `backend/cmd/server/dues_p2_qa_test.go` |
| P2-GQL-N05 | P2 | `setDemandStatus(status:"BOGUS")`; `updateKhataEntry(amount:-5)`; `markKhataPaid(amount:-5)` | Expected: `BAD_USER_INPUT` and the row unchanged (schema enum, ADR-021 "record-service validates everything"). Record: today `setDemandStatus` stores any string (`main.go:996`). | integ | `backend/cmd/server/graphql_p2_qa_test.go` |

## 6. Cases approved to run (155)

| Area | Case IDs | n |
|---|---|---|
| GEM | P2-GEM-D01 … D04, N01 … N14 | 18 |
| TOK | P2-TOK-D01, D02, N01 … N07 | 9 |
| STT | P2-STT-D01, D02, N01 … N06 | 8 |
| LLM | P2-LLM-D01 … D03, N01 … N07 | 10 |
| CFG | P2-CFG-D01, D02, N01 … N06 | 8 |
| PIPE | P2-PIPE-D01 … D07, **D08 (new)**, N01 … N16 | 24 |
| TZ | P2-TZ-D01 … D06, N01, N02 | 8 |
| DUES | P2-DUES-D01 … D04, N01 … N08, **N09 (new)** | 13 |
| CHAT | P2-CHAT-D01, N01 … N06 | 7 |
| GQL / HZ / UP | P2-GQL-N01 … N04, **N05 (new)**, P2-HZ-D01, N01, P2-UP-N01 … N03 | 10 |
| FG | P2-FG-D01, N01 … N13 | 14 |
| FX | P2-FX-D01, N01 … N05 | 6 |
| CT | P2-CT-D01, N01 … N04 | 5 |
| HAR / REG | P2-HAR-D01 … D07, N01 … N07, P2-REG-01 | 15 |
| **Total** | | **155** |

⏱ real waits stay as planned: HAR-N01 and the `429` row of HAR-N03 (≈ 10 s each, stack only) and FG-N10 (20 ms). No new ⏱.

**Expected to fail today** (confirmed defects; the report records each failure against its defect ID):

| Case | Defects |
|---|---|
| GEM-N04 | D-31 row |
| TOK-N01, N04, N07 | D-30 |
| TOK-N05 | D-43 |
| STT-N03 (c), STT-N04, LLM-N05 | D-39 |
| LLM-N02 | D-42 rows |
| LLM-N03 | D-40 |
| CFG-N02 | D-32 rows |
| PIPE-N04 | D-27 |
| PIPE-N05 | D-26 |
| PIPE-N12 | D-28 |
| PIPE-N13 | D-29 |
| TZ-D05 (c) | D-48 |
| TZ-N02 | D-34 |
| DUES-N02 | D-37 |
| DUES-N05 | D-35 |
| DUES-N06 | D-38 |
| CHAT-N05 | D-41 |
| GQL-N02, GQL-N04 | D-33 |
| UP-N02 | D-45 |
| GQL-N05 | probably fails |
