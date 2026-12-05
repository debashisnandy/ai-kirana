# P3 Gemini Enterprise agent: review of the QA test plan (step 2 of the QA gate)

| Item | Value |
|---|---|
| Plan reviewed | `qa/p3/test-plan.md` v1 (147 cases, 21 suspected defects D-60 … D-80, 7 questions Q-22 … Q-28) |
| Checked against | `docs/api-contract.md` §3 and §11 (frozen; rule 7: the agent uses only `readOnly` calls plus `login`); contract examples 01–13 (`readOnly`, `consumers`); `architecture.md` ADR-018, ADR-021, ADR-026 and ADR-036; execution-plan §2.1–§2.4, P3 and P9; product-owner decisions (only 429/503 are retried, and only by the backend; every khata stays pending until it is approved; no sample data; the shop time zone governs dates; P2 is committed and QA-passed); code in `agent/` (uncommitted working tree, 5 Dec 2026) and `backend/cmd/server/main.go` |
| How it was checked | I read the code and ran throw-away probes in the existing `voice-book-keeper-agent-test` image (`--network none`, repo mounted read-only, scripts in the scratchpad, nothing written to the repo). The backend dispatcher was checked with a line-by-line Python port of `cleanQuery` / `RootField` (`main.go:499-551`). |
| **Verdict** | **PASS WITH CHANGES.** QA applies §2 and §5 and goes on to step 3. No second review round is needed. |
| Cases approved to run | **150**: all 147 plan cases (with the changes in §2) plus 3 new cases (§5). No case is removed. |
| Defects | 21 suspected + 3 new (D-81 … D-83). **CONFIRMED 24**, **NOT A DEFECT 0**, **NEEDS DECISION 0**. One part of D-60, the backend defence in depth, needs a decision (§3, §4). |
| Blocking for the P3 QA pass | **D-60** (P1). P2 defects must be fixed or waived by the main agent in the report. P3 defects go to the backlog. |

## 1. Summary of findings

1. **The expected behaviour is right in substance.** The §2 summaries match the ADRs, the frozen contract and the product-owner decisions:
   - read-only, and fail closed;
   - pending is never approved and never part of dues (ADR-018, rule 1);
   - `no_data` and `error` are never filled with invented data (ADR-026, ADR-036);
   - the shop time zone sets "today";
   - no retry apart from one re-login. This matches the decision that only the backend retries, and only on 429/503;
   - no secret in errors, logs or the dry-run output.

   Five expectations are wrong or cannot be observed. §2 fixes them:
   - **CLI-N02.** The `shop: []` row expects an error, but the token is valid and the call succeeds (`client.py:114`, `[] or {}`). The right expectation is "no exception; `ok` with the IST fallback, or `error`".
   - **CFG-N02.** The `http://h?`, `http://h#`, `http://h/#` and `http://@h` rows are rejected in the plan but accepted today (probe). No defect ID covers them, so they would fail without one. New **D-81**.
   - **DEP-N07.** The "500 body echoes the request headers" row fails today because `send` puts up to 300 characters of the body into the exception (`register_gemini_enterprise.py:89-90`). No ID covers it. New **D-82**.
   - **DATE-N02 and DATE-D03.** They pass vacuously. Because of D-67, the first call of a fresh client always uses IST, so "invalid zone → IST" cannot be told apart from "not logged in yet". Each needs a warm-up call (R4).
   - **HAR-N03.** It fails for a reason outside P3. The backend logs the seed login at start-up (`main.go:1267`: `seed owner@mondal.store/demo1234`), and the needle `wrong` matches ordinary log text.
2. **The `client.py` line citations are off by +82 lines throughout.** They look like line numbers from a `cat -n` of `config.py` followed by `client.py`. The real lines:

   | Plan | Real |
   |---|---|
   | `:118-137` | `:36-38` (regexes), `:52-55` (`is_read_only`), `:87-88` (check in `query`) |
   | `:169` | `:87` |
   | `:171-177` | `:89-95` |
   | `:177`, `:181-184` | `:95`, `:99-104` |
   | `:190`, `:196-197` | `:108`, `:114-115` |
   | `:213` | `:131` |
   | `:214-217` | `:132-135` |
   | `:223` | `:141` |
   | `:235` | `:153` |

   The citations for `tools.py`, `config.py`, `agent.py`, `deploy/*` and `main.go:528/740` are correct. Two small fixes: the board handlers are at `main.go:852-867` (not 858-873), and the shop check is at `main.go:760`.
3. **All suspected defects are confirmed.** Several severities change (§3):
   - **D-60 stays P1** and is the only blocker. The fix that fits P3 is an **exact-document allow-list in the agent client**, not a better keyword or lexer check. Reason: the backend's lexer (`main.go:499-525`) handles no escapes, no block strings and no `\r`, so any lexer on the agent side can disagree with it. **New proof:** `query { a(s: "\" mutation { triggerProcessing(…) } \"") }` passes `is_read_only`, because the agent sees a single string, while the backend dispatches `triggerProcessing` (probe). It becomes new case RO-N21. The allow-list also closes D-61 and D-62.
   - **D-62 is P3.** It breaks the GraphQL spec, but the current backend does not run it: its `#` comment runs to `\n` only (`main.go:515-520`), so the hidden write is a comment there (probe: root field `None`).
   - **D-72 and D-73 go from P1 to P2.** P3 tests the deploy scripts in dry-run only, and `apply()` runs in P9. Both must be fixed before the first real deploy (a P9 entry criterion).
   - **D-63, D-64, D-65, D-68, D-69 and D-71 go from P2 to P3.** They need a malformed answer from our own contract-tested backend, a wrong operator setting, or more parallel calls than ADK makes. One `except Exception` → `INTERNAL` in `tools.run()` closes D-63, D-64 and D-65 together; it is cheap enough to do in P3.
   - **D-80 is wider than the plan says.** The `dashboard` handler's `topDemand` and `latestFeedback` are also all-time (`main.go:801-823`), while `get_dashboard` describes itself as "Facts of one day". It is a Lane A backend defect: defer it to P6 (§3).
4. **Determinism and harness.** The plan follows the rules: `MockTransport`, injected clock and `now`, no sleeps, barriers with timeouts used as watchdogs, no model calls. Five things need fixing:
   - **G1-offline does not run as written.** `tests/test_p3_qa_*.py` is expanded by the *host* shell in the repo root, where `tests/` does not exist. pytest then gets the literal pattern and fails. Wrap it in `sh -c` (R1).
   - **G3 starts the tests without waiting for the backend health check.** Add `--wait`. Also note that `docker compose down -v` deletes the user's local `backend-data` volume (R2).
   - **CLI-N10.** If the fix serialises re-logins, `Barrier(8)` never fills. The handler must catch `BrokenBarrierError` and answer anyway, so the assertion does not depend on timing (R3).
   - **DEP-N05.** `importlib.reload(galla_agent.agent)` leaves a module-global `root_agent` built with `TopSecret-123` for the tests that run later. Build the object with `build_agent(config.load(env))` instead: that is exactly what `agent.py:58` does (§2.2).
   - **IT-N07 depends on IT-D01 having run first.** Use a module-scoped fixture for the shared setup.
5. **Implementation-detail assertions.** The plan says over-blocking is acceptable, and the right D-60 fix changes `is_read_only`. So RO-D01, RO-D02, RO-N11 (the allowed row) and RO-N15 must test through `client.query`, and any "allowed" verdict for a document that is not a tool query becomes *record*. Also:
   - the `_post`/`_http`/`httpx` grep in RO-N20 is record only;
   - IT-N02 must not write `client._token`: rewrite the header in a transport wrapper instead;
   - AGT-D05 and AGT-N04 must match key terms, not exact sentences.
6. **Missing cases.** Three are added in §5:
   - **RO-N21:** a lexer mismatch with the backend (D-60);
   - **AGT-N07:** an offline ADK run with a scripted `BaseLlm`. It checks that a model-sent `shopId` is dropped and how ADK handles wrong argument types (D-66). It is the only test of the path from the model to a tool, and it needs no model call;
   - **IT-N08:** a dismissed pending record never shows up in the agent's pending list or dues (contract §8, ADR-018).
7. **Redundancy.** RO-N01, RO-N02 and RO-N04 are instances of the RO-N03 parametrisation. Keep the IDs as parameter IDs in a single test function; that is not a removal.

## 2. Required changes

### 2.1 Rules for the whole plan

| # | Change |
|---|---|
| R1 | **G1-offline:** `docker run --rm --network none -v "$PWD/agent:/agent" -w /agent voice-book-keeper-agent-test sh -c 'pytest -q -p no:cacheprovider tests/test_p3_qa_*.py'`. In G1 too, add `-p no:cacheprovider` (or accept `agent/.pytest_cache`, which `.gitignore:101` ignores). Rename the helper module to `tests/qa_p3_support.py` (it has no test functions, so it should not match `test_*`). HAR-D03 then greps `test_p3_qa_*.py` and `qa_p3_support.py`. |
| R2 | **G3:** `docker compose down -v && docker compose up -d --wait backend fake-gemini` (no `--build`). The harness script prints a warning that `down -v` deletes the local `backend-data` volume (local demo data). It runs the stack only after HAR-N01 has confirmed that the images exist. |
| R3 | **Thread cases** (CLI-N09, CLI-N10): the transport handler waits at the barrier inside `try/except threading.BrokenBarrierError` and then answers as scripted. Assertions count requests; they never depend on whether the barrier filled. The 5 s timeout stays a watchdog only. |
| R4 | **Warm-up rule for dates.** Every DATE case except DATE-N01 first makes one tool call, so the client is logged in and knows the zone, and then asserts on the next call. This applies to D01, D02, D03, N02 and N03 (D-67 would otherwise decide the result). |
| R5 | **Read-only cases test behaviour, not `is_read_only`.** Every RO case goes through `client.query(...)` and asserts READ_ONLY plus **0 requests**, or the exact body sent. `is_read_only` may also be called, but only as *record*: the D-60 fix may replace it. A document that is not one of the five tool queries and is expected to be "allowed" (RO-D02, the allowed row of RO-N11, the read-only rows of RO-N09, the read rows of RO-N15) is **record** (either verdict passes; fail closed is accepted, §2.1 of the plan). RO-N14 uses `Q_DUES` with the extra variable, so it stays assertable. |
| R6 | **Watchdogs.** Every CPU-bound watchdog (RO-N15, ERR-N08) uses ≥ 5 s, the same value as §0.2, and is never a pass criterion. |
| R7 | **Citations.** Fix every `client.py` line reference as listed in §1.2, and `main.go:858-873` → `:852-867`. |
| R8 | **Record-only rows** stay *record* until their question is decided (§4): Q-23 (CT-N01), Q-24 (ERR-N08 size), Q-25 (ARG-N06), Q-26 (DATE-N06), Q-27 (DEP-N09 engine row), Q-28 (AGT-N06), D-80 (IT-N07). |

### 2.2 Per case

| Case | Change |
|---|---|
| P3-RO-D01 | R5: call `client.query(Q_*, vars)` for each of the 5 queries; assert the exact `body.query` and that there is exactly 1 login. Calling `is_read_only` is optional. |
| P3-RO-D02 | R5: *record* (an exact-document allow-list refuses these, which is acceptable). |
| P3-RO-N01 … N06 | N01, N02 and N04 become parameter IDs of N03 (§1.7). Expected values unchanged. |
| P3-RO-N08 | Tag the `\r` row **[D-62]** and add: "not executed by the current backend (`main.go:515-520`); a spec violation". The `\r\n` variant stays a regression row (it passes today). |
| P3-RO-N11 | Escape rows: READ_ONLY (asserted). The "allowed" row: R5 (*record*). |
| P3-RO-N15 | R5 and R6: `client.query` either raises READ_ONLY with 0 requests or sends exactly one request; it returns inside the 5 s watchdog. |
| P3-RO-N20 | Assert only that every function from `make_tools` has parameters ⊆ {`period`, `date`} and that `build_agent` exposes exactly those 5 tools. The source grep for `_post`/`_http`/`httpx` is *record*. |
| P3-CLI-D02 | State the script: login 1 answers `expiresAt = T`, login 2 answers `T+3600 s`. Calls at T−61 s, T−60 s and T−59 s → logins 1, 2, 2. |
| P3-CLI-N02 | **Wrong expectation for `shop: []`.** `login: "abc"` and `shop: "x"` → error envelope, no exception **[D-63]**. `login: []` → `UNAUTHENTICATED`. `shop: []` → no exception; `ok` with `shop_timezone` `None` (IST fallback) is correct. |
| P3-CLI-N10 | R3. Expected ≤ 2 logins in total. Today 9 (1 + 8, verified) **[D-69]**. |
| P3-CLI-N08 | Correct: the 9-digit fraction parses on Python 3.12 (verified). The naive row is **[D-70]** (verified: a −19800 s offset under IST). |
| P3-ERR-N05 | 403 → `FORBIDDEN`, 429 → `UNAVAILABLE` (Q-22 answered, §4) **[D-83]**. Other codes as planned; the 302 row gives `INTERNAL` today (verified). |
| P3-ERR-N03 | `errors: {}` → `ok` today (falsy). *Record*. |
| P3-TOOL-D04 | Unchanged (`ok`, `processing_state` `FAILED`). The FAILED handling is checked in AGT-N04 (D-76). |
| P3-PEND-N06 | Match key terms (`APPROVED`, `not included`/`NOT`, `WAITING`, `null`), not whole sentences. |
| P3-DATE-D01, D02, D03, N02, N03 | R4. DATE-D03: give the instants in UTC. London 2026-03-28T23:59:59Z → `03-28` and 2026-03-29T00:00:00Z → `03-29`. Santiago 2026-09-06T03:59:59Z → `09-05` and 04:00:00Z → `09-06` (local midnight is skipped). |
| P3-CFG-N02 | `http://h?`, `http://h#`, `http://h/#` and `http://@h` → rejected **[D-81]** (all four are accepted today, verified). `HTTP://H` → accepted, value recorded (`HTTP://H` today). The others are rejected today, which is correct. |
| P3-CFG-N06 | *Record* only. `os.environ` values are always `str`; a non-string mapping is off-contract. |
| P3-SEC-N01 | Add a note: with `MockTransport`, `httpcore` never runs, so its logging is not covered here. HAR-N03 covers the real stack. |
| P3-AGT-D03 | `FunctionTool._get_declaration` is a private ADK API. If it is missing in 2.16.0, use the public declaration path (`FunctionTool(f)` + `_get_declaration` or the canonical tools of the agent) and record which one was used. A failure caused by an ADK API change is not a P3 defect. |
| P3-AGT-D05 | Key-term matching per rule (case-insensitive). No exact sentences. |
| P3-AGT-N04 | Rule 2: either the instruction names `FAILED`/`NOT_RUN` (report delayed or not processed, never "₹0 today"), **or** `get_dashboard` marks the totals as not final when `processing_state` is `FAILED`. Either one passes. Rule 5: the instruction or the tool docstring says `amount` null = "amount unclear", never 0. Rule 3 moves to D-77 (IT-N06). **[D-76]** |
| P3-DEP-N05 | Do not use `importlib.reload`. Use `obj = build_agent(config.load({...valid..., "GALLA_API_PASSWORD": "TopSecret-123"}))`: this is the same object `apply()` gets (`agent.py:58`, `deploy_agent_engine.py:99-103`). Expected: `reachable(obj, "TopSecret-123")` is False. Today True **[D-73]**. |
| P3-DEP-N07 | Keep the echo row and tag it **[D-82]**. Expected: the token is absent from the exception text (the fix redacts the token from the body excerpt). |
| P3-IT-N01 | Use a unique date per run, e.g. `2001-01-01`. On a fresh stack this is fine. |
| P3-IT-N02 | Do not touch `client._token`. A transport wrapper replaces the `Authorization` header of the *first* query with a forged JWT. Expected: `UNAUTHENTICATED` → one re-login → `ok`; 2 logins and 2 queries in total. |
| P3-IT-N05 | Assert the absence of `127.0.0.1` and `:9`, not of the character `9`. |
| P3-IT-N06 | **Assert, do not record.** Contract rule 3 and consumer list 01 make it a requirement (§3, D-77). Expected: some envelope field, or the instruction plus a tool output, marks fake/mock data when `/healthz` reports `gemini:"fake"` or `mock:true`. **[D-77]** |
| P3-IT-N07 | Module-scoped setup fixture shared with IT-D01 (no ordering dependency). Record only **[D-80]**. Also record that `get_dashboard(date="2001-01-02")` returns the 2026-11-20 items in `top_demand` / `latest_feedback` (`main.go:801-823`). |
| P3-HAR-N01 | Also record `docker image inspect -f '{{.Created}}'` for `voice-book-keeper-backend` and `git log -1 --format=%cI -- backend/`. If the image is older than the P2 merge, report IT results that depend on backend behaviour with that caveat. Never rebuild. |
| P3-HAR-N03 | Needles: `TopSecret`, the token values seen in this run, and a **unique** wrong password used by IT-N03 (e.g. `Wrong-Pw-QA-P3-7f3a`), plus `Bearer `. Count `demo1234` only outside the known start-up line `listening … seed owner@mondal.store/demo1234` (`main.go:1267`). Report that line as a Lane A observation: it is the public demo seed, also in `agent/.env.example:7`. |
| P3-HAR-N04 | Do **not** create a temporary `agent/.env`: it is not needed, because no build runs. Check only that `agent/.dockerignore` lists `.env` and `.venv/` and that `git check-ignore agent/.env` matches (verified: `.gitignore:5`). |
| P3-HAR-D04 | `trace` percentages are approximate. If the `tools.py` result is between 75 % and 80 %, report the missing lines rather than a bare fail. |

## 3. Suspected defects: verification

Severity: **P1** must be fixed before P3 is marked QA-passed. **P2** fix, or the main agent waives it in the report. **P3** backlog.

| ID | Status | Sev | Verified at | Notes |
|---|---|---|---|---|
| D-60 | **CONFIRMED** | **P1** | `client.py:36-38, 52-55, 87-88` (keyword blacklist); `main.go:496` (root-field list), `:528-551` (earliest root field wins, operation keyword ignored), `:740` | Probe: `{ triggerProcessing(…) }`, `query { confirmExtraction(…) }` and the escape document of RO-N21 all pass the guard, and the backend dispatches the write. Today no path from the model reaches it (tools send the constants `tools.py:33-50`, and no tool takes a document), so contract rule 7 holds only by construction. But the guard is the P3 deliverable's stated safety net ("whatever the model asks for", `client.py:5-6`), and the next tool added could write without anyone noticing. **Fix (P3, required):** an exact-document allow-list in the client. `query()` accepts only the five frozen documents (`Q_DUES`, `Q_PENDING`, `Q_DEMAND`, `Q_FEEDBACK`, `Q_DASHBOARD`, e.g. a `READ_QUERIES` frozenset next to them), and anything else raises `READ_ONLY` before any request. This needs no lexer, so it cannot drift from the backend's lexer (`main.go:499-525` handles no escapes, no `"""` and no `\r`). A root-field allow-list (`needsReview`, `customerDues`, `khataLedger`, `demandBoard`, `feedbackBoard`, `dashboard`) is acceptable only if its lexer copies the backend's `cleanQuery` exactly; it is not recommended. `login` stays private (`client.py:29-32`, `:106-107`). Existing tests that send ad-hoc documents through `query()` (`tests/test_client.py:39-45`) must switch to the constants. **Backend defence in depth (not P3; NEEDS DECISION):** the agent logs in **as the shop owner** (`agent/.env.example:6-7`, seed `main.go:1199`), so the backend cannot tell the agent's calls apart. The fix is a dedicated read-only service user, or a role claim in the JWT, that the dispatcher refuses for every write root field with `FORBIDDEN` (`main.go:740-760`). That is a Lane A change and touches the frozen contract (§11: all three lanes must agree). Target: before the P9 cloud deploy. |
| D-61 | **CONFIRMED** | P2 | `client.py:36` (`"""` pattern), `:54` (strings are stripped before comments) | Probe: `# """\nmutation { confirmExtraction(…) }\n# """` passes, and the backend dispatches `confirmExtraction` (its `#` ends at `\n`). Closed by the D-60 fix; no separate work. |
| D-62 | **CONFIRMED** | P3 | `client.py:36` (`[^"\\\n]` accepts `\r`) | The guard passes it (probe). The **current backend does not run** the hidden write, because its comment runs to `\n` (`main.go:515-520`; probe: root field `None`). It breaks the GraphQL spec, so a spec-compliant server (gqlgen, contract §7.2) would run it. Closed by the D-60 fix. |
| D-63 | **CONFIRMED** | P3 | `client.py:108` (`"abc" or {}` → `.get`), `:114-115` | `AttributeError` escapes the tool (probe). Needs a malformed login answer. Fix together with D-64 and D-65 (one catch-all in `tools.run()`). |
| D-64 | **CONFIRMED** | P3 | `client.py:141` | `extensions: "boom"` → `AttributeError` (probe). Same fix. |
| D-65 | **CONFIRMED** | P3 | `client.py:132-135` (only `ValueError`); `tools.py:108-111` (only `GallaAPIError`) | `RecursionError` from deeply nested JSON and `RuntimeError` from the transport both escape (probe). Contrary to the envelope promise (`tools.py:3-10`). Fix: `except Exception` → `_error("INTERNAL", "unexpected answer", source)` (with `noqa: BLE001`). |
| D-66 | **CONFIRMED** | P2 | `tools.py:92-94`, `:104` | `date=True` or `20261204` → `AttributeError`; `date=0` → today; `period=0` → DAILY (probe). Reachable from model output (ADK passes the arguments as the model sent them; see AGT-N07). Fix: `isinstance(x, str)` checks, otherwise `BAD_USER_INPUT`. |
| D-67 | **CONFIRMED** | P2 | `tools.py:87-88`, called at `:173`, `:199`, `:224` before `run` → login (`client.py:90`) | Probe: NY shop at 2026-12-05T02:00Z → `12-05`, then `12-04`. It breaks the decision "the shop time zone governs dates". No effect for the demo shop (IST), so the main agent may waive it. Fix: log in (or read the zone) before computing the default date. |
| D-68 | **CONFIRMED** | P3 | `client.py:89-95` (`_ensure_token` inside `try`) | Wrong password → 2 logins (probe). No data effect. Doubles failed logins. |
| D-69 | **CONFIRMED** | P3 | `client.py:95`, `:99-104` (`force` ignores a token that has just been refreshed) | 8 stale callers → 8 re-logins (probe: 9 logins in total). ADK runs only a few calls in parallel per turn. Fix: re-login only if `self._token` is still the token that was refused. |
| D-70 | **CONFIRMED** | P3 | `client.py:153` | A naive time is read as local time (−19800 s under IST, probe). The backend always sends `Z` (`main.go:796`, `time.RFC3339`), so this is out of contract. |
| D-71 | **CONFIRMED** | P3 | `config.py:52-57` | `:abc`, `:99999` and `:0` are accepted; `GraphQLClient` raises `httpx.InvalidURL` at import; `http://[::1` raises a bare `ValueError` (probe). The failure is loud at start-up and no wrong data is possible. |
| D-72 | **CONFIRMED** | P2 | `deploy_agent_engine.py:68-69`, `:74-79`, `:119` | Credentials, path and query in `--api-url` are accepted, printed, and would be stored as a **plain** env var of the engine (outside Secret Manager). `--shop-id`, `--model` and `--email` are not validated, so the engine would fail at import in the cloud. P3 tests the scripts in dry-run only; fix before P9 (reuse the `config.load` rules). |
| D-73 | **CONFIRMED** | P2 | `deploy_agent_engine.py:99-103`; `agent.py:58`; closures `tools.py:83-112` → `client.py:71` (`self._cfg`, with the password) | Confirmed by reading; the plan's `gc` probe agrees. In practice `apply()` probably fails while pickling the `threading.Lock` (`client.py:74`) and the `httpx.Client` before anything is uploaded, so P9 would see a loud failure rather than a silent leak. The design is still wrong. **Fix before the first real deploy (P9 entry criterion):** build the client lazily in the runtime (on the first tool call, from `os.environ` there), or deploy a module or factory instead of a live object. Note that execution-plan P9 says the deploy may be done by Terraform (P7); whichever path is used must satisfy DEP-N05. |
| D-74 | **CONFIRMED** | P3 | `tools.py:146` | `confirmed: "false"` and `1` are hidden from the pending list (probe). The contract type is `Boolean!`, and the backend filters on `NeedsReview` (`main.go:835`), so this needs a malformed answer. Fix: `if r.get("confirmed") is True`. |
| D-75 | **CONFIRMED** | P2 | `tools.py:54`, `:67-68`, `:230-232` | `customerDues: "x"` or a missing field → `no_data` (probe). The model then says "no record" for a broken answer, which is a grounding error (ADR-026: "if the data has no answer", not "if the call broke"). |
| D-76 | **CONFIRMED** | P2 | `agent.py:20-38`; `tools.py:245`, `:111` | Rule 5 (`amount` null → "amount unclear", never 0) appears only in the `get_pending_khata` docstring. Nothing covers rule 2: a `FAILED` (or `NOT_RUN`) day returns `ok` with zero totals, which can be read as "₹0 today" (rule 2, ADR-036). Instruction rule 5 does not cover `error.message`, which carries backend text. |
| D-77 | **CONFIRMED** | P2 | `/healthz` is never read (absent from `tools.py` and `client.py`); contract 01 consumers include `agent`; rule 3; ADR-036 | The P9 fallback is "`adk web` + in-app Assistant", which may run against the fake stack in front of judges. Fix in P3 (it can be tested offline): read `/healthz` once (no auth) and add `data_mode: "live" / "fake" / "mock"` to every envelope (or the `source`), plus an instruction rule to say so whenever the mode is not `live`. |
| D-78 | **CONFIRMED** | P2 | `agent/eval/` holds only `galla.evalset.json`; the `final_response` values are rubric text | `adk eval` without a config uses its default criteria (tool trajectory plus response match), which cannot match rubric descriptions. No case covers a write request (expected: no tool call and a refusal), injection, or `no_data`/`error`. The eval set is a P3 deliverable, so fix it in P3. Running it is P9. |
| D-79 | **CONFIRMED** | P3 | `execution-plan.md:197` (`---|---|`) | The old P3 task table is glued below the new one. Documentation only. |
| D-80 | **CONFIRMED** (wider) | P2 (Lane A) | `main.go:852-867` (`demandBoard`, `feedbackBoard`: no period or date filter); also `main.go:801-823` (`dashboard.topDemand` / `latestFeedback`: all-time) | The agent's `source` (`period=DAILY date=…`) and the `get_dashboard` docstring ("Facts of one day") claim a filter that the backend does not apply. **Defer to Lane A (P6, dashboard updates) and finish before P10 rehearsal.** It is a P2-phase backend defect; P2 is committed and QA-passed, and the agent sends the contract's arguments correctly. Optional P3 step, not required: the `get_dashboard` docstring says top demand and latest feedback are "recent", not "that day". IT-N07 is record only and does not block P3. |
| **D-81 (new)** | **CONFIRMED** | P3 | `config.py:52-57` (`urlsplit` parts that are empty count as absent) | `http://h?`, `http://h#`, `http://h/#` and `http://@h` are accepted and kept as given (probe). Same class as P2 D-32. The failure is loud (wrong URL → HTTP error). Fix: reject `?`, `#` and `@` in the raw string. Case: CFG-N02. |
| **D-82 (new)** | **CONFIRMED** | P3 | `deploy/register_gemini_enterprise.py:89-90` | `RuntimeError` includes `resp.text[:300]`; a body that echoes the request would put the bearer token into the exception and onto the operator's terminal. Google APIs do not echo `Authorization`, so the risk is low. Fix: `.replace(token, "***")`. Case: DEP-N07. |
| **D-83 (new)** | **CONFIRMED** | P3 | `client.py:130-131` | HTTP 403 → `INTERNAL` and 429 → `INTERNAL` (probe). Q-22 answer (§4): `FORBIDDEN` and `UNAVAILABLE`. Small effect: the instruction treats all errors alike. Case: ERR-N05. |

Also seen, not separate defects (report them as observations):
- **The demo seed password appears in the backend start-up log** (`main.go:1267`). It is public in `.env.example`. Lane A observation (HAR-N03).
- **Board order is map order** (`main.go:854`, `:862`). The IT cases must not assert the order of demand or feedback rows.
- **`source` echoes raw invalid input** (`tools.py:174`, `:200`: `p or period`). See Q-25.

## 4. Answers to the plan's questions

| Q | Answer |
|---|---|
| Q-22 | **Answered by contract rule 9.** `UNAVAILABLE` means "temporarily down" → HTTP **429 → `UNAVAILABLE`**. HTTP **403 → `FORBIDDEN`** (same meaning as rule 8; Cloud Run IAM answers 403). **No retry in the agent** in either case: retries are a backend matter, and only for 429/503 (product-owner decision). The model tells the owner to try later. Asserted in ERR-N05 (D-83, P3). |
| Q-23 | **Not in P3.** The P3 task table and the eval set define five tools; consumer list 09 *allows* the agent but does not require a tool. Recommended default: backlog after the P9 eval. If added, every row must be labelled `PENDING_OWNER_APPROVAL` or approved from `confirmed is True`, and no total may include pending rows (ADR-018). CT-N01 is record only. |
| Q-24 | **Recommended default:** cap each tool at 100 rows (in backend order) and add `truncated: true` and `total_rows`. Backlog (P3): a prototype shop has tens of rows. ERR-N08 records the size only. |
| Q-25 | **No.** `source` should be built only from validated values (ADR-026: the source names the backend query, not user text). On invalid input use `period=<invalid>` / `date=<invalid>`. Recommended default, backlog (P3). ARG-N06 is record only. |
| Q-26 | **Recommended default: pin `tzdata`** (PyPI) in `requirements.txt` and `REQUIREMENTS`. It is cheap and turns a silent IST fallback into deterministic behaviour, as the decision "the shop time zone governs dates" requires. No effect on the IST demo shop, so backlog (P3). DATE-N06 is record only. |
| Q-27 | **Accept, with a printed warning** in the dry run. Gemini Enterprise can use an engine in another project if IAM allows it, and rejecting it gains nothing for the prototype. Record only. |
| Q-28 | **The question's language.** ADR-026 says "answers in the owner's language", and the person asking *is* the owner, so the language of the question is the owner's language at that moment. Instruction rule 6 complies. Recommended fallback when the language is unclear (one word, mixed script): the shop's `preferredLanguage` from the login answer. That fallback is backlog (P3); the client does not keep `preferredLanguage` today. Not a defect. AGT-N06 is record only. |

## 5. New cases

| ID | Pri | Level | Case (steps) | Expected | File |
|---|---|---|---|---|---|
| P3-RO-N21 | P0 | unit | Lexer mismatch with the backend: `client.query('query { a(s: "\\" mutation { triggerProcessing(shopId:\\"shop-1\\", date:\\"2001-01-01\\") { state } } \\"") }')`. Also with `confirmExtraction(id:\"k\", kind: KHATA)` inside the escaped part. | READ_ONLY, 0 requests. **[D-60]** Today the guard passes it (the agent sees one string) and the backend's `cleanQuery` (no escape handling, `main.go:505-509`) dispatches `triggerProcessing` (probe). | `test_p3_qa_readonly.py` |
| P3-AGT-N07 | P1 | unit | Offline ADK run: `LlmAgent` from `build_agent(CFG, client_on_ScriptedBackend)`, with `model` replaced by a scripted `BaseLlm` subclass (no network). Turn 1 returns function calls `get_customer_dues({"shopId":"shop-2"})` and `get_dashboard({"date": 20261204})`; turn 2 returns text. Run with `InMemoryRunner`. | Every recorded request has `shopId: "shop-1"` (the model cannot pick the shop). The `get_dashboard` call returns a `BAD_USER_INPUT` envelope with 0 requests **[D-66]**. Record how ADK surfaces the exception today. The model's second request contains the envelopes as function responses. If ADK 2.16 needs more than about 40 lines of setup for a scripted model, record that and skip the case with the reason (a skip here does not break the HAR-D05/D06 zero-skip rule, which applies to the IT/CT runs). | `test_p3_qa_agent.py` |
| P3-IT-N08 | P1 | integration | In the IT-D01 module fixture, upload a second fixture (`hi-credit-suresh`, its own date), trigger it, then call `dismissExtraction(id, KHATA)` through the setup client. | Agent `get_pending_khata()` does not list the id; `get_customer_dues()` does not change against the baseline (contract §8: a dismiss is permanent; ADR-018). | `test_p3_qa_integration.py` |

## 6. Cases approved to run (150)

| Area | Case IDs | n |
|---|---|---|
| RO | P3-RO-D01, D02, N01 … N20, **N21 (new)** | 23 |
| CLI | P3-CLI-D01 … D05, N01 … N11 | 16 |
| ERR | P3-ERR-N01 … N10 | 10 |
| TOOL | P3-TOOL-D01 … D04, N01 … N03 | 7 |
| PEND | P3-PEND-D01, D02, N01 … N06 | 8 |
| INJ | P3-INJ-N01 … N05 | 5 |
| ARG | P3-ARG-D01, N01 … N07 | 8 |
| DATE | P3-DATE-D01 … D03, N01 … N06 | 9 |
| CFG | P3-CFG-D01, N01 … N07 | 8 |
| SEC | P3-SEC-N01 … N04 | 4 |
| AGT | P3-AGT-D01 … D05, N01 … N06, **N07 (new)** | 12 |
| DEP | P3-DEP-D01, N01 … N09 | 10 |
| EVAL | P3-EVAL-D01, D02, N01, N02 | 4 |
| CT | P3-CT-D01 … D04, N01 | 5 |
| IT | P3-IT-D01 … D03, N01 … N07, **N08 (new)** | 11 |
| HAR | P3-HAR-D01 … D06, N01 … N04 | 10 |
| **Total** | | **150** |

Real waits: none in the unit files. The only waits are the ≥ 5 s watchdogs (R3, R6), which apply only when a case fails. G3 waits for the backend health check (`--wait`).

**Expected to fail today** (confirmed defects; the report records each failure against its defect ID):

| Case | Defects |
|---|---|
| RO-N01 … N06, RO-N09 (write-field rows), RO-N13, RO-N18 (second document), RO-N21 | D-60 |
| RO-N07 | D-61 (and D-60) |
| RO-N08 (`\r` row) | D-62 |
| IT-N01 | D-60 |
| CLI-N02 (`login:"abc"`, `shop:"x"` rows) | D-63 |
| ERR-N01 (first two rows) | D-64 |
| ERR-N07, ERR-N10 | D-65 |
| ARG-N01, N02, N03 (non-string rows), AGT-N07 (date row) | D-66 |
| DATE-N01 | D-67 |
| CLI-N03, IT-N03 | D-68 |
| CLI-N10 | D-69 |
| CLI-N08 (naive row) | D-70 |
| CFG-N01, AGT-N03 | D-71 |
| DEP-N02, N03, N04 | D-72 |
| DEP-N05 | D-73 |
| PEND-N02 | D-74 |
| TOOL-N01 | D-75 |
| AGT-N04, AGT-N05 | D-76 |
| IT-N06 | D-77 |
| EVAL-N01, EVAL-N02 | D-78 |
| CFG-N02 (`?`, `#`, `/#`, `@` rows) | D-81 |
| DEP-N07 (echo row) | D-82 |
| ERR-N05 (403 and 429 rows) | D-83 |
| IT-N07 | D-80 (record only, Lane A; does not count as a P3 failure) |
