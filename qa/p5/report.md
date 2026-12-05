# P5 Infrastructure as code: QA report (QA gate step 3)

| Item | Value |
|---|---|
| Plan | `qa/p5/test-plan.md` v2 (189 cases), approved in `qa/p5/review.md` with conditions C-1 … C-4 (all applied, §8) |
| Code under test | Working tree of `p5-infra`, 5 Dec 2026, uncommitted (HEAD `70de317`) |
| Product code changed by QA | None. New files only; no existing test edited; nothing committed, pushed, stashed or checked out |
| Cloud | None. No credentials; no real plan/apply against Google Cloud, no `gcloud builds submit`, no `make cloud-up`. The real `gcloud projects describe` ran twice by mistake (read-only, stopped locally, see §7) |
| **Result (run 1)** | **189 cases: 142 PASS · 40 FAIL · 1 BLOCKED · 3 CLD · 3 RECORD** |
| TFT / TFT-D (repo files) | 181 runs in 24 files: 166 pass, 15 fail; every failing run is in a `qa_p5_defects_*` file |
| Harness (`qa/p5/harness_test.sh`) | 73 PASS, 31 FAIL, 1 DEFERRED-FAIL, 3 CLD, 6 RECORD rows; every FAIL is a planned defect |
| Stack (`qa/p5/stack_test.sh`) | 21 PASS, 2 FAIL (D-102, D-104), 1 RECORD |
| **Gate verdict (run 1)** | **NOT PASSED**: P1 open: D-95, D-96, D-108a. P2 open: D-91, D-92, D-93, D-99, D-101, D-103, D-115, D-117 (+ D-110 doc; D-106 CLD; D-118 new, suspected) |

New files:

- Repo tests: `deploy/terraform/{bootstrap,envs/demo,modules/*}/tests/qa_p5_<area>.tftest.hcl` (9 files) and `qa_p5_defects_<run>.tftest.hcl` (15 files, one run per file, see §6).
- `qa/p5/harness_test.sh`, `qa/p5/stack_test.sh`, `qa/p5/smoke_stub.py`, `qa/p5/deferred/qa_p5_leak_seed.tftest.hcl`.
- `qa/p5/fixtures/`:
  - `gen_tftest.py` generates the repo test files and runs `terraform fmt` on them.
  - `qa_p5_tools.py` has the subcommands scan, tfvars, cb-structure, cb-script, leak-docs, par-d02 and doc-record.
  - `collect_tft.py` runs each repo QA file and maps its runs to case ids.
  - `fake_python.sh` is the GE stub interpreter.
  - `tftest/probes/*.tf` are output-only probes for TFT-V.
  - `tftest/demo_v/*.tftest.hcl` and `tftest/demo_common.hcl.txt` are the demo test files and their shared prelude.
  - `tftest/corrupt/main.tf` is the AE-N12 helper module.

Scratch: `/tmp/claude-1000/s/365278159352/scratchpad/qa-p5` (`results.tsv`, `stk/stack-results.tsv`, `tft.tsv`, `final.json`, `out/*.log`, `trees/*`).

## 1. Runs

| Group | Command | Result |
|---|---|---|
| G1 | `make -C deploy check` (terraform 1.17.3, tflint 0.66.0, `TF_PLUGIN_CACHE_DIR`/`TFLINT_PLUGIN_DIR` in scratch) | Exit 2, `check: 6 check(s) failed`: the `test` step of bootstrap, envs/demo, agent_engine, cloud_run, iam, storage. fmt, 9× validate, tflint, `bash -n`, shellcheck and cloudbuild structure are all `ok`. Every failing run is a `qa_p5_defects_*` run (CHK-D01). artifact_registry 11, gemini_enterprise 26 and secrets 13 passed |
| G2 | `python3 qa/p5/fixtures/collect_tft.py $S/tft.tsv` | 181 runs in 24 files: 166 pass, 15 fail (all in defect files) |
| G3 | `bash qa/p5/harness_test.sh` (groups SAFE, STATIC, TFS, GE, DKR, CB, MK, LEAK, CHK; about 2 min) | Exit 1; 31 FAIL rows, all planned defects; CHK-D02 and the end-of-run manifest check are clean |
| G4 | `bash qa/p5/stack_test.sh` against the local stack (backend :8080 gemini=fake, frontend :5173) and `smoke_stub.py` | Exit 1; 2 FAIL (D-102, D-104); the `customerDues(shop-1)` snapshot is the same before, during and after |

Before every `terraform test` call, the harness runs the CHK-N07 scan on the test folder it is about to run (C-3). The harness unsets `BASH_ENV` (§7). It asserts that `terraform`, `gcloud` and `python3` resolve to the stubs, both in the harness shell and in a fresh `/bin/bash -c` (C-4).

## 2. Results per case

| Area | PASS | FAIL (defect) | Other |
|---|---|---|---|
| BOOT (8) | D01, D02, D03, N01, N02, N04 | N03 (D-112) | N05 CLD (D-109) |
| ENV (26) | D01–D11, N01–N08, N10, N11, N13, N14, N15 | N09 (D-97); N12 (D-113) | — |
| IAM (7) | D01, D02, N01, N04, N05 | N02, N03 (D-95) | — |
| AR (3) | D01, N01, N02 | — | — |
| STO (7) | D01, D02, D03, N01, N02, N04 | N03 (D-112) | — |
| SM (6) | D01, D02, D03, N01, N02, N03 | — | — |
| RUN (14) | D01–D05, N01, N02, N03, N05, N06 | N04, N07, N08 (D-114); N09 (D-117) | — |
| AE (17) | D01–D05, N01, N03, N04, N05, N07, N08, N11 | N02 (D-116); N06 (D-98); N09, N10, N12 (D-99) | AE-D04b record (D-118, new) |
| GE (12) | D01–D05, N01–N06 | N07 (D-101) | — |
| CB (12) | D01–D05, N01, N03, N06 | N02 (D-111); N04, N05, N07 (D-105) | — |
| MK (26) | D01–D08, N01, N05, N07, N08, N12, N15 | N02, N03 (D-91); N04 (D-91, D-115); N06 (D-94); N09 (D-92); N10, N11 (D-93); N13, N18 (D-115); N14 (D-103) | N16 CLD (D-107), N17 CLD (D-106) |
| SMK (22) | D01–D06, N01, N04–N15 | N02 (D-104); N03 (D-102) | N16 record |
| CHK (9) | D01, D02, N01–N05, N07 | — | N06 record |
| LEAK (8) | N01–N06 | N07a (D-108a) | N07b BLOCKED (D-108b, Lane A) |
| RES (9) | D01, D02, D03, N01 | D04, N02a, N02b, N04 (D-96); N03 (D-110) | — |
| PAR (2) | — | D01 (D-98); D02 (D-97) | — |
| DOC (1) | — | — | D01 record |

## 3. Failing tests (run 1)

### 3.1 Repo test files (`terraform test`)

| File (`deploy/terraform/…/tests/`) | Case | Defect | Actual vs expected |
|---|---|---|---|
| `bootstrap/…/qa_p5_defects_boot_n03_google_in_name` | BOOT-N03 | D-112 | `state_bucket = "galla-google-tfstate"` is accepted; expected a validation error (GCS refuses bucket names containing `google`) |
| `modules/storage/…/qa_p5_defects_sto_n03_google_in_name` | STO-N03 | D-112 | Same, for `bucket_name` |
| `envs/demo/…/qa_p5_defects_env_n09_{audio,text}_{1,2}` (4) | ENV-N09 | D-97 | `gemini_audio_model` / `gemini_text_model` = `a#b` or `Gemini-X` are accepted; expected refused at plan |
| `envs/demo/…/qa_p5_defects_env_n12_{app_id,location}_step2` (2) | ENV-N12 | D-113 | A bad `gemini_enterprise_app_id` or `gemini_enterprise_location` is accepted while `image_tag = ""`; expected refused regardless |
| `envs/demo/…/qa_p5_defects_res_n02b_error_{1,2,3}` (3) | RES-N02b | D-96 | `agent_engine_region` = `global`, `US-CENTRAL1` or `asia south1` is accepted; expected a variable validation error |
| `modules/agent_engine/…/qa_p5_defects_ae_n06_{1,2}` (2) | AE-N06 | D-98 | `GALLA_API_URL` `https://h:0` and `https://h:99999` are accepted |
| `modules/cloud_run/…/qa_p5_defects_run_n04_latest` | RUN-N04 | D-114 | Image `…:latest` is accepted |
| `modules/iam/…/qa_p5_defects_iam_n02_no_project_storage_read` | IAM-N02 | D-95 | Project-level `roles/storage.objectViewer` for `agent` and `build`, with no condition |

### 3.2 Harness and stack rows

| Case | Defect | Actual vs expected (repro: `bash qa/p5/harness_test.sh <GROUP>`) |
|---|---|---|
| IAM-N03 (TFS) | D-95 | Full demo apply: `module.iam` grants project-wide `roles/storage.objectViewer` to agent and build (the state bucket holds the secrets in state) |
| RES-N02a, N02b, N04 (TFS) | D-96 | `-verbose` plans with `region`/`gemini_location` = `us-central1` or `asia-south2`, `agent_engine_region = us-central1`, and bootstrap `region = us-central1` all exit 0 with **no** ADR-002 check warning. Expected a `check` block warning |
| RES-D04, RES-N03 (STATIC) | D-96, D-110 | README has no region rule, and does not call the GE `global` location an ADR-002 exception |
| AE-N09 (TFS) | D-99 | Fresh tree (no `.build/`), single apply of envs/demo: `Error: Invalid function argument … filebase64 … no file exists at ".build/galla-agent-source.tar.gz"` |
| AE-N10 (TFS) | D-99 | Stale `.build` archive: `filebase64 … function returned an inconsistent result` (Terraform read the stale file at plan and the fresh one at apply) |
| AE-N12 (TFS) | D-99 | Apply A, then the archive is replaced or deleted, then an apply with a new `agent_password`: run 3 fails (`inconsistent result` / `no file exists`). Realistic trigger: a password rotation defers the archive data source (module `depends_on = [module.secrets]`) |
| AE-N02 (TFS) | D-116 | With a symlink `galla_agent/leak.py -> ../.env`, the `.env` content (the needle) is packed into the archive |
| RUN-N07, RUN-N08 (TFS) | D-114 | `data_bucket = ""`, and the same key in both `env` and `secret_env`, pass plan |
| RUN-N09 (STATIC) | D-117 | `max_instance_count = 1` is in the revision template only; there is no service-level limit, and the README is silent on the rollout overlap |
| GE-N07 (STATIC) | D-101 | The register script only POSTs, with no lookup or patch: a retry or an engine replacement adds a second agent |
| PAR-D01 (DKR) | D-98 | Terraform accepts `https://h:0` and `https://h:99999`; `config.load` refuses them |
| PAR-D02 (STATIC) | D-97 | Models `a#b`, `Gemini-X` and `x y` are accepted by Terraform and refused by the backend |
| CB-N02 | D-111 | `.gcloudignore` (emulated in `$S/gci`) uploads `data/x`, `x.db`, `x.sqlite3`, `x.log`, `docker-compose.override.yml`, `docker-compose.local.yml`, `x.local` and `coverage/x` |
| CB-N04, N05, N07 | D-105 | `_TAG=Latest` / `LATEST` are accepted. `_TAG='x" ]] \|\| true; echo PWN; [[ "a'` prints `PWN` and exits 0. `_REGION` values `""`, `us central1` and `asia-south1;x` are not checked |
| LEAK-N07a (STATIC) | D-108a | `deploy/terraform/README.md:39` and `deploy/Makefile:3` say the agent's API login is "the seeded owner password" in the demo |
| MK-N02 | D-91 | `make guard-project PROJECT='x" ]] \|\| true; touch $S/inj; [[ "a'` exits 2, but the marker file **was created**: the payload ran before the guard failed |
| MK-N03 | D-91 | `REGION='asia-south1;touch …'` has no guard, and the stub `terraform init` was called. `make -n images 'REGION=us central1'` renders the region unquoted |
| MK-N04 | D-91, D-115 | `TAG`, `STATE_BUCKET` or `PYTHON` with `;touch …`, plus `TAG=`, `TAG='a b'` and `PYTHON='a b'`: no guard, and the stub `terraform` is reached every time (only the stub stopped the payload) |
| MK-N06 | D-94 | `make guard-password TF_VAR_agent_password=x` exits 0 |
| MK-N09 | D-92 | `AUTO_APPROVE=0` and `AUTO_APPROVE=false` render `-auto-approve`; `ALLOW_DIRTY=0` passes `guard-clean` |
| MK-N10 | D-93 | With a `date` shim, one `make -n cloud-up` shows two tags (`…-dirty-20261205000001` and `…02`) |
| MK-N11 | D-93 | `make deploy $P` in the dirty tree is not refused (the stub `terraform init` is reached), and `-n` renders a new `<commit>-dirty-<now>` tag. There is no record of the last built tag |
| MK-N13, MK-N18 | D-115 | Outside git, or with `TAG=`: renders `-var image_tag=` and `_TAG=,`, and a real run reaches `terraform`. An empty image_tag plans destruction of the services |
| MK-N14 (STATIC) | D-103 | `make smoke` passes no Terraform email or shop, and has no `guard-password` |
| SMK-N02 | D-104 | `API_URL=http://localhost:99999` or `:0` exits 1; expected 2 (usage error) |
| SMK-N03 | D-102 | Unreachable API prints `FAIL  api /healthz (HTTP 000000)`; expected `HTTP 000` |

## 4. Defects

| ID | Sev | Status | Where | Summary | Cases |
|---|---|---|---|---|---|
| D-91 | P2 | verified | `deploy/Makefile` | Make variables are pasted unquoted into recipes. `PROJECT` is validated inside that text, so a payload runs first. `REGION`, `STATE_BUCKET`, `TAG` and `PYTHON` are never validated | MK-N02, N03, N04 |
| D-92 | P2 | verified | Makefile | `AUTO_APPROVE` and `ALLOW_DIRTY` are true for any non-empty value | MK-N09 |
| D-93 | P2 | verified | Makefile | Recursive `TAG` with `$(shell date)` gives two tags per `cloud-up`, and `make deploy` alone deploys a tag that has no image | MK-N10, N11 |
| D-94 | P3 | verified | Makefile | A command-line `TF_VAR_agent_password` passes the guard | MK-N06 |
| **D-95** | **P1** | verified | `modules/iam` | Agent and build SAs have project-wide `storage.objectViewer`, which covers the data bucket and the state bucket (whose state contains the secrets). **P5 blocker** | IAM-N02, N03 |
| **D-96** | **P1** | verified | envs/demo, bootstrap, README | No ADR-002 warning outside `asia-south1`; `agent_engine_region` is unvalidated (`global` passes); the README is silent. **P5 blocker** | RES-D04, N02a, N02b, N04 |
| D-97 | P3 | verified | envs/demo vars | Gemini model ids are not validated | ENV-N09, PAR-D02 |
| D-98 | P3 | verified | `modules/agent_engine` | The URL rule accepts port 0 and ports above 65535 | AE-N06, PAR-D01 |
| D-99 | P2 | verified | agent_engine + envs/demo | `filebase64(output_path)` reads a missing or stale archive when the data source is deferred (fresh checkout, password rotation) | AE-N09, N10, N12 |
| D-100 | — | **not reproduced** | agent_engine | The archive is byte-identical across plans and after `touch` (AE-D03 PASS). Close it | AE-D03 |
| D-101 | P2 | static | gemini_enterprise + script | Registration is not idempotent | GE-N07 |
| D-102 | P3 | verified | `smoke.sh:62` | Prints `HTTP 000000` on a connection failure | SMK-N03 |
| D-103 | P2 | static | Makefile `smoke` | Default email and shop, no password guard: the cloud smoke passes with the auth checks skipped | MK-N14 |
| D-104 | P3 | verified | `smoke.sh:35` | Ports 0 and 99999 are accepted (exit 1, not 2) | SMK-N02 |
| D-105 | P3 | verified | `cloudbuild.yaml` | Substitutions are spliced into bash (the injection prints `PWN`); `Latest` passes; `_REGION` is not checked | CB-N04, N05, N07 |
| D-106 | P2 | CLD | storage + `cloud-down` | A non-empty bucket stops destroy half-way (`force_destroy = false`) | MK-N17 |
| D-107 | P3 | CLD | Makefile deploy | The URL warning always prints (the v2 `uri` is the hash form) | MK-N16 |
| **D-108a** | **P1** | verified | README:39, Makefile:3 | The docs tell the operator to reuse the seeded owner password as the cloud secret. **P5 blocker** | LEAK-N07a |
| D-108b | P1 | BLOCKED (Lane A, P7 entry) | backend seed | `demo1234` is accepted as `agent_password` until the seed comes from the environment | LEAK-N07b (deferred) |
| D-109 | P3 | CLD | bootstrap | Local state only (HTTP 409 on a second machine) | BOOT-N05 |
| D-110 | P2 (doc) | verified | README | The GE `global` location is not documented as an ADR-002 exception | RES-N03 |
| D-111 | P3 | verified | `.gcloudignore` | Misses git-ignored data and secret patterns | CB-N02 |
| D-112 | P3 | verified | bucket rules | Names containing `google` pass validation | BOOT-N03, STO-N03 |
| D-113 | P3 | verified | envs/demo | GE inputs are only validated once `image_tag` is set | ENV-N12 |
| D-114 | P3 | verified | `modules/cloud_run` | `:latest`, `data_bucket = ""` and duplicate env/secret keys are accepted | RUN-N04, N07, N08 |
| D-115 | P2 | verified | Makefile | An empty `TAG` (outside git, or `TAG=`) renders `-var image_tag=`, which plans destruction of the services, the engine and the registration | MK-N04, N13, N18 |
| D-116 | P3 | **verified** (was suspected) | agent_engine | A `*.py` symlink in `galla_agent/` packs its target (for example `.env`) | AE-N02 |
| D-117 | P2 | static (+CLD) | envs/demo, cloud_run | `max_instance_count = 1` applies per revision, so there are two writers on `store.json` during a rollout | RUN-N09 |
| **D-118** | P2 | **new**, suspected (runtime behaviour can't be checked offline) | `modules/agent_engine` `archive_file` | Every archive member has mode `0000`, because `content` blocks carry no mode. Unpacked by `tar` as a non-root user, `import galla_agent` fails with `PermissionError` (AE-D04b). It only works if Agent Engine extracts as root or ignores modes. Repro: `tar tvzf deploy/terraform/envs/demo/.build/galla-agent-source.tar.gz` shows `---------- 0/0`. Fix: use `source_dir`/`source_file` with `output_file_mode`, or set the modes explicitly | AE-D01 record, AE-D04b record |

## 5. Records (no pass/fail)

| Case | Record |
|---|---|
| DOC-D01 | 7 variable descriptions have no example: envs/demo `allow_data_loss` and `agent_password`; agent_engine `agent_dir`; cloud_run `public` and `deletion_protection`; gemini_enterprise `agent_dir`; secrets `agent_password`. 9 blocks have no comment directly above them (list in `$S/results.tsv`) |
| CHK-N06 | `check.sh` lints only `smoke.sh` and `check.sh`. Makefile recipe text is not linted, which is how D-91 got through |
| SMK-N16 | `SMOKE_PASSWORD=` exits 0 with the login checks skipped; the cloud side is MK-N14 / D-103 |
| MK-D02 (observation) | `TF_VARS` always passes `-var region=$(REGION)`, which overrides a `region` set in `terraform.tfvars` |
| MK-N12 (P3 row) | `images` and `deploy` do not depend on `guard-tools`; only `cloud-up` does |
| AE-D01 / AE-D04b | Archive member modes are `0000`, and a non-root extract plus import fails (D-118) |
| BOOT-N05, MK-N16, MK-N17 | CLD: they need the cloud (P7) |

## 6. Coverage notes and deviations from the plan

1. **Defect runs, one file per run.** A run that errors (including "Missing expected failure") makes `terraform test` skip every later run in the same file, even with `state_key`. So each defect run is in its own `qa_p5_defects_<run>.tftest.hcl` file (15 files) instead of one `qa_p5_defects_<area>` file per root. The naming prefix is unchanged, and CHK-D01 maps each failing file to a defect.
2. **TFT-V through probes.** A root test can't read child-module resources. So the scratch tree gets output-only `qa_probe.tf` files (`sensitive = true`) from `qa/p5/fixtures/tftest/probes/`, and the assertions read those outputs. The `-verbose` text is still used for LEAK-N01 and for the C-1 warning checks. No production file is changed.
3. **The scratch demo tree is seeded with the module's own archive.** It is a copy of the deterministic archive (AE-D03). A placeholder archive would break every apply because of D-99, which is the AE-N10 evidence.
4. **`make cloud-up` is never run, even with stubs.** For the cloud-up rows of MK-N01, N05 and N08, the harness runs its guard chain (`guard-project guard-password guard-clean guard-tools`). It also checks that the Makefile still declares exactly those prerequisites. `make -n cloud-up` is used for MK-D02, D08 and N10.
5. **The RES warning rows** run in the harness (TFT-S, one plan per row, `-verbose`), not in repo files. There is no check block to name in `expect_failures` today.
6. **RUN-N07 and RUN-N08** run in the harness as plan-must-fail cases (TFT-S), so a fix can use any mechanism (validation or precondition).
7. **Archive extraction in the harness** applies `chmod u+rwX` to the extracted copy used for the content checks, which D-118 makes necessary. AE-D04 runs as root (the image user), as P3 did. AE-D04b runs as a non-root user and is the D-118 record.
8. **One false alarm in an earlier run.** CHK-D02b once reported a repo change, because QA created `collect_tft.py` while the harness was running. It was not a product change, and the final run is clean.

## 7. Side effects

- **The real `gcloud` ran twice (now fixed in the harness).**
  - Cause: the sandbox's `BASH_ENV` file (`/etc/sandbox-persistent.sh`) puts the real `~/google-cloud-sdk/bin` first on `PATH` in every non-interactive bash. That includes make's `SHELL := /bin/bash`, so it went around the `gcloud` stub in MK-N15.
  - What ran: `gcloud projects describe galla-demo-123 --format=value(projectNumber)`, once in the harness and once in a debugging run. Each time it stopped locally with "You do not currently have an active account selected". There are no credentials, so nothing was sent and nothing was changed.
  - Terraform was not affected, because its stub always came first.
  - Fix: both scripts now `unset BASH_ENV ENV`, and the C-4 check also resolves the tools in a fresh `/bin/bash -c`.
  - **Recommendation:** every future stub-PATH harness must unset `BASH_ENV`.
- `terraform test` rewrote two existing, git-ignored archives with the same bytes: `deploy/terraform/envs/demo/.build/galla-agent-source.tar.gz` and `modules/agent_engine/.build/test-agent-source.tar.gz`.
  - No other file under `deploy/` or `agent/` changed (the CHK-D02 manifest is identical).
  - `deploy/.venv` was never created.
  - The test password (the needle) appears in no file under `deploy/` or `agent/` other than the QA test sources (LEAK-N02).
- Docker: only the existing images (`voice-book-keeper-backend:latest`, `voice-book-keeper-agent-test:latest`) were used, with `--rm` or create/cp/rm, `--network none` and no volumes. No builds, pulls or `down -v`.
- Local stack: read-only (healthz, login, `customerDues`). The `customerDues(shop-1)` hash was the same before, during and after (STK-SNAP). No shop data was written.
- Git: no commit, push, branch or stash change. The new files are listed at the top of this report.

## 8. Review conditions

| Condition | Applied | Evidence |
|---|---|---|
| **C-1**: "no warning" rows assert that the `-verbose` output has no check warning | **Yes** | The `warnrun`/`bw` helpers in `harness_test.sh` run each row with `-verbose` and set `W=1` when both `Check block assertion failed` and `ADR-002` appear. The no-warning rows require `W == 0`: `region = asia-south1`; `agent_engine_region` `""` and `asia-south1`; bootstrap `asia-south1`. RES-D01 also requires that neither string appears in the verbose wiring output. All these rows pass. The warning rows fail (D-96) |
| **C-2**: LEAK-N07a does not search for "demo seed", or only on password lines | **Yes** | In `qa_p5_tools.py` `leak_docs`, `seeded owner password`, `seeded owner` and `demo seed` count only on a line that also contains `password`. `demo1234` counts only outside the local-stack smoke example. Only README:39 and Makefile:3 are found |
| **C-3**: the CHK-N07 scan also covers `qa/p5/fixtures` and the scratch copies | **Yes** | SAFE scans `deploy/terraform`, `qa/p5/deferred` and `qa/p5/fixtures` (36 files, 229 runs; both negative controls caught). `tft()` scans each scratch `…/tests` folder before every `terraform test` and aborts on a finding. `collect_tft.py` scans the repo before it runs |
| **C-4**: a no-op `python3` stub in `$S/stubbin` | **Yes** | `$S/stubbin/{terraform,gcloud,python3}` each log to `calls.log` and exit 99. `safe_path_ok` asserts that all three resolve to the stubs in the harness shell and in a fresh bash. Because of the `BASH_ENV` finding (§7), the harness now also unsets `BASH_ENV` |

## 9. Gate verdict

**NOT PASSED (run 1).**

- **P1 blockers:** D-95 (project-wide storage read for agent and build), D-96 (no region rule or warning; `agent_engine_region` accepts `global`) and D-108a (docs reuse the seeded password).
- **P2, to fix or explicitly backlog:** D-91, D-92, D-93, D-99, D-101, D-103, D-115, D-117, and D-110 (doc).
- **New:** D-118. Fix it together with D-99, because both are in the same `archive_file` block.
- **Close:** D-100 (not reproduced).
- **Later:** D-108b stays BLOCKED as a P7 entry criterion (Lane A). D-106, D-107 and D-109 need the cloud (P7).

To re-run: `make -C deploy check`, `bash qa/p5/harness_test.sh`, `bash qa/p5/stack_test.sh` and `python3 qa/p5/fixtures/collect_tft.py <out.tsv>`. After a fix, the matching `qa_p5_defects_*` file must pass, and the harness row for that defect must turn PASS with no edit to the test.

## 10. Fix round (main agent)

See §11 once the re-run completes.
