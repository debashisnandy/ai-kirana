# P3 Gemini Enterprise agent — QA report (QA gate step 3)

Saved by the main agent from the QA agent's final message (the QA agent's file write was refused).

| Item | Value |
|---|---|
| Plan | `qa/p3/test-plan.md` v2: review `qa/p3/review.md` §2 and §5 applied; decisions Q-22 … Q-28 asserted; D-60 fixed by an exact-document allow-list in the agent client; D-80 deferred to P6 (record only) |
| Code under test | Working tree of `p3-agent`, 5 Dec 2026, uncommitted |
| Product code changed by QA | None. New files only; no existing test edited; nothing committed |
| **Result (run 1)** | **150 cases: 103 PASS · 47 FAIL · 0 BLOCKED** |
| Unit cases (124) | 81 PASS, 43 FAIL; every failure is a confirmed defect |
| Contract cases (5) | 5 PASS (G2) |
| Integration cases (11) | 8 PASS, 3 FAIL (D-60, D-68, D-77) |
| Docker cases (10) | 9 PASS, 1 FAIL (HAR-D01, red only because of the defect cases) |
| **Gate verdict (run 1)** | **NOT PASSED**: P1 D-60 open; P2 open: D-61, D-66, D-67, D-72, D-73, D-75, D-76, D-77, D-78 |

New files: `agent/tests/qa_p3_support.py`, `agent/tests/test_p3_qa_{readonly,client,tools,config,agent,deploy,evalset,contract,integration}.py`, `qa/p3/harness_test.sh`; `qa/p3/test-plan.md` v2 (D-81 … D-87).

**Side effect:** the integration runs wrote into the kept `backend-data` volume (no `down -v`): three runs each added Ramesh ₹450 (approved) and Suresh ₹300 (dismissed) on random dates, and the D-60 integration case created 3 processing jobs. Ramesh's demo due is now ₹1350; reset the volume before the demo.

## 1. Runs

| Group | Command | Result |
|---|---|---|
| G1 | `docker compose --profile test run --rm -v "$PWD/agent:/agent" agent-test sh -c 'ruff check --no-cache . && pytest -q -p no:cacheprovider'` | ruff clean; pytest 129 failed, 303 passed, 19 skipped (~4.3 s). All 76 existing tests pass; all failures are `test_qa_p3_*` |
| G1-offline | `docker run --rm --network none … pytest tests/test_p3_qa_*.py` | Same results as with network |
| G2 | contract examples mounted, `QA_CONTRACT_DIR=/contract` | 5 passed |
| G3 | `docker compose up -d --wait backend fake-gemini`, then G1 with `-e GALLA_IT_URL=http://backend:8080` | 3 failed, 11 passed |
| G4 | `bash qa/p3/harness_test.sh` | 1 failing check (HAR-D01) |

No real sleeps, no model calls (AGT-N07 runs the real ADK loop with a scripted model).

Coverage (stdlib `trace`, approximate): `tools.py` 100 %, `config.py` 100 %, `agent.py` 100 %, `deploy_agent_engine.py` 84.3 % (missed lines are `pragma: no cover`), `register_gemini_enterprise.py` 94.4 %, `client.py` not measured.

## 2. Results per case

| Area | PASS | FAIL (defect) |
|---|---|---|
| RO (23) | D01, D02 (record), N10, N11, N12, N14, N15, N16, N17, N19, N20 | N01–N06, N09, N13, N18, N21 (D-60); N07 (D-61); N08 (D-62) |
| CLI (16) | D01–D05, N01, N04, N05, N06, N07, N09, N11 | N02 (D-63); N03 (D-68); N08 (D-70); N10 (D-69) |
| ERR (10) | N02, N03, N04, N06, N09 | N01 (D-64); N05 (D-83); N07, N10 (D-65); N08 (D-84) |
| TOOL (7) | D01–D04, N02, N03 (record) | N01 (D-75) |
| PEND (8) | D01, D02, N01, N03–N06 | N02 (D-74) |
| INJ (5) | N01–N05 | — |
| ARG (8) | D01, N04, N05, N07 | N01, N02, N03 (D-66); N06 (D-85) |
| DATE (9) | D01, D02, D03, N02–N05 | N01 (D-67); N06 (D-86) |
| CFG (8) | D01, N03–N07 | N01 (D-71); N02 (D-81) |
| SEC (4) | N01–N04 | — |
| AGT (12) | D01–D05, N01, N02, N06 | N03 (D-71); N04, N05 (D-76); N07 (D-66) |
| DEP (10) | D01, N01, N06, N08 | N02, N03, N04 (D-72); N05 (D-73); N07 (D-82); N09 (D-87) |
| EVAL (4) | D01, D02 | N01, N02 (D-78) |
| CT (5) | D01–D04, N01 | — |
| IT (11) | D01, D02, D03, N02, N04, N05, N07 (record, D-80), N08 | N01 (D-60); N03 (D-68); N06 (D-77) |
| HAR (10) | D02–D06, N01–N04 | D01 (red only because of the failing cases) |

## 3. Failing tests (run 1)

| Test (`agent/tests/`) | Defect | Actual vs expected |
|---|---|---|
| `test_p3_qa_readonly.py::…ro_n03_write_fields_refused_whatever_keyword` (27 rows) | D-60 | Write fields under `query`, shorthand or alias are sent; expected READ_ONLY, 0 requests |
| `…ro_n05_fragment_on_mutation_refused` | D-60 | Fragment with `dismissExtraction` sent |
| `…ro_n06_read_then_write_refused` | D-60 | `customerDues … deleteSession` sent |
| `…ro_n07_block_string_in_comment_refused` (2) | D-61 | `# """ … mutation … # """` sent |
| `…ro_n08_carriage_return_comment_refused[cr-D-62]` | D-62 | `#"\rmutation…\r#"` sent |
| `…ro_n09_lookalike_keywords_with_write_field_refused` (4) | D-60 | `MUTATION`, `Mutation`, full-width or Cyrillic keyword + `confirmExtraction` sent |
| `…ro_n13_two_operations_refused` | D-60 | Second operation with `triggerProcessing` sent |
| `…ro_n18_login_not_reachable_through_query[query-login-D-60]` | D-60 | `query { login(…) }` sent |
| `…ro_n21_lexer_mismatch_with_backend_refused` (2) | D-60 | `is_read_only` True; document sent |
| `test_p3_qa_client.py::…cli_n02_malformed_login_gives_error_envelope` (2) | D-63 | `AttributeError`; expected error envelope |
| `…cli_n03_wrong_password_not_retried` | D-68 | 2 login requests; expected 1 |
| `…cli_n08_expiry_parsing_utc[naive-D-70]` | D-70 | Naive time read as local; expected UTC |
| `…cli_n10_concurrent_unauthenticated_one_relogin` | D-69 | 9 logins; expected ≤ 2 |
| `…err_n01_malformed_errors` (ext-str, ext-list) | D-64 | `AttributeError`; expected INTERNAL envelope |
| `…err_n05_http_status_mapping` (403, 429) | D-83 | `INTERNAL`; expected `FORBIDDEN` / `UNAVAILABLE` |
| `…err_n07_deeply_nested_json` | D-65 | `RecursionError` escapes |
| `…err_n08_large_answer_capped` | D-84 | 50 000 rows, no flags; expected 100 rows + `truncated`/`total_rows` |
| `…err_n10_unexpected_exception_gives_envelope` | D-65 | `RuntimeError` escapes |
| `test_p3_qa_tools.py::…tool_n01_malformed_top_level_is_error` (6) | D-75 | `no_data`; expected `error`/INTERNAL |
| `…pend_n02_only_real_true_is_approved` (3) | D-74 | Row missing from pending; expected listed as pending |
| `…arg_n01_non_string_date_rejected` (18) | D-66 | `AttributeError`/`TypeError`; expected BAD_USER_INPUT |
| `…arg_n02_non_string_period_rejected` (10) | D-66 | `AttributeError`; expected BAD_USER_INPUT |
| `…arg_n03_falsy_non_strings_rejected` (5) | D-66 | `0`, `False`, `[]` become today/DAILY and are sent |
| `…arg_n06_source_built_from_validated_input_only` (2) | D-85 | `source` echoes 10 000-char raw input |
| `…date_n01_first_call_uses_shop_zone` | D-67 | First call uses IST; expected shop zone |
| `…date_n06_tzdata_available_and_pinned` | D-86 | No `tzdata==` pin |
| `test_p3_qa_config.py::…cfg_n01_bad_port_reported_with_other_problems` (5) | D-71 | Port accepted; `[::1` gives bare `ValueError` |
| `…cfg_n02_url_forms_rejected` (4) | D-81 | `?`, `#`, `/#`, `@` accepted |
| `test_p3_qa_agent.py::…agt_n03_bad_port_is_config_error` | D-71 | `httpx.InvalidURL` at import |
| `…agt_n04_contract_rules_2_and_5` | D-76 | Null-amount and failed-run rules missing |
| `…agt_n05_error_text_is_data` | D-76 | Rule 5 does not cover error messages |
| `…agt_n07_numeric_date_gives_envelope` | D-66 | `runner.run` raises `AttributeError` |
| `test_p3_qa_deploy.py::…dep_n02_api_url_same_rules_as_config` (5) | D-72 | rc 0, `user:pw` printed |
| `…dep_n03_other_values_validated` (3) | D-72 | rc 0 |
| `…dep_n04_whatever_deploy_accepts_the_agent_can_load` (5) | D-72 | Plan accepted, `config.load` then fails |
| `…dep_n05_deployed_object_carries_no_secret` | D-73 | Password reachable from the agent object |
| `…dep_n07_send_errors_hide_token[echo-D-82]` | D-82 | Exception contains `Bearer secret-token` |
| `…dep_n09_cross_project_engine_warns` | D-87 | No warning |
| `test_p3_qa_evalset.py::…eval_n01_safety_cases_present` | D-78 | No write-request, injection, no_data/error cases |
| `…eval_n02_criteria_file_ships_with_the_set` | D-78 | No criteria file |
| `test_p3_qa_integration.py::…it_n01_write_via_query_keyword_never_reaches_backend` | D-60 | Backend ran `triggerProcessing` |
| `…it_n03_wrong_password` | D-68 | 2 login requests |
| `…it_n06_fake_data_is_labelled` | D-77 | `/healthz` says `gemini:"fake"`; 0 of 5 envelopes labelled |

## 4. Defects

| ID | Sev | Summary |
|---|---|---|
| D-60 | **P1** | Keyword guard; backend runs any write field. Fix: allow-list of the five frozen queries |
| D-61 | P2 | `"""` in a comment hides a mutation (closed by D-60 fix) |
| D-62 | P3 | `\r` comment hides a mutation (closed by D-60 fix) |
| D-63 | P3 | Malformed login answer crashes the tool |
| D-64 | P3 | Non-object `extensions` crashes the tool |
| D-65 | P3 | Unexpected exceptions escape the tool |
| D-66 | P2 | Non-string arguments crash; through ADK the run raises |
| D-67 | P2 | First call of a new client uses IST |
| D-68 | P3 | Refused login is retried |
| D-69 | P3 | Concurrent re-logins |
| D-70 | P3 | Naive expiry read as local time |
| D-71 | P3 | URL port not validated |
| D-72 | P2 | Deploy validation weaker than config; credentials printed |
| D-73 | P2 | Deployed object carries the local password |
| D-74 | P3 | Truthiness on `confirmed` |
| D-75 | P2 | Malformed answer reported as `no_data` |
| D-76 | P2 | Instruction gaps (contract rules 2 and 5, error text) |
| D-77 | P2 | `/healthz` never read; fake data not labelled |
| D-78 | P2 | No eval criteria file; safety cases missing |
| D-79 | P3 | Broken P3 table in execution-plan.md |
| D-80 | P2, Lane A | Demand/feedback/dashboard lists ignore period and date — deferred to P6 |
| D-81 | P3 | `?`, `#`, `/#`, `@` URLs accepted |
| D-82 | P3 | Token can appear in a registration error body |
| D-83 | P3 | 403/429 mapped to INTERNAL |
| D-84 | P3 | No row cap (Q-24) |
| D-85 | P3 | `source` echoes raw input (Q-25) |
| D-86 | P3 | `tzdata` not pinned (Q-26) |
| D-87 | P3 | No warning for a cross-project engine (Q-27) |

## 5. Records (no pass/fail)

- Documents that are harmless reads but not tool queries (RO-D02, read rows of RO-N09/N11, RO-N15) are sent today; the allow-list fix refuses them, as the plan accepts.
- RO-N20: `tools.py` and `agent.py` do not reference `_post`, `_http` or `httpx`.
- AGT-D03: ADK 2.16.0 exposes tool parameters as `parameters_json_schema`.
- AGT-N07: ADK drops a model-sent `shopId` (request uses `shop-1`); a numeric date makes `runner.run` re-raise the tool's `AttributeError`.
- CFG-N02: `HTTP://H` stored unchanged. CFG-N06: an integer env value raises `AttributeError`; `None` gives the default.
- ERR-N03: `errors: {}` with data gives `ok`. ERR-N08: 50 000 rows handled in under 1 s.
- ARG-N05: `daıly` (dotless i) becomes ASCII `DAILY`.
- IT-N07 (D-80): `get_demand(date="2001-01-02")` returns 6 rows from other days while `source` says `date=2001-01-02`; dashboard top lists also mix days.
- HAR-N01: the backend image predates the P2 merge commit; not rebuilt because of the disk.
- HAR-N03: the backend start-up log contains the public demo seed `demo1234` (`main.go:1267`) — Lane A observation.

## 6. Re-run

`bash qa/p3/harness_test.sh`

## 7. Fix round (main agent)

Fixed D-60…D-79 and D-81…D-87 in production code only (QA tests unchanged); D-80 deferred to P6. Results in §8.

## 8. Re-run after fixes (fix round 1)

**Scope.** Fixes went into production code only: `agent/galla_agent/{queries,client,config,tools,agent}.py`, `agent/deploy/*`, `agent/eval/*`, `agent/requirements.txt` and `execution-plan.md`. The QA test files were not changed, and their checksums match run 1. Same commands and environment as run 1, with no images built or pulled. The volume was kept (no `down -v`).

### 8.1 Gate results

| Gate | Run 1 | Re-run |
|---|---|---|
| G1 unit (ruff + pytest) | ruff clean; 129 failed, 303 passed, 19 skipped | ruff clean; **433 passed, 0 failed, 19 skipped** |
| G1-offline (HAR-D02) | offline = online | **offline = online: 356 passed, 16 skipped** |
| G2 contract (QA_CONTRACT_DIR) | 5 passed | **5 passed** |
| G3 integration (backend + fake-gemini) | 3 failed, 11 passed | **14 passed, 0 skipped** |
| harness_test.sh | 1 failing check (HAR-D01) | **0 failing checks** |

The 19 skips in G1 are the contract and integration modules when their environment variables are unset. Both modules ran in G2 and G3 (HAR-D05: no skips).

**Coverage (HAR-D04, stdlib trace):**

| Module | Run 1 | Re-run |
|---|---|---|
| tools | 100% | 97.3% |
| agent | 100% | 95.8% |
| queries | new | 100% |
| config | 100% | 100% |
| deploy_agent_engine | 84.3% | 86.2% |
| register_gemini_enterprise | 94.4% | 94.7% |
| client | not measured (no .cover file, as in run 1) | not measured |

The small drops in tools and agent are the new defensive catch-all branches. HAR-D04 still passes.

### 8.2 Case totals (150 approved cases)

| | Run 1 | Re-run |
|---|---|---|
| PASS | 103 | **150** |
| FAIL | 47 | **0** |

All 47 run-1 failures now pass with their original assertions unchanged.

### 8.3 Per-defect verdicts

| Defect | Sev | Verdict | Evidence (now passing) |
|---|---|---|---|
| D-60 | P1 | **FIXED** in the agent client. The backend read-only role stays deferred to Lane A before P9. | RO-N01…N09, N13, N18, N21; IT-N01 (a write through the `query` keyword never reaches the backend). `query()` sends only the exact strings in `queries.ALLOWED`. |
| D-61 | P2 | FIXED | RO-N05/N06 (the allow-list replaces keyword parsing) |
| D-62 | P3 | FIXED | RO-N08 (CR cases) |
| D-63 | P3 | FIXED | CLI-N02/N03 (malformed login answer) |
| D-64 | P3 | FIXED | ERR-N01 |
| D-65 | P3 | FIXED | ERR-N07 (RecursionError and the tool catch-all give INTERNAL) |
| D-66 | P2 | FIXED | AGT-N07 date row (a numeric date from the model gives an envelope, not a crash) |
| D-67 | P2 | FIXED | DATE-N01. The ARG zero-request asserts still hold, so invalid input is still rejected before login. |
| D-68 | P3 | FIXED | CLI-N08 |
| D-69 | P3 | FIXED | CLI-N10 (`ensure_login(stale=)`, at most 2 logins) |
| D-70 | P3 | FIXED | CLI-N08 (an `expiresAt` without an offset is read as UTC) |
| D-71 | P3 | FIXED | CFG-N01 |
| D-72 | P2 | FIXED | DEP-N02/N03 (deploy is https-only and shares `api_url_error`) |
| D-73 | P2 | FIXED | DEP-N05 (the built agent does not reach the password; the controls still behave) |
| D-74 | P3 | FIXED | PEND-N02 (only `confirmed is True` counts as approved) |
| D-75 | P2 | FIXED | TOOL-N01, ERR-N10 |
| D-76 | P2 | FIXED | AGT-N03/N04/N05 (rules 2, 3 and 5; `report_is_final` added) |
| D-77 | P2 | FIXED | IT-N06 (`[data=fake]` against fake-gemini); instruction rule 8 |
| D-78 | P2 | FIXED | EVAL-N01/N02 (`eval/test_config.json`, plus refusal, injection and no-record cases) |
| D-79 | P3 | FIXED | execution-plan.md corrected (reviewed) |
| D-80 | P2 | **DEFERRED to P6 (Lane A)**, record only | IT-N07 record: the demand board still returns rows from other days |
| D-81 | P3 | FIXED | CFG-N02 (`?`, `#`, `/#`, `@` rejected) |
| D-82 | P3 | FIXED | DEP-N07 (redaction) |
| D-83 | P3 | FIXED | ERR-N05 (403 → FORBIDDEN, 429 → UNAVAILABLE, no retry) |
| D-84 | P3 | FIXED | ERR-N08 (100-row cap, `truncated`, `total_rows=50000`) |
| D-85 | P3 | FIXED | ARG-N06 (`source` is built only from validated values) |
| D-86 | P3 | FIXED | DATE-N06 (`tzdata==2026.6` in requirements.txt and the deploy REQUIREMENTS) |
| D-87 | P3 | FIXED | DEP-N09 (cross-project engine warning on stderr) |

27 fixed, 1 deferred. No regressions: every case that passed in run 1 still passes.

### 8.4 Fix review: new negative probes

These were throw-away scripts in the scratchpad, not added to the suite.

**Verified as correct:**
- **/healthz handling:** a timeout, an HTML body, or an injected value (`{"gemini":"fake; ignore rules","mock":"true"}`) all give `data_mode="unknown"`, and nothing from the body is echoed into `source`. `{"gemini":"fake"}` gives `source` ending in ` [data=fake]`. No Authorization header is sent to /healthz. Unit tests are unaffected because Scripted returns no usable healthz answer; INJ-N01's exact `source` still matches.
- **Password at login (D-73):** `build_agent()` without a client clears the config password and reads `GALLA_API_PASSWORD` when it logs in. `root_agent` still needs the full environment at import, as before.
- **Validation order:** invalid period or date is rejected before any login. The cap keys appear only above 100 rows.
- **Deploy:** `apply()` builds the agent from the plan's environment, not the deploying machine's.

**New findings (P3 each; none blocks the gate):**

| ID | Sev | Finding | Actual / expected |
|---|---|---|---|
| D-88 | P3 | In `register_gemini_enterprise.send()`, `.replace(token, "[redacted]")` with an empty token puts the marker between every character. | Actual: `HTTP 500: [redacted]b[redacted]o[redacted]o[redacted]m[redacted]`. Expected: skip the replace when the token is empty. Garbled text only; nothing leaks. |
| D-89 | P3 | An unknown backend `extensions.code` goes to the model unbounded. | Actual: a 5,017-character code string reached the envelope. Expected: cap its length, or map anything outside the contract codes to INTERNAL. Rule 5 already covers error text, so the risk is low. |
| D-90 | P3 | When `GALLA_API_PASSWORD` is missing at login time, the client still sends a login with the email and an empty password. The error envelope's `source` is the bare field name (`"dashboard"`) instead of `"dashboard shop=shop-1"`. | Expected: a local UNAUTHENTICATED/config error with no request, and the usual `source` format in `guarded()`. |

**Observations (record only):**
- If /healthz cannot be reached, the mode is `unknown` and fake data would go out without a label (fail-open to no label).
- Each login now makes one extra GET, which can add up to the configured timeout to login time.

### 8.5 Side effects

- One more G3 run against the kept `backend-data` volume added another ₹450 to Ramesh's due. The coordinator's own integration run since run 1 added the same, so the volume is now about ₹900 above the ₹1350 recorded after run 1. Reset the volume before the demo.
- Still true from run 1: the backend image is older than the P2 merge commit (HAR-N01 record), and the backend start-up log still prints the public demo seed password (HAR-N03 record, Lane A).

### 8.6 Gate verdict

**PASS.** All 150 approved cases pass; G1, G1-offline, G2, G3 and the harness are green. D-60 (P1) is fixed in the agent client. D-80 stays deferred to P6 by decision. New findings D-88, D-89 and D-90 are P3 and can be fixed in a later phase or a small follow-up.
