# P1 Foundations: review of the QA test plan (step 2 of the QA gate)

| Item | Value |
|---|---|
| Plan reviewed | `qa/p1/test-plan.md` (169 cases) |
| Checked against | `docs/api-contract.md` §5 + §11, `architecture.md` ADR-016/018/021/036, execution-plan §2 / P1 / P2, main agent's decisions 1–8, code in `backend/` (working tree, 4 Dec 2026) |
| **Verdict** | **APPROVED WITH CHANGES.** QA applies the changes below and goes on to step 3 with no second review round. |
| P1 gate | **69 cases**: 63 kept from the plan and 6 new. Of the kept cases, 15 more plan IDs are merged into them. |
| P2 backlog | **82 cases**, plus 9 removed as duplicates or out of scope |
| ⏱ cases in the gate | 4 (FG-N13, GEM-N13, PIPE-N01, STK-N01), about 40 s in total. Do not add more. |

## 1. Summary of findings

1. **Scope.** About half of the plan tests the internals of `gemini`, `stt`, `llm` and `Process`. Execution-plan P2 lists these as its own unit tests, and P2 will refactor them (`Doer`, `TokenSource`, `collectChunks` …). They move to the P2 backlog. The P1 gate keeps:
   - the frozen-contract rules (§11.2 rules 1, 2, 4, 6, 8) tested as black boxes;
   - the fake/real-client compatibility;
   - config, fixtures, healthz and the harness;
   - the security and data-loss cases: shop isolation, an upload conflict that deletes audio, a key in errors or logs, and secrets in errors;
   - one `-race` case.
2. **The code has moved since the plan was written.** These are already in the working tree:
   - GraphQL shop check (`FORBIDDEN`), and a record-shop check on confirm, dismiss, markPaid, update, setDemandStatus and deleteSession;
   - upload `409 CHUNK_CONFLICT` for the same seq with different bytes;
   - upload rejects an empty `deviceId` and a bad `chunkSeq`;
   - endpoint path, query and credentials are rejected (in `config_test.go`);
   - `/healthz` has a new `gemini` field.

   QA keeps the contract-based expectations below and does not relax them to match the code. The `[DEFECT?]` tags are not required: the report decides pass or fail.
3. **Wrong or ambiguous expectations.** 14 of them are fixed in §2. The most important:
   - **HZ-N01.** It says the keys are exactly `status` and `mock`. That is now wrong (decision 2).
   - **FG-N03.** It expects `Bearer s ` with a trailing space to return 401. Go's server trims trailing whitespace from header values, so the result is 200. That is correct HTTP behaviour.
   - **FX-N09.** It deep-equals a nil slice with `[]` for `no-speech`. The test fails for the wrong reason.
   - **PIPE-N14.** The evidence check runs *before* validation. Invalid records whose excerpts are not in the transcript are dropped first, so the job ends DONE and the test passes or fails for the wrong reason.
   - **PIPE-N22.** It expects "dues are not doubled". Nothing is confirmed in that case, so dues are always empty and the check proves nothing.
   - **HAR-N01.** `docker compose up backend` with bad config loops forever because of `restart: unless-stopped`.
4. **Gaps.** The plan has no case for:
   - the `durationSec` validation required by contract §5.4;
   - a duplicate upload by the same checksum under a different seq (§5.3);
   - the new healthz field in the contract docs;
   - decision 8 (sample records only in Mock mode);
   - the compose "real Gemini" override;
   - secrets in container logs;
   - a credential in `GEMINI_ENDPOINT` echoed in the config error.

   These are added as 6 new cases in §5. Two of the gaps are new rows inside kept cases: the endpoint credential (a row in CFG-N12) and the extra mutations (rows in CT-N02).
5. **Runnability.**
   - Remove G1-cov. The coverage target is the P2 exit gate, and the command is malformed: it lists packages twice and runs `go tool cover` outside the container.
   - G1-pkg needs `docker compose --profile test build backend-test` first, because the test image COPYs the source at build time.
   - All other commands are valid.
   - The external-package rule (§0.3) is correct. `fakegemini` tests may stay internal: none of `gemini`, `stt`, `llm` or `config` imports `fakegemini`.

## 2. Required changes (P1-gate cases)

| Case ID | Change |
|---|---|
| Plan §1 G1-cov | Delete it. Coverage ≥ 80 % is the P2 exit gate. |
| Plan §1 G1-pkg | Prefix it with `docker compose --profile test build backend-test &&`. |
| Plan §0 / §1 | Add: the standard `backend-test` service runs `go test ./...` and therefore also runs every `TestQA_*`. The ⏱ cases and PIPE-N22 must also pass without `-race`, and the whole QA suite must add less than 60 s to `backend-test`. |
| Plan §0 | Add: use mid-day `startedAt` values with an explicit offset (for example `2026-12-01T10:00:00+05:30`), so the chunk date is not affected by the deferred timezone question (Q-8). |
| P1-CFG-D01 | Merge in CFG-D02's lookup spy: Load looks up exactly these 10 keys: `PORT`, `DATA_DIR`, `JWT_SECRET`, `GOOGLE_CLOUD_PROJECT`, `GEMINI_LOCATION`, `GEMINI_ENDPOINT`, `GEMINI_AUDIO_MODEL`, `GEMINI_TEXT_MODEL`, `GEMINI_API_KEY`, `GEMINI_STATIC_TOKEN`. |
| P1-CFG-N06 | Keep the expectations. Do not repeat the rows `fake:8090` and `ftp://x`, which `TestLoad_RejectsInvalidValues` already has. |
| P1-CFG-N12 | Add a row: `GOOGLE_CLOUD_PROJECT=p`, `GEMINI_ENDPOINT=http://u:sekret-pw@fake:8090`. The load fails **and** the error text does not contain `sekret-pw`. The error goes to `log.Fatalf`. Today the message quotes the endpoint with `%q`. |
| P1-CFG-N14 | Merge in CFG-N15, so one G3 test checks all three `.env.example` files. The demo values `demo1234` and `change-me` are allowed. Only the `AIza`, `ya29.` and `-----BEGIN` patterns fail the test. |
| P1-GEM-D01 | Merge in GEM-D02, so the capture server checks the path, query and headers together. Check the path only: the host cannot be observed when `Endpoint` is set. The regional host is P2. |
| P1-GEM-N03 | Merge in GEM-N04 (fake `empty` and `blocked` → `ErrEmpty`) and GEM-N17 (RequireToken mismatch → `StatusError{401}`) as table rows. For every row, assert **exactly 1 call** in the log. Do not re-test the `ErrEmpty` mapping, which `TestInject_EmptyAndBlockedGiveErrEmpty` already covers. |
| P1-GEM-N13 | ⏱ Keep. Assert that the final error after the 3 attempts does not contain `sekret-key`. Do not use a context deadline here: an early `ctx.Err()` would hide the leak. |
| P1-FG-N03 | Remove the row `Bearer s ` (trailing space). The Go server trims trailing whitespace from header values, so the request returns 200, which is correct. Keep `bearer s`, `Bearer  s` and project path + `?key=s` with no header: 401 for each. Merge in FG-N04 (`?key=` empty → 401) and FG-N05. FG-N05 is now decided by decision 3: express path + `?key=anything` → **200**. |
| P1-FG-N13 | ⏱ Keep it as the **only** retry-success case in the gate. GEM-N01 and PIPE-N03 move to P2. Also assert that a TextModel call made in the same test is not affected. |
| P1-FG-N19 | Define the oversized body as one JSON object whose closing `}` is past 64 KiB (for example a `"pad"` string of 70 000 bytes) → 400. Delete the `{"Mode":"503","Count":1}` row: it tests Go's case-insensitive JSON decoding, not the product. Do not repeat `count 0` and `delay` without `delayMs`, which `TestInject_RejectsInvalidFailures` already covers at the `Inject` level. Keep them at the HTTP level only if they cost nothing extra. |
| P1-FG-N23 | Keep the chat part (Bengali, English, no system text). The empty-extraction part repeats `TestExtract_UnknownTranscriptIsEmpty`: drop it. |
| P1-FX-N01 | Merge in FX-N02 (strict `DisallowUnknownFields` decode) in the same loop over `data/*.json`. |
| P1-FX-N09 | `Extract` returns nil slices for `no-speech`, and `Expected` has `[]`. Compare by length and element, or normalise nil to empty first. Do not use `reflect.DeepEqual` on the raw structs. The test is `package fixtures_test`. |
| P1-CT-D01 | Keep it. The new case **P1-CT-D07** (§5) covers the response fields of call 01. |
| P1-CT-D04 | Merge in PIPE-D01's assertions: 1 demand (Maggi), 1 feedback, session language `hi-IN`, and the fake log transcribe@AudioModel = 1 and extract@TextModel = 1. Assert dues through `customerDues` only. The dashboard totals are P2 (D-17). |
| P1-CT-D05 | Keep it. It also stands in for the removed PIPE-D04: the unclear khata is pending with `needsReview:true` and `confirmed:false`. |
| P1-CT-D06 | Keep it. It replaces PIPE-D06, a duplicate. |
| P1-CT-N01 | Expired token (d): `auth.Sign` always overwrites `Exp` with now + 7 days. Build the token by hand: base64url header and claims with a past `exp`, HMAC-SHA256 with the current `auth.Secret`. Restore `auth.Secret` with `t.Cleanup` when (c) changes it. |
| P1-CT-N02 | Make the expectations precise (decision 1). Seed shop-2, user-2 and device-2 directly in the store (`SeedDemo` seeds shop-1 only). Then: **(a)** every call that takes `shopId:"shop-1"` (04, 05, 06, 08, 09, 10, 11, 12, plus `updateShopSettings`, `registerDevice`, `sendChatMessage` and `chatHistory` with `shopId`) → `FORBIDDEN`. **(b)** Mutations by record ID on shop-1 records: 07, 13, `markKhataPaid`, `updateKhataEntry`, `setDemandStatus`, `deleteSession` → `NOT_FOUND` or `FORBIDDEN`. After each call, a snapshot of the shop-1 store (khata, demand, feedback, sessions, chunks, shop settings) is unchanged. **(c)** Positive control: user-2 calls `needsReview` and `customerDues` with no `shopId` and gets only shop-2 data, never shop-1 rows. |
| P1-CT-N03 | Spell out the expected results row by row: unknown ID → `NOT_FOUND`; `kind:"khata"`, `""`, `"LOAN"` → `BAD_USER_INPUT`; missing `id` with `kind:"KHATA"` → `BAD_USER_INPUT` or `NOT_FOUND`. In every row the store is unchanged. |
| P1-CT-N06 | With a valid token: `{oops`, an empty body, `{"query":"{ nope }"}` → HTTP 200, `errors[0].extensions.code == "BAD_USER_INPUT"`. Also add a row with no token: `{oops` → `UNAUTHENTICATED`. Neither row may return a 500 or an empty body. |
| P1-CT-N08 | Reduce it to the one code that the other cases do not reach: `UNAVAILABLE`. Inject **`500` count 1** on TextModel, not `503`×3, so the case is not ⏱. `sendChatMessage` → `UNAVAILABLE` with the §11.2 shape, and no chat message is stored. The other four codes are already proved by CT-N01, N02 and N03. |
| P1-UP-D01 | Also assert that the stored file is byte-identical to the upload and is at `DATA_DIR/audio/shop-1/<date>/<chunkId>.<ext>` (§5.3). |
| P1-UP-N01 | Missing or empty `checksum` → **400 `BAD_REQUEST` or 409 `CHECKSUM_MISMATCH`**. §5.4 says a missing field is a 400, so either code is accepted. Upper-case hex and the checksum of other bytes → 409. In every row: the status is not 2xx, no file is under `DATA_DIR/audio`, and the `chunks` query is empty. |
| P1-UP-N02 | Expected: the status is **not 200 or 201** (409 expected) with the §5.4 error shape. The original chunk row and its file bytes are unchanged, and the chunk count is unchanged. Note for the main agent: the code returns `CHUNK_CONFLICT`, which §5.4 does not list. Document it there. |
| P1-UP-N03 | Keep it: missing or empty `deviceId` → 400; `chunkSeq` = `abc`, `-1`, `""` → 400. Also assert that no device `""` is registered. |
| P1-UP-N04 | Send a **correct** checksum and a valid codec. The server checks the checksum before the shop, so a wrong checksum would hide the 403. Nothing is stored and `devices.last_seen_at` of device-2 is unchanged. |
| P1-UP-N05 | `audio/webm;codecs=opus` → 201; `audio/flac` → 415. `codec` missing or `""` → **400 or 415**: the field is required (§5.2), so either code is accepted. Move the `AUDIO/WEBM` row to P2. |
| P1-UP-N06 | Use exactly `10<<20` bytes for "10 MiB" (201) and `10<<20 + 1` (413 `TOO_LARGE`). A body over 11 MiB → 400 or 413 within 5 s. |
| P1-UP-N07 | Add a row with `startedAt` missing. Every row → 400 `BAD_REQUEST`. |
| P1-PIPE-D02 | No-speech gives an empty chunk, so the joined transcript has a blank line between the Suresh and unclear lines. Compare the **sequence of non-blank lines**: every Suresh line, then every unclear line. Assert 3 transcribe calls, `job.total = 3`, `processed = 3` and all chunks DONE. Do **not** assert the unclear record. The fake returns one fixture per prompt, and decision 4 puts multi-fixture extraction out of scope. |
| P1-PIPE-N01 | ⏱ Keep it. Add the "no sample data" assertion helper from PIPE-N08: no row has `customerName` ∈ {`Ramesh-da`, `Unknown customer`, `Murugan`}, and no transcript equals any `stt.Fixtures[i].Text`. Use the same helper in N02, N04 and N07. |
| P1-PIPE-N02 | Table: `500`, `400`, `empty`, `blocked` on AudioModel. Each gives 1 transcribe call, 0 extract calls, job and session FAILED, no records, and no chunk DONE. Move the `delay` row to P2. Merge in PIPE-N09: after the `400` row, reset the fake and re-trigger the date. The result is DONE with the expected records, so recovery is tested without ⏱. |
| P1-PIPE-N04 | Table on TextModel: `500`, `400`, `empty`, `blocked`, and `invalid_json` count 2 (merged from PIPE-N05). Remove `503`×3, which would be another ⏱. Expected: job and session FAILED, no khata, demand or feedback for the session, and no chunk DONE. Do **not** assert that the transcript is stored: what stays on a FAILED session is P2 (D-19). The `invalid_json` count 1 path repeats `TestInject_InvalidJSON_OneRetryThenFail`: drop it. |
| P1-PIPE-N07 | Also assert exactly 2 transcribe calls: the 3rd chunk is not sent after the failure. |
| P1-PIPE-N11 | "Extra inner spaces": assert that the record is **kept**. Do not assert the stored excerpt text, because whitespace normalisation of the stored excerpt is P2. Use `package llm_test`. |
| P1-PIPE-N14 | Use a **stub `llm.Provider`** (or a capture server that answers both transcribe and extract) whose invalid records carry an excerpt that **is** in the transcript. Otherwise the evidence check drops them before validation and the job ends DONE. Rows: khata `type:"LOAN"`; khata confidence 1.5; feedback `category:"FOOD"`; one valid and one invalid khata in the same answer. Every row → job FAILED and **zero** records for the session (no partial write). |
| P1-PIPE-N22 | Run under G2 (`-race`, `golang:1.22`). It must also pass in G1 without `-race` in under 5 s. Steps: the fake has `delay` 200 ms. In parallel: 2 × `triggerProcessing` for shop-1 / 2026-12-05 and 3 uploads (seq 0, 1, 2 of `FIXTURE:hi-credit-suresh` with different trailing bytes, so the checksums differ) for the same date. Expected: no race report and no panic; every upload returns 201; then a final sequential `triggerProcessing` → DONE; `needsReview` has **no duplicate khata IDs**, and Suresh appears at most once per session; all 3 chunks are listed by `chunks` and are DONE. Remove "dues are not doubled", because nothing is confirmed in this case. |
| P1-PIPE-N23 | Keep it (decision 1). Seed the shop-2 chunks through the store or a shop-2 token. Call `Process(ctx, "shop-2", date)` directly. Shop-1 chunks stay `RECEIVED`, and no shop-1 records are created. |
| P1-HZ-D01 | Add the `gemini` field to the table. Mock in either provider → `mock:true`, `gemini:"mock"`. Gemini in both → `mock:false`, `gemini` = `App.GeminiBackend`. |
| P1-HZ-D02 | Wire the app the way `main` does: `config.Load` → `gemini.New` → `stt.New` / `llm.New`, and `GeminiBackend: geminiBackend(cfg.Gemini)`. Rows: empty env → `mock:true`, `gemini:"mock"`. Project + endpoint + static token → `mock:false`, `gemini:"fake"`. This row absorbs HZ-N04 (decision 2). Project + static token with no endpoint → `mock:false`, `gemini:"google"`. Make no model call in any row. |
| P1-HZ-N01 | **Wrong expectation, replace it.** The keys are exactly `status`, `mock` and `gemini`. `gemini` ∈ {`fake`, `google`, `mock`}. The body contains no URL, token, project ID or model name. |
| P1-HAR-D02 | Merge in HAR-D01. Drop the `State.StartedAt` comparison: `depends_on: service_healthy` already enforces the order, and the timestamp check is flaky. Expected: `up -d --build --wait fake-gemini backend` succeeds, and both containers are `healthy` within 60 s. |
| P1-HAR-N01 | Replace the command with `docker compose run --rm --no-deps -e GEMINI_ENDPOINT=fake:8090 backend`. With `up`, `restart: unless-stopped` restarts the failing container forever. Expected: exit code ≠ 0, and the output contains `GEMINI_ENDPOINT`. |
| P1-STK-D01 | Expected backend body: `{"status":"ok","mock":false,"gemini":"fake"}`. Expected fake body: `{"status":"ok","fake":true}`. |
| P1-STK-D02 | Start with `POST /__admin/reset`, so the request-log counts are not polluted. Merge in STK-D03 as the second half of the same flow: dues `[]` before the confirm, then Suresh 300 after it. |
| P1-STK-N01 | Replace "`transcripts` for the date has no extraction rows" with: `triggerProcessing.state == "FAILED"`, and `needsReview`, `demandBoard(date)` and `feedbackBoard(date)` contain no record whose `sessionId` belongs to 2026-12-02. Do not assert anything about the transcript text. |

## 3. P1 gate: 69 cases

| Area | Case IDs | n |
|---|---|---|
| Config | P1-CFG-D01, P1-CFG-N01, P1-CFG-N06, P1-CFG-N12, P1-CFG-N14 | 5 |
| Gemini client ↔ fake | P1-GEM-D01, P1-GEM-N03, P1-GEM-N13 ⏱ | 3 |
| Fake Gemini | P1-FG-D01, P1-FG-N03, P1-FG-N06, P1-FG-N08, P1-FG-N13 ⏱, P1-FG-N14, P1-FG-N19, P1-FG-N21, P1-FG-N23 | 9 |
| Fixtures | P1-FX-N01, P1-FX-N04, P1-FX-N08, P1-FX-N09 | 4 |
| Contract | P1-CT-D01, P1-CT-D02, P1-CT-D04, P1-CT-D05, P1-CT-D06, **P1-CT-D07 (new)**, P1-CT-N01, P1-CT-N02, P1-CT-N03, P1-CT-N05, P1-CT-N06, P1-CT-N08 | 12 |
| Upload | P1-UP-D01, P1-UP-D02, **P1-UP-D03 (new)**, P1-UP-N01, P1-UP-N02, P1-UP-N03, P1-UP-N04, P1-UP-N05, P1-UP-N06, P1-UP-N07, **P1-UP-N10 (new)** | 11 |
| Pipeline (contract rules, black box) | P1-PIPE-D02, **P1-PIPE-D10 (new)**, P1-PIPE-N01 ⏱, P1-PIPE-N02, P1-PIPE-N04, P1-PIPE-N07, P1-PIPE-N11, P1-PIPE-N14, P1-PIPE-N22 (G2, `-race`), P1-PIPE-N23 | 10 |
| Healthz | P1-HZ-D01, P1-HZ-D02, P1-HZ-N01 | 3 |
| Harness | P1-HAR-D02, P1-HAR-D03, P1-HAR-D04, P1-HAR-D06, **P1-HAR-D08 (new)**, P1-HAR-N01, P1-HAR-N03, **P1-HAR-N06 (new)** | 8 |
| Stack | P1-STK-D01, P1-STK-D02, P1-STK-N01 ⏱, P1-STK-N02 | 4 |
| **Total** | | **69** |

**Merged into gate cases** (these IDs are not separate tests): CFG-D02 → CFG-D01; CFG-N15 → CFG-N14; GEM-D02 → GEM-D01; GEM-N04 and GEM-N17 → GEM-N03; FG-N04 and FG-N05 → FG-N03; FX-N02 → FX-N01; PIPE-D01 → CT-D04; PIPE-N05 → PIPE-N04; PIPE-N08 → the assertion helper in PIPE-N01, N02, N04 and N07; PIPE-N09 → PIPE-N02; PIPE-N24 → PIPE-D10; HAR-D01 → HAR-D02; STK-D03 → STK-D02.

**Removed** (duplicates or out of scope):

| Case | Reason |
|---|---|
| FG-D02 | Duplicates `TestTranscribe_MarkerSelectsFixture` |
| GEM-D04 | Duplicates `TestTranscribe_MarkerSelectsFixture` and the contract E2E with `RequireToken` |
| GEM-N10 | Duplicates `TestInject_DelayHonoursClientTimeout` |
| FG-N11 | Out of scope (decision 4) |
| HZ-N04 | Absorbed by HZ-D02 (decision 2) |
| HAR-N05 | Documentation only; G2 already uses `golang:1.22` |
| PIPE-D04, PIPE-D05, PIPE-D06 | Duplicate CT-D05, CT-D04 and CT-D06 |

## 4. P2 backlog: 82 cases

Implement these in P2, together with the P2 unit tests in execution-plan P2. QA keeps the IDs and the plan text, with these decisions applied.

| Area | Case IDs | Note |
|---|---|---|
| Config | P1-CFG-D03, N02, N03, N04, N05 (only the `#fragment` row; the path, query and credential rows repeat existing tests), N07, N08, N09, N10, N11, N13 | Validation hardening (D-13…D-16) |
| Gemini client | P1-GEM-D03, D05, N01, N02, N05, N06, N07, N08, N09, N11, N12, N14, N15, N16, N18 | P2 refactors `gemini` (`Doer`, `TokenSource`, injectable clock). The retry details, `Retry-After`, `finishReason`, the 5xx classification, byte truncation and key escaping go here. With an injectable clock the ⏱ cost disappears. |
| Fake Gemini | P1-FG-D03, N01, N02, N07, N09, N10, N12, N15, N16, N17, N18, N20, N22, N24 | FG-N22 runs under `-race` in P2 |
| Fixtures | P1-FX-D01, N03, N05, N06, N07, N10, N11 | N05 is amount-in-evidence (deferred). N06 largely repeats `TestUnclearAmount_HasNullAmountAndLowConfidence`. |
| Contract | P1-CT-D03, N04, N07, N09, N10, N11, N12 | N04: dashboard totals (D-17). N07: date validation (D-20). The foreign-shop part of N07 is already covered by CT-N02. |
| Upload | P1-UP-N08, N09 (and UP-N05's `AUDIO/WEBM` row) | N08 waits for the shop-timezone decision (decision 5) |
| Pipeline | P1-PIPE-D03, D07, D08, D09, N03, N06, N10, N12, N13, N15, N16, N17, N18, N19, N20, N21, N25, N26 | See the PIPE-N10 note below |
| Healthz | P1-HZ-N02, N03 | |
| Harness / stack | P1-HAR-D05, D07, N02, N04, P1-STK-N03, N04 | Merge HAR-N02 and STK-N03 into one case: fake stopped → FAILED (⏱) |

**P1-PIPE-N10, rewritten for P2 (decision 6), tagged `[P2]`.** Steps: run 1 DONE with 2 pending khata. The owner confirms 1. Run 2 fails (`400` on AudioModel, so no ⏱).

Expected:
- job FAILED;
- the confirmed khata is unchanged and dues are unchanged;
- **the unconfirmed pending khata from run 1 still exist, with the same IDs**;
- no new records.

This fails today, because `Process` deletes pending rows before the model call. QA may write the test now with `t.Skip("P2: decision 6")`.

## 5. New cases (all in the P1 gate)

| ID | Pri | Case (steps) | Expected | Type | File |
|---|---|---|---|---|---|
| P1-CT-D07 | P1 | Parity of call 01: parse row 01 of §11.1 and §11.2 rule 3 in `docs/api-contract.md`. Compare them with the response keys of `examples/01-healthz.json`. | The doc lists `status`, `mock` and `gemini`, and says that `gemini:"fake"` means the fake model. The example has the same three keys. Expected to fail now: the doc still says `{status, mock}`, so the main agent updates it. | unit (G3) | `backend/internal/contract/contract_parity_qa_test.go` |
| P1-UP-D03 | P0 | Upload `FIXTURE:hi-credit-suresh` as seq 0 → 201. Upload the **same bytes** with seq 1, same device and same date. | 200 `duplicate:true` with the **seq-0 `chunkId`** (§5.3 "or same checksum for that device/day"). One chunk row and one file. | integ | `backend/cmd/server/upload_qa_test.go` |
| P1-UP-N10 | P1 | Valid upload with `durationSec` missing, `0`, `-5` and `abc` | 400 `BAD_REQUEST` for each (§5.4 "`durationSec <= 0`"; §5.2 marks it required). Nothing is stored. Expected to fail now: the server ignores the parse error. | integ | same |
| P1-PIPE-D10 | P0 | (a) App wired to the fake (Gemini configured). `triggerProcessing` for a date with no chunks. (b) The same with `stt.Mock` / `llm.Mock`. | (a) Decisions 7 and 8: state DONE; **0** requests in the fake log; no khata, demand or feedback for the shop; no `mock-audio-*` file under `DataDir`. Do not assert `processed` or `total`. (b) Records may be created, and `/healthz` of that app returns `mock:true`, `gemini:"mock"`. Mock data is allowed only when it is labelled. | integ | `backend/cmd/server/pipeline_qa_test.go` |
| P1-HAR-D08 | P1 | `docker compose config --format json` with default env. Then `GEMINI_ENDPOINT= GEMINI_STATIC_TOKEN= GOOGLE_CLOUD_PROJECT=p docker compose config --format json`. | Default: backend `GEMINI_ENDPOINT=http://fake-gemini:8090` and `GEMINI_STATIC_TOKEN=local-fake-token`. Override: both are **empty strings**, as the compose header promises (the `${VAR-default}` form keeps an explicit empty value), and the project is `p`. | harness | `qa/p1/harness_test.sh` |
| P1-HAR-N06 | P0 | After the G4 stack run: `docker compose logs backend fake-gemini` | The logs do not contain `local-fake-token`, `change-me-dev-only`, `key=`, `Bearer ` or `Authorization`. Model errors from STK-N01 are logged without credentials. | harness | same |

## 6. Answers to the plan's questions (for the report)

| Q | Answer |
|---|---|
| Q-1 | In P1 scope (decision 1). |
| Q-2 | P2. If excerpts are truncated, truncate by rune. |
| Q-3, Q-4 | P2 |
| Q-5 | Decision 2: field `gemini` (`fake`, `google`, `mock`), with `mock` unchanged. |
| Q-6 | Any non-empty key is accepted (decision 3). |
| Q-7 | Out of scope (decision 4). |
| Q-8 | P2 (decision 5). |
| Q-9 | P2. The tagged case is in §4 (decision 6). |
| Q-10 | DONE with 0 processed is acceptable (decision 7). |
| Q-11 | Acceptable only when `mock:true` (decision 8). See PIPE-D10. |
