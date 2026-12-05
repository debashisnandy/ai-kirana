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

Production files only; no QA file was edited. P3 + P5 were committed on `p5-infra` (user request) as `bb2d842`, later amended (outside the main agent) to `2c52f52`, which already contains the Terraform and Makefile fixes; the remaining fixes are uncommitted.

| Defect | Fix |
|---|---|
| D-95 (P1) | `iam`: no project-wide storage role for agent or build. New private bucket `<project>-galla-build` (`artifact_registry` module) with bucket-level `objectViewer` for `galla-build` only; `make images` uploads with `--gcs-source-staging-dir`. |
| D-96 (P1) | `agent_engine_region` validation: "" or a regional id (`global`, upper case, spaces refused). `check` blocks `adr_002_residency` / `adr_002_agent_region` in envs/demo and `adr_002_residency` in bootstrap: a real `terraform plan` exits 0 with "Warning: Check block assertion failed … ADR-002". README region rule (warning, P9). |
| D-108a (P1) | README, Makefile header: no "seeded owner password"; README states the D-108 rule (new strong password; Lane A seed-from-env before P7). |
| D-91, D-92, D-93, D-94, D-115, MK-N12 | Makefile rewritten: user values copied literally into simple variables, validated in make (allowed characters + regex), only validated values reach a shell, `$(error)` otherwise. Guards for REGION, STATE_BUCKET (no "google"), PYTHON, ROOT, TAG. AUTO_APPROVE/ALLOW_DIRTY/ALLOW_DATA_LOSS true only for 1/true/yes. TAG computed once (`:=`); `images` records `deploy/.last-image-tag` (git-ignored); `deploy` uses it and refuses a never-built dirty tag. Password refused from the make command line. `images`/`deploy` depend on `guard-tools`. |
| D-103 | `smoke:` depends on `guard-password`; SMOKE_EMAIL / SMOKE_SHOP from new outputs `agent_email` / `shop_id`. |
| D-106 (static part) | `cloud-down` removes the data bucket from state before destroy unless ALLOW_DATA_LOSS=1 (cloud run still CLD). |
| D-107 (static part) | New output `api_urls` (all Cloud Run URLs); `deploy` warns only when the deterministic URL is not among them (cloud run still CLD). |
| D-97 | `gemini_audio_model` / `gemini_text_model`: backend rule `^[a-z0-9][a-z0-9._-]{0,127}$`. |
| D-98 | `GALLA_API_URL` port must be 1-65535 (verified: `:0`, `:99999` false; `:1`, `:65535` true). |
| D-99 | No `depends_on` on `module.agent_engine` (it deferred the archive data source). Order comes from `password_secret_version` = the secret version output, which `depends_on` the accessor binding. |
| D-116, D-118 | Archive is an explicit list `agent_modules`; precondition: `galla_agent/*.py` must equal it (a planted file or symlink stops the plan). `output_file_mode = "0644"`. |
| D-101 | `register_gemini_enterprise.upsert`: lists agents (all pages); same display name + same engine → unchanged; other engine → PATCH with updateMask; none → POST. `send()` unchanged. 5 new unit tests; agent suite 438 passed / 19 skipped, ruff clean. |
| D-105 | `check-substitutions` reads each value through a quoted here-document (never parsed by the shell), refuses line breaks, `latest` in any case, and checks `_REGION`. |
| D-111 | `.gcloudignore`: `/data/` (root only: `backend/internal/fixtures/data/` is a build input), `*.db`, `*.sqlite3`, `*.log`, `*.local`, compose override/local, `coverage/`. |
| D-102, D-104 | smoke.sh: no answer prints `HTTP 000`; base URL port must be 1-65535. |
| D-112 | State, data and build bucket names may not contain "google". |
| D-113 | `gemini_enterprise_app_id` / `_location` validated in envs/demo. |
| D-114 | cloud_run: `:latest` refused in any case; `data_bucket` null or a name; `env` and `secret_env` names disjoint. |
| D-117 | cloud_run: service-level `scaling { max_instance_count }` + README rollout note. |
| DOC-D01 | Examples added to the listed variable descriptions (0 left). |

Main-agent results after the fixes: `make -C deploy check` all green (217 terraform tests, tflint, shellcheck, cloudbuild structure); `stack_test.sh` 23 PASS; harness 93 PASS, 11 FAIL, 1 DEFERRED-FAIL (D-108b), 3 CLD.

The 11 remaining harness FAILs are test mechanics, not product defects (for QA to decide):

1. **P5-RES-N02a, RES-N02b, RES-N04** expect rc 0 *and* a check warning from `terraform test`. In Terraform 1.17 a failed `check` is a **warning in `terraform plan`** (rc 0, verified) but an **error in `terraform test`** unless the run lists it in `expect_failures` (verified on a minimal config: `expect_failures = [check.c]` → pass). The warning text and ADR-002 message are printed as required.
2. **P5-ENV-D06** sets `agent_engine_region = "asia-south2"`, which now (by D-96 design) fails `check.adr_002_agent_region` under `terraform test`; the run fails and every later run in `qa_p5_v_wiring.tftest.hcl` is skipped (**ENV-D07, ENV-D08, IAM-N04, IAM-N05, RES-D01**). In a scratch copy, adding `expect_failures = [check.adr_002_agent_region]` to `env_d06_agent_region` makes all 10 wiring runs pass.
3. **P5-PAR-D01** and **P5-PAR-D02** compare against hard-coded copies of the *old* Terraform rules (`url_tf` without a port range; "TF has no rule for the model ids") and never read the modules. The Terraform rules now match the backend/agent rules; QA's own `qa_p5_defects_env_n09_*` files test D-97 against the real code and pass.

Not fixed (as agreed): D-108b BLOCKED on Lane A (P7 entry); D-106/D-107/D-109 need the cloud (P7); D-100 closed.


## 11. Re-run after the fix round (QA)

### 11.1 Gate results

| Group | Result |
|---|---|
| `make -C deploy check` | exit 0, all `ok`: fmt, 9× validate, tests (bootstrap 23, envs/demo 66, agent_engine 22, artifact_registry 11, cloud_run 28, gemini_enterprise 26, iam 12, secrets 13, storage 16 = 217), tflint, `bash -n`, shellcheck, cloudbuild structure |
| `collect_tft.py` (repo QA files) | 181 runs in 24 files: **181 pass**; all 15 `qa_p5_defects_*` files green |
| `harness_test.sh` | **104 PASS · 2 FAIL (new probes) · 1 DEFERRED-FAIL (D-108b) · 3 CLD · 6 RECORD** |
| `stack_test.sh` | **23 PASS · 1 RECORD** (SMK-N16); `customerDues(shop-1)` unchanged |

### 11.2 QA test changes (main agent's 3 points: all accepted)

1. **RES-N02a, N02b, N04:** warning rows now run with `expect_failures = [check.adr_002_residency]` / `[check.adr_002_agent_region]`, as the plan rows say (the run-1 harness had departed from this). A `region` row expects both checks (the agent region follows `region` when `agent_engine_region = ""`). The `asia-south2` agent row passes with or without the warning. No-warning rows still require pass and no "Check block assertion failed"/"ADR-002" text in `-verbose` (C-1).
2. **ENV-D06:** `env_d06_agent_region` in `fixtures/tftest/demo_v/qa_p5_v_wiring.tftest.hcl` has `expect_failures = [check.adr_002_agent_region]`; all 10 wiring runs pass. RES-D01's no-warning check reads only the `res_d01_locations` section of the verbose output.
3. **PAR-D01, PAR-D02:** new `qa/p5/fixtures/par_tf.py` asks the current code which values Terraform accepts (offline `terraform plan` on scratch roots holding only copies of `modules/agent_engine/variables.tf` and `envs/demo/variables.tf`). PAR-D02 reads `modelRe` / `locationRe` from `backend/internal/config/config.go`; PAR-D01 passes the accepted values to `config.load` in the agent image. A known-good sanity check makes both fail if the scratch roots are broken. Negative control: with the old rules re-created, both report `a#b`, `Gemini-X`, `x y`, `-x`, 129 chars, `:0`, `:99999` again.
4. **New harness probes:** AE-N02b and CB-N05b (11.4); not plan cases, they back the new defects.

### 11.3 Results per case (189 approved cases)

**182 PASS · 0 FAIL · 1 BLOCKED (LEAK-N07b, D-108b) · 3 CLD (BOOT-N05, MK-N16, MK-N17) · 3 RECORD (CHK-N06, DOC-D01, SMK-N16).**

- DOC-D01: 0 descriptions without an example; 9 blocks without a comment directly above.
- AE-D04b: archive members `-rw-r--r--`, non-root extract + import works (D-118 fixed).
- MK-N12: `images` and `deploy` depend on `guard-tools`.

Every run-1 defect except the residual below is verified fixed by its case: D-91 … D-99, D-101 … D-105, D-110 … D-118, and the static parts of D-106 and D-107. Extra Makefile probe: `$(shell touch …)` in `PROJECT`, `REGION`, `TAG` or `STATE_BUCKET` is refused (exit 2), never runs, no stub call.

### 11.4 New defects

| ID | Sev | Status | Where | Summary and repro |
|---|---|---|---|---|
| D-116 (residual) | P3 | verified | `modules/agent_engine` | The allow-list compares file names only; a *listed* module that is a symlink is followed by `file()`. Repro (AE-N02b, scratch tree): `rm galla_agent/queries.py; ln -s ../.env galla_agent/queries.py` → plan passes, archive holds the `.env` content. Fix: refuse symlinks among the listed files (precondition, or a check in `make deploy`). |
| D-119 | P3 | verified | `cloudbuild.yaml` `check-substitutions` | The quoted here-document can be closed by a value containing a line break followed by `GALLA_END_OF_VALUE` (CB-N05b, offline emulation): the marker is created and the step exits 0. `make images` validates `TAG` first, so only a direct `gcloud builds submit` or a trigger is exposed. Fix: pass values as step `env:` entries and read `"$TAG"`. |

### 11.5 Side effects

No cloud calls (`BASH_ENV`/`ENV` unset for stub-PATH runs, no real `gcloud`); no image builds or pulls; no `down -v`; no shop-data writes; no commits. No `deploy/.venv` or `deploy/.last-image-tag` created. QA files changed: `qa/p5/harness_test.sh`, `qa/p5/fixtures/tftest/demo_v/qa_p5_v_wiring.tftest.hcl`; new `qa/p5/fixtures/par_tf.py`.

### 11.6 Gate verdict

**PASSED (fix round 1).** No P1 or P2 defect open. D-116 (residual) and D-119 (P3) go to the backlog, or a quick fix before P7. D-108b stays BLOCKED as a P7 entry criterion (Lane A). D-106, D-107, D-109 need the cloud (P7). D-100 closed.

## 12. Fix round 2 (main agent): D-116 residual, D-119

| Defect | Fix |
|---|---|
| D-116 residual | `modules/agent_engine`: `data "external" "symlinks"` runs `find -P galla_agent requirements.txt -type l` in `agent_dir` at plan time (Terraform's `file`/`fileset` follow links and cannot see them). A precondition on `data.archive_file.source` refuses any link, so the plan stops before the archive is written. Adds provider `hashicorp/external` (>= 2.3, < 3.0; v2.4.2 in the lock file); needs `sh` and `find` (README). |
| D-119 | `cloudbuild.yaml` `check-substitutions`: `_TAG`, `_API_URL`, `_REGION` reach the script only through the step `env` (`GALLA_TAG=${_TAG}`, …); the script text holds no substitution. Same checks as before (line breaks, `latest` in any case, URL, region). The later steps pass the values as plain arguments, without a shell. |

Main-agent results: `make -C deploy check` all green (agent_engine 22, envs/demo 66, all 9 roots; tflint, shellcheck, cloudbuild structure). Harness TFS+CB: AE-N02b PASS, AE-N01…N04 PASS, CB-N05b PASS.

**For QA:** CB-D02, CB-N03 and CB-N06 now fail only in the emulator: `qa_p5_tools.py cb-script` pastes the values into `args[1]` and does not set the step `env`, so the script stops with `GALLA_TAG: unbound variable`. Cloud Build substitutes into `env` entries. A reference emulator that does (env as data, `$$` → `$`, asserts no `${_` is left in the script) gives: valid → rc 0; empty, `LaTeSt`, quote injection, the CB-N05b here-document breakout (no marker), `https://x:443`, `asia-south1;x`, empty region → rc 1 with the expected messages.

## 13. Re-run after fix round 2 (QA, commit `60bdd93`)

### 13.1 Gate results

| Group | Result |
|---|---|
| `make -C deploy check` | exit 0, all `ok`: 217 terraform tests (bootstrap 23, envs/demo 66, agent_engine 22, artifact_registry 11, cloud_run 28, gemini_enterprise 26, iam 12, secrets 13, storage 16); tflint, `bash -n`, shellcheck, cloudbuild structure clean |
| `collect_tft.py` (repo QA files) | 181 runs in 24 files: **181 pass** |
| `harness_test.sh` (all groups) | **106 PASS · 0 FAIL · 1 DEFERRED-FAIL (D-108b) · 3 CLD · 6 RECORD**, exit 0 |
| `stack_test.sh` | **23 PASS · 1 RECORD** (SMK-N16); `customerDues(shop-1)` snapshot unchanged |

### 13.2 QA test change (D-119 emulation)

New `qa_p5_tools.py cb-run` (used by the harness `cbrun()` instead of `cb-script`) emulates `check-substitutions` as Cloud Build runs it: substitutions applied as data to every string of the step (`args` and `env`) in one left-to-right pass (a pasted value is never rescanned), `$$` → `$`; `bash` runs with exactly the step env plus `PATH` and `HOME`; exit 3 ("SPLICED") if any `${_…}` remains in the script text.

- Negative control: `cloudbuild.yaml` of `bb2d842` (values in the script text) → exit 3.
- `60bdd93`: valid values → rc 0 (`substitutions ok: tag 70de31796058, region asia-south1`); empty `_TAG`, `latest`/`Latest`/`LATEST`/`LaTeSt`, quote injection (no `PWN`), `a$(touch …)b` (no marker), `https://x:443`, `asia-south1;x`, empty `_REGION` → rc 1 with the expected message.

### 13.3 Per-defect verdicts

| Defect | Verdict | Evidence |
|---|---|---|
| D-116 (residual) | **Fixed** | AE-N02b: `galla_agent/queries.py -> ../.env` stops the plan on the precondition, no archive written. AE-N01…N04 pass. Extra probes, both stopped with no archive: `galla_agent` directory as a symlink, and `requirements.txt -> .env`. |
| D-119 | **Fixed** | CB-N05b: multi-line `_TAG` → no marker, rc 1. CB-D02, N03…N07 pass under `cb-run`; no `${_` left in the script text. |

New provider `hashicorp/external` v2.4.2: `envs/demo` and `modules/agent_engine` init and validate; tflint clean.

### 13.4 Results per case (189 approved cases)

**182 PASS · 0 FAIL · 1 BLOCKED (LEAK-N07b, D-108b) · 3 CLD (BOOT-N05, MK-N16, MK-N17) · 3 RECORD (CHK-N06, DOC-D01, SMK-N16).** Extra probes AE-N02b and CB-N05b pass. No new defects.

### 13.5 Side effects

No cloud calls (`BASH_ENV`/`ENV` unset for stub-PATH runs); no image builds or pulls; no `down -v`; no shop-data writes; no commits; no `deploy/.venv` or `deploy/.last-image-tag` created. QA files changed: `qa/p5/fixtures/qa_p5_tools.py` (`cb-run`), `qa/p5/harness_test.sh` (`cbrun` uses `cb-run`). No production file changed after `60bdd93`.

### 13.6 Gate verdict

**PASSED (fix round 2).** No defect from runs 1–2 is open except as agreed: D-108b BLOCKED on Lane A (P7 entry criterion); D-106, D-107, D-109 need the cloud (P7). D-100 closed.
