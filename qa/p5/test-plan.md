# P5 Infrastructure as code: QA test plan (v2, review applied)

| Item | Value |
|---|---|
| Phase | P5 Infrastructure as code (execution-plan §4 P5, Lane B, "validate only") |
| Base | branch `p5-infra`, **uncommitted** working tree, 5 Dec 2026 (HEAD `70de317`) |
| Code under test | `deploy/terraform/{bootstrap,envs/demo,modules/*}`, `deploy/{Makefile,check.sh,smoke.sh,cloudbuild.yaml}`, `.gcloudignore`, `.gitignore` (P5 lines), `deploy/terraform/.tflint.hcl`; the parts of `agent/` that Terraform packages or runs (`agent/galla_agent/*.py`, `agent/requirements.txt`, `agent/deploy/register_gemini_enterprise.py`) |
| Sources of expected behaviour | execution-plan §2.1–2.4 and the P5 section (task table, `make cloud-up` steps, exit gate); `deploy/terraform/README.md`; `architecture.md` ADR-002 (Mumbai `asia-south1`, never the global endpoint; "audio, transcription, analysis and the assistant stay in India"), ADR-005 (pattern for a documented exception), ADR-030 (audio is personal data), ADR-036 (no fake/mock in a deployment); the agent's start-up rules `agent/galla_agent/config.py` (P3); the backend's config rules `backend/internal/config/config.go` (P1/P2); comments in the code under test; the coordinator decisions Q-1 … Q-5 (§21) |
| Rule for conflicts | Where code and plan/README/ADR/decision disagree, the **plan/README/ADR/decision is the expected result**. Such cases are tagged **[D-nn]** and listed in §20. They are asserted with the expected behaviour (not skipped, not `xfail`); the report decides pass/fail. |
| Defect numbering | Continues after P3 (last used D-90): P5 defects are **D-91 … D-117**. |
| Pre-check | Cases marked "verified" were reproduced with throw-away probes (`make -n`, `make --eval`, a harmless guard run writing only into the scratch folder). Nothing else was run. |
| Review | `qa/p5/review.md` (v1: CHANGES REQUESTED). R1–R14 and the 8 new cases of review §5 are applied; see "v2 changes". |

## v2 changes (review `qa/p5/review.md`)

| Item | What changed | Cases |
|---|---|---|
| R1 | Distinct mocked identities in every QA file: `google_service_account` has **no** `email`/`id` defaults (each instance gets its own generated value); the api `uri` keeps its fixed `https://` default, `module.web` gets a different `uri` through `override_module` in a dedicated run; equality is asserted against `module.iam.emails[...]`, plus a pairwise-distinct sanity assertion per file (§0.9). | ENV-D01 (now `output.build_service_account == module.iam.ids["build"]`), ENV-D03, ENV-D04, ENV-D05, IAM-N03, IAM-N05, RES-D01 |
| R2 | `.gcloudignore` is emulated in a throw-away repo `$S/gci` whose `.gitignore` is a copy of `.gcloudignore`; the matching source must be `$S/gci/.gitignore` (§0.10). | CB-D05, CB-N01, CB-N02 |
| R3 | "Repo unchanged" = `git status --porcelain --untracked-files=all` **and** a `sha256sum` manifest of `deploy/` and `agent/` (excluding `.terraform/`, `.build/`), identical before/after; no new files under the excluded folders except the agent archive and provider links; `deploy/.venv` never exists after a MK case (§0.11). | CHK-D02, every MK real run, every STK run |
| R4 | Example values validated by themselves: dedicated scratch test file, only `agent_password` in `variables {}`, everything else from `-var-file=terraform.tfvars.example`, one plan run, `env -u TF_VAR_agent_password`; bootstrap the same. | ENV-D09 |
| R5 | MK-N15 (Q-4 allowed) with stubs scripted per subcommand, PATH assertion, and an **order** assertion on `calls.log`. | MK-N15 |
| R6 | AE-D04 runs with `-e PYTHONPATH=` and asserts `galla_agent.__file__` starts with `/src/`. | AE-D04 |
| R7 | (a) G1 expected result rewritten. (b) Defect runs live in `<root>/tests/qa_p5_defects_<area>.tftest.hcl` (level **TFT-D**), apart from regression runs. (c) Cases that assert on a child-module error are **TFT-S**. (d) Defect runs of a backlogged P3 defect, and runs that wait for another lane, move to `qa/p5/deferred/*.tftest.hcl`, run by the harness in the scratch tree (§0.12). | §1 G1; ENV-N10, ENV-N11, ENV-N13 → TFT-S; all [D-nn] TFT runs → TFT-D; LEAK-N07b → deferred |
| R8 | LEAK-N07 split per Q-1: N07a (doc check, P1, P5 gate) and N07b (Lane A dependency, P7 entry, deferred, BLOCKED). Question removed. | LEAK-N07a, LEAK-N07b |
| R9 | Q-2: outside `asia-south1` is a check-block **warning**; `global` / malformed is an **error**. RES-N02 rewritten as N02a (`region`, `gemini_location`) and N02b (`agent_engine_region`); third row is the new RES-N04 (bootstrap). ENV-D06 also asserts no error. Final region choice is made in P9. | RES-N02a, RES-N02b, RES-N04, ENV-D06, RES-D04 |
| R10 | Q-3: RES-N03 is a README check (documented ADR-002 exception), P2, not a blocker. | RES-N03 |
| R11 | Case priorities aligned with the defect severities of review §3. | IAM-N02, IAM-N03 → P1; MK-N02, MK-N03, MK-N04, MK-N10, MK-N11, MK-N13 → P2; AE-N09, AE-N10 → P2; AE-N02, MK-N06, CB-N04, CB-N05 → P3; LEAK-N07a/b → P1 |
| R12a | MK-N10: `$(flavor TAG)` assertion dropped; behavioural check with a `date` shim, incl. the two sub-makes. | MK-N10 |
| R12b | MK-N11: real run with stub PATH (refusal) **or** `-n` showing the last built tag; both branches stated. | MK-N11 |
| R12c | MK-N03/N04: named target and marker-file payload; `TAG=''`, `TAG='a b'` added. | MK-N03, MK-N04 |
| R12d | Realistic D-99 trigger (password rotation over existing state) added. | AE-N12 (new); AE-N09, AE-N10 kept |
| R12e | Provisioner cases run as plain `terraform init/apply/destroy` in the scratch copy of `modules/gemini_enterprise` only (level **TF-GE**), after asserting it uses only the builtin `terraform` provider. GE-D02 and GE-N03 moved there as well (same reason: they apply the provisioner). | GE-D02, GE-D03, GE-D05, GE-N03, GE-N06 |
| R12f | ENV-N05 in the scratch tree, test file without `agent_password`, `env -u TF_VAR_agent_password`. | ENV-N05 |
| R12g | curl shim writes argv to `$S/argv.log` and referenced file contents to `$S/files.log`. | SMK-D05, SMK-N08, SMK-N09 |
| R12h | ENV-D07 is `command = plan`; `reasoning_engine` is unknown there. | ENV-D07 |
| R13 | P0 static safety scan before G1. | CHK-N07 (new) |
| R14 | `env -u AUTO_APPROVE -u ALLOW_DIRTY -u TAG -u REGION -u STATE_BUCKET -u PYTHON` for every `make`/`smoke.sh` call; RES-D02 with `--tmpfs`, no `-v`; §-reference fixed (§20). | §0.5, §0.13, RES-D02 |
| §5 new cases | CHK-N07, RES-D04, RES-N04, MK-N18, CB-N07, AE-N12, RUN-N09, DOC-D01 (new area DOC). | 8 cases |
| §3 severities | D-91 P2, D-93 P2, D-95 P1, D-99 P2, D-108 P1 (two parts), D-115 P2, D-116 P3; new D-117 P2. | §20 |
| §6 optional | Taken: RUN-D03 also checks the image `User`; MK-D02 records the `-var region` override; MK-N12 adds a P3 row for `images`/`deploy` without `guard-tools`; §19 CLD adds Agent Engine identities; GE-N02 notes ASCII-only display names. | RUN-D03, MK-D02, MK-N12, §19, GE-N02 |

Priority: **P0** blocks the phase (secret leak, public data, residency/ADR-036 violation, a deploy that cannot work, a test run that could reach the cloud). **P1** must pass before P5 is marked QA-passed unless waived. **P2** fix or waive in the report. **P3** backlog. A case carries the priority of its defect.

Level (how it is tested):

| Code | Meaning |
|---|---|
| **TFT** | Regression run: `terraform test` with `mock_provider "google"` (archive, random, terraform_data real) in `<root>/tests/qa_p5_<area>.tftest.hcl`. Picked up by `check.sh`; must pass on today's code and need no arguments. |
| **TFT-D** | Defect run ([D-nn]) in `<root>/tests/qa_p5_defects_<area>.tftest.hcl`. Fails until the defect is fixed; moved to `qa/p5/deferred/` if the defect is backlogged (§0.12). |
| **TFT-V** | A TFT run whose assertion needs an attribute inside a child module. The harness runs `terraform test -verbose -no-color -filter=…` and asserts on the printed plan/state text. |
| **TFT-S** | A `terraform test` run in the **scratch tree** `$S/tree` (plants files, removes `.build`, needs `-var-file`/no variables, or asserts on a child-module error message). Never in a repo `tests/` folder. |
| **TF-GE** | Plain `terraform init/apply/destroy` in a scratch copy of `modules/gemini_enterprise` only, local state in `$S/ge`, stub interpreter (R12e). |
| **SH** | Offline shell/Python check in `qa/p5/harness_test.sh` (static greps, `make -n`, guard targets, YAML/ignore-file emulation). |
| **STK** | Against the local compose stack (`http://localhost:8080`, `:5173`, fake Gemini) or a local stub HTTP server (`qa/p5/smoke_stub.py`), in `qa/p5/stack_test.sh`. |
| **DKR** | `docker run --rm --network none` of an image that **already exists locally** (`voice-book-keeper-backend:latest`, `voice-book-keeper-agent-test:latest`); no build, no pull, no `-v` to the Docker disk. |
| **CLD** | Needs Google Cloud: recorded here, verified in P7/P9; not part of this gate's pass/fail. |

Areas: BOOT (bootstrap), ENV (envs/demo wiring and variables), IAM, AR (artifact registry), STO (storage), SM (secrets module), RUN (cloud_run), AE (agent_engine), GE (gemini_enterprise), CB (cloudbuild + .gcloudignore), MK (Makefile), SMK (smoke.sh), CHK (check.sh and harness safety), LEAK (secrets in plan/state/logs/git/archive/docs), RES (ADR-002 residency and ADR-036 honesty), PAR (Terraform rules vs agent/backend start-up rules), DOC (§2.2 comment rule, record only).

---

## 0. Conventions for the test code (step 3)

1. **New files only.** No production file and no existing test is edited. New files: `deploy/terraform/<root>/tests/qa_p5_<area>.tftest.hcl` (TFT), `deploy/terraform/<root>/tests/qa_p5_defects_<area>.tftest.hcl` (TFT-D), `qa/p5/deferred/*.tftest.hcl` (deferred defect runs), `qa/p5/harness_test.sh` (SH, TFT-S, TFT-V, TF-GE, DKR), `qa/p5/stack_test.sh` (STK), `qa/p5/smoke_stub.py` (stub HTTP server, stdlib only), `qa/p5/fixtures/` (stub `terraform`, `gcloud`, `date`, `curl`, `python3` shims, `fake_python.sh` for GE, scratch-only test files for R4/R12f). Each case is one `run` block or one shell function named `p5_<area>_<id>` with a one-line comment naming the rule it protects (§2.2).
2. **Nothing in a repo `tests/` folder may apply a `local-exec` with a real interpreter**, call a network, or need `-var` arguments, because `check.sh` runs every file there. CHK-N07 enforces this statically before G1.
3. **Scratch only.** Everything written by the harness goes to `S=/tmp/claude-1000/s/365278159352/scratchpad/qa-p5`. Small files only. `TF_PLUGIN_CACHE_DIR=/tmp/claude-1000/s/365278159352/scratchpad/tfcache` (holds google 8.12.0), `TFLINT_PLUGIN_DIR=/tmp/claude-1000/s/365278159352/scratchpad/tflint-plugins`.
4. **Scratch tree.** `$S/tree` = `rsync -a --exclude .terraform --exclude .build deploy/ agent/galla_agent agent/requirements.txt agent/deploy` laid out as in the repo (`$S/tree/deploy/…`, `$S/tree/agent/…`), so `../../../../agent` still resolves. Re-created per case group; `terraform init -backend=false` uses the plugin cache.
5. **Safety of `make`.** `make cloud-up` only with `-n`. Every `make` and `smoke.sh` call runs under `env -u AUTO_APPROVE -u ALLOW_DIRTY -u TAG -u REGION -u STATE_BUCKET -u PYTHON` (a case sets one again explicitly when it needs it). Every non-`-n` `make` call runs with `PATH=$S/stubbin:<system PATH without ~/google-cloud-sdk/bin and ~/.local/bin>`; the harness aborts unless `command -v gcloud terraform` resolve to `$S/stubbin` and neither excluded folder is on `PATH`. Default stubs log argv to `$S/calls.log` and exit 99; MK-N15 uses per-subcommand stubs (R5). Any stub call recorded in a guard case is a failure.
6. **Needles.** Password `QA-P5-Needle-pw-7f3a9c`, token `QA-P5-TOKEN-needle-41d2`. A leak test greps stdout, stderr, `argv.log` and the files written.
7. **Local stack.** Read-only use. Never `docker compose down -v`, never an upload/approval/mutation other than `login`. STK cases that compare backend data take a before/after snapshot of `customerDues(shop-1)` through the API.
8. **No cloud.** No `gcloud` call with credentials, no `terraform plan/apply` outside `terraform test` except TF-GE (builtin provider only), no `gcloud builds submit`.
9. **Mocked identities (R1).** QA files declare their own `mock_provider "google"`: `google_service_account` without `email`/`id` defaults (generated per instance); `google_cloud_run_v2_service` with `uri = "https://galla-api-123456789.asia-south1.run.app"` (must pass the agent's `https://host` rule); `google_vertex_ai_reasoning_engine` with `name = "projects/galla-demo-123/locations/asia-south1/reasoningEngines/123"` (must pass the GE rule). Runs that need a distinct web URL use `override_module { target = module.web  outputs = { uri = "https://galla-web-999.asia-south1.run.app", name = "galla-web" } }`. Every file with an iam module asserts the api, web, agent and build emails are pairwise different.
10. **`.gcloudignore` emulation (R2).** `git init -q $S/gci && cp .gcloudignore $S/gci/.gitignore`; then `git -C $S/gci check-ignore --no-index -v <relative paths>` (paths need not exist). A path counts as ignored only if the reported source is `.gitignore` of `$S/gci`.
11. **Repo unchanged (R3).** Before and after CHK-D02, every MK real run and every STK run: `git status --porcelain --untracked-files=all` and `find deploy agent -type f -not -path '*/.terraform/*' -not -path '*/.build/*' -print0 | sort -z | xargs -0 sha256sum` are identical; under `.terraform/` and `.build/` the only new files allowed are `envs/demo/.build/galla-agent-source.tar.gz`, `modules/agent_engine/.build/test-agent-source.tar.gz` and provider links; `deploy/.venv` does not exist after any MK case.
12. **Defect and deferred runs (R7).** [D-nn] runs are TFT-D files, apart from TFT regression files, so an erroring defect run cannot hide a regression run. When the main agent backlogs a P3 defect, or a case waits on another lane (LEAK-N07b), its runs move unchanged to `qa/p5/deferred/`, and the harness runs them in the scratch tree and reports them as `DEFERRED-FAIL`/`DEFERRED-PASS` (not skipped, not xfail).
13. **DKR runs (R14).** `--rm --network none`, no `-v`; writable paths only through `--tmpfs` (RES-D02: `--tmpfs /app/data:uid=10001,gid=10001`). Where a case needs files (AE-D04, GE-D04, PAR-D01), they are passed with `docker cp` into a created-not-started container, or streamed on stdin; nothing is written to the Docker disk beyond the container layer.

## 1. How to run

| Group | What | Command (repo root) | Expected |
|---|---|---|---|
| G0 | Safety scan | `bash qa/p5/harness_test.sh --only CHK-N07` | PASS; otherwise the harness refuses G1 |
| G1 | All offline checks incl. TFT and TFT-D | `make -C deploy check` | exit 0 **once every defect that is to be fixed is fixed**; until then every failing run maps 1:1 to a [D-nn] in the report (R7a). Test count > 36. |
| G1-qa | Only the QA TFT/TFT-D files | `terraform -chdir=<root> test -filter=tests/qa_p5_<area>.tftest.hcl …` per root | as G1 |
| G2 | SH, TFT-S, TFT-V, TF-GE, DKR, deferred | `bash qa/p5/harness_test.sh` | `PASS/FAIL/DEFERRED-… <id>` lines; exit 1 on any FAIL |
| G3 | STK | `bash qa/p5/stack_test.sh` | aborts if `GET :8080/healthz` is not `gemini=fake` |

---

## 2. Expected default behaviour (summary per feature)

- **bootstrap**: 9 APIs (`aiplatform`, `artifactregistry`, `cloudbuild`, `cloudresourcemanager`, `discoveryengine`, `iam`, `run`, `secretmanager`, `storage`), never disabled on destroy; state bucket in `asia-south1` (other region: visible warning, Q-2), uniform access, public access prevention enforced, no force-destroy, versioned, non-current versions deleted after 30 days; local state.
- **envs/demo**: without `image_tag` only iam, artifact_registry, storage, secrets; with a tag also `galla-api` (max 1 instance, bucket mounted at `/app/data`, real Gemini in `asia-south1`, JWT from Secret Manager), `galla-web` (static, port 5173), the Agent Engine (password from Secret Manager), and the GE registration only with an app id. Every variable documented in `terraform.tfvars.example`; Terraform rules for values the agent/backend also read are the same as (or stricter than) their start-up rules. `region`/`gemini_location` other than `asia-south1` give a check-block warning; `agent_engine_region` must be a regional id (`global` or malformed = error, outside India = warning).
- **Least privilege**: one SA per workload; web has no role; only `galla-api` reads/writes the data bucket; nobody else reads the data or state bucket; only the workload that needs a secret can read it; nothing public except the two Cloud Run URLs (invoker check disabled, no `allUsers` binding).
- **agent_engine**: archive = exactly `galla_agent/*.py` + `requirements.txt`, same bytes as the repo, deterministic, always the fresh archive; entrypoint `galla_agent.agent:root_agent`; `GALLA_API_PASSWORD` only via `secret_env`.
- **gemini_enterprise**: nothing without app id; with app id one `local-exec` that passes values by environment variables only; runs again only when its inputs change; does not create duplicates; destroy leaves the registration (documented). The `global` app location is a documented ADR-002 exception (Q-3).
- **cloudbuild**: substitutions checked first; 3 test steps; both images only after all tests; tags `${_TAG}` only (never `latest`, any case); web built with `_API_URL`; source upload excludes secrets/state/data.
- **Makefile**: guards (project id, region, tag, password from the environment only, clean tree unless `ALLOW_DIRTY`, tools) run before any cloud call and before any value reaches the shell; 5 steps in order; one tag for images and deploy; asks before each apply unless `AUTO_APPROVE` is truly on.
- **smoke.sh**: read-only checks; exit 0 all passed, 1 any failed, 2 usage; never prints the password or the token; leaves no temp file.
- **check.sh**: fmt, init+validate ×9, terraform test, tflint, `bash -n`, shellcheck, cloudbuild structure; exit 1 if any failed, 2 if a tool is missing; does not change the repo.
- **Docs**: no P5 doc tells the operator to reuse the seeded/demo password in the cloud (Q-1); README records the region rules (Q-2) and the GE exception (Q-3).

---

## 3. BOOT: bootstrap

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-BOOT-D01 | P1 | plan with `project_id=galla-demo-123`, `state_bucket=galla-demo-123-galla-tfstate` | `google_project_service.this` keys == the 9 APIs exactly, all `disable_on_destroy=false`; bucket `location=asia-south1`, `uniform_bucket_level_access=true`, `public_access_prevention="enforced"`, `force_destroy=false`, `versioning[0].enabled=true`; exactly one lifecycle rule: `Delete` with `days_since_noncurrent_time=30` and `with_state="ARCHIVED"`; `output.state_bucket == var.state_bucket` | TFT |
| P5-BOOT-D02 | P2 | bootstrap keeps local state | `bootstrap/*.tf` has no `backend` block; `git check-ignore -q deploy/terraform/bootstrap/terraform.tfstate` succeeds | SH |
| P5-BOOT-D03 | P2 | boundaries accepted | `project_id` of 6 (`abcdef`) and 30 characters; `state_bucket` of 3 and 63 characters → plan succeeds | TFT |
| P5-BOOT-N01 | P1 | bad project ids: `""`, `Galla`, `galla_demo`, `1galla`, `abcde` (5), 31 chars, `galla-demo-` | `expect_failures = [var.project_id]` | TFT |
| P5-BOOT-N02 | P2 | bad state bucket: `goog-x`, `ab`, 64 chars, `Bucket`, `-abc`, `abc-` | `expect_failures = [var.state_bucket]` | TFT |
| P5-BOOT-N03 | P3 | bucket name containing `google` (`galla-google-state`), which GCS refuses | `expect_failures = [var.state_bucket]`. **[D-112]** | TFT-D |
| P5-BOOT-N04 | P2 | bad region (error): `Asia-South1`, `asia_south1`, `global`, `""` | `expect_failures = [var.region]` | TFT |
| P5-BOOT-N05 | P3 | `cloud-up` from a second machine / fresh clone (no local bootstrap state) | step 1 does not fail on the existing bucket (import or documented "run once; import elsewhere"). **[D-109]** | CLD |

## 4. ENV: envs/demo wiring and variables

Common TFT setup: QA mock per §0.9; `project_id=galla-demo-123`, `agent_password=QA-P5-Needle-pw-7f3a9c`.

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-ENV-D01 | P1 | plan without `image_tag` | counts api/web/agent_engine/gemini_enterprise == 0; outputs `api_url`, `web_url`, `agent_engine` null, `gemini_enterprise_registered == false`; `output.build_service_account == module.iam.ids["build"]`; the 4 emails pairwise different | TFT |
| P5-ENV-D02 | P0 | **plan** (not apply) with `image_tag=3f2c1ab`: computed values (SA emails, `uri`, engine name) are unknown | plan succeeds (no "Invalid for_each argument", no "count depends on unknown"); counts api=1, web=1, agent_engine=1, gemini_enterprise=1 with `registered == false` | TFT |
| P5-ENV-D03 | P0 | apply (mock) with `image_tag=3f2c1ab`: wiring of `galla-api` | printed state: name `galla-api`, image `asia-south1-docker.pkg.dev/galla-demo-123/galla/galla-api:3f2c1ab`, port 8080, `max_instance_count=1`, gen2, GCS volume `galla-demo-123-galla-data` at `/app/data`, SA == `module.iam.emails["api"]` (a value distinct from the other 3 SAs); env keys exactly `{DATA_DIR=data, GOOGLE_CLOUD_PROJECT=galla-demo-123, GEMINI_LOCATION=asia-south1, GEMINI_AUDIO_MODEL=gemini-3.5-flash-lite, GEMINI_TEXT_MODEL=gemini-3.5-flash}`; secret env `JWT_SECRET` → `galla-jwt-secret`, version `latest`; no `PORT`, `GEMINI_ENDPOINT`, `GEMINI_STATIC_TOKEN`, `GEMINI_API_KEY`, plain `JWT_SECRET` | TFT-V |
| P5-ENV-D04 | P1 | same apply: `galla-web` | image `…/galla-web:3f2c1ab`, port 5173, `max_instance_count=2`, memory `256Mi`, no volume, no `execution_environment`, SA == `module.iam.emails["web"]` (≠ api SA), no env, no secret env. Dedicated run with `override_module` on `module.web`: `output.web_url == "https://galla-web-999.asia-south1.run.app"` and `!= output.api_url` | TFT-V + TFT |
| P5-ENV-D05 | P0 | same apply: Agent Engine wiring | `GALLA_API_URL == output.api_url` in the run where `web_url` differs (so a web/api swap fails), `GALLA_API_EMAIL=owner@mondal.store`, `GALLA_SHOP_ID=shop-1`, `GALLA_AGENT_MODEL=gemini-3.5-flash`; secret env `GALLA_API_PASSWORD` → `galla-agent-password`; region `asia-south1`; SA == `module.iam.emails["agent"]` | TFT-V |
| P5-ENV-D06 | P2 | `agent_engine_region=asia-south2` | no error (an ADR-002 warning is optional for an Indian region); engine region `asia-south2`; Cloud Run, bucket, secrets stay `asia-south1` | TFT-V |
| P5-ENV-D07 | P1 | `command = plan` with `image_tag` + `gemini_enterprise_app_id=galla-app_1733400000` | `terraform_data.registration` planned once with `triggers_replace = {project=galla-demo-123, location=global, app_id=galla-app_1733400000, reasoning_engine=(unknown in a plan with mocked values), display_name=Galla Assistant}`; no provisioner runs (plan) | TFT-V |
| P5-ENV-D08 | P1 | data bucket naming and deletion | default `galla-demo-123-galla-data`; `data_bucket_name=my-galla-data` used; `force_destroy=false` by default, `true` only with `allow_data_loss=true` | TFT-V |
| P5-ENV-D09 | P1 | `terraform.tfvars.example` documents every variable, and its values pass validation by themselves (R4) | set of `variable "x"` names in `variables.tf` == set of keys in the example (the commented `# agent_password` counts); same for bootstrap. In the scratch tree, a dedicated test file whose only `variables {}` entry is `agent_password` (needle; none for bootstrap) and one `command = plan` run without `expect_failures`, run with `env -u TF_VAR_agent_password terraform test -var-file=terraform.tfvars.example` → passes, for envs/demo and bootstrap | SH + TFT-S |
| P5-ENV-D10 | P1 | the agent password is used only by `module.secrets` | `grep -n agent_password envs/demo/*.tf` hits only `variables.tf` and the `module "secrets"` argument; no output references a secret | SH |
| P5-ENV-D11 | P2 | `image_tag` boundaries | 128-char tag and `v1.2.3_rc-1` accepted | TFT |
| P5-ENV-N01 | P0 | `image_tag`: `latest`, `LATEST`, `Latest` | `expect_failures = [var.image_tag]` | TFT |
| P5-ENV-N02 | P1 | `image_tag`: `-abc`, `.abc`, `a b`, `a:b`, `a/b`, 129 chars | `expect_failures = [var.image_tag]` | TFT |
| P5-ENV-N03 | P1 | project ids as BOOT-N01 | `expect_failures = [var.project_id]` | TFT |
| P5-ENV-N04 | P0 | `agent_password`: 7 chars, `" pass12345"`, `"pass12345 "`, `"\tpass12345"` | `expect_failures = [var.agent_password]`; 8 chars accepted | TFT |
| P5-ENV-N05 | P1 | `agent_password` not set at all (R12f) | scratch tree, test file without `agent_password`, `env -u TF_VAR_agent_password terraform test` → fails with "No value for required variable" naming `agent_password` | TFT-S |
| P5-ENV-N06 | P1 | `agent_email`: `""`, `owner`, `a@b@c`, `a b@c`, `@x`, `x@` | `expect_failures = [var.agent_email]` | TFT |
| P5-ENV-N07 | P1 | `shop_id`: `""`, `../shop`, `shop 1`, 65 chars, `shöp` | `expect_failures = [var.shop_id]`; 64 chars accepted | TFT |
| P5-ENV-N08 | P1 | `agent_model`: `Gemini`, `-x`, `a/b`, `""` | `expect_failures = [var.agent_model]` | TFT |
| P5-ENV-N09 | P3 | `gemini_audio_model` / `gemini_text_model`: `a#b`, `Gemini-X`, `""` (the backend refuses them at start-up: `modelRe`) | `expect_failures = [var.gemini_audio_model]` / `[var.gemini_text_model]`. **[D-97]** | TFT-D |
| P5-ENV-N10 | P1 | `data_bucket_name`: `goog-data`, `UPPER`, `a` | plan fails with the storage module's `bucket_name` error message | TFT-S |
| P5-ENV-N11 | P2 | `repository_id`: `Galla`, `1galla`; `audio_retention_days`: `0`, `-1`, `1.5` | plan fails with the module variable's error message | TFT-S |
| P5-ENV-N12 | P3 | `gemini_enterprise_app_id="x; rm -rf /"` or `gemini_enterprise_location=asia-south1` **without** `image_tag` (step 2) | rejected at step 2 already (`expect_failures = [var.gemini_enterprise_app_id]` / `[var.gemini_enterprise_location]`). **[D-113]** | TFT-D |
| P5-ENV-N13 | P1 | same values **with** `image_tag` (`command = plan`) | plan fails with the GE module's `app_id` / `location` error message | TFT-S |
| P5-ENV-N14 | P1 | app id set, no `image_tag` (`command = plan`) | no registration, `gemini_enterprise_registered == false` | TFT |
| P5-ENV-N15 | P1 | `region`: `global`, `Asia-South1` | `expect_failures = [var.region]` (error) | TFT |

## 5. IAM

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-IAM-D01 | P1 | default plan | 4 SAs `galla-api`, `galla-web`, `galla-agent`, `galla-build`; emails pairwise different; every member starts with `serviceAccount:`; no binding for `web`; no role from {`roles/owner`, `roles/editor`, `roles/*admin*`, `roles/iam.serviceAccountUser`, `roles/iam.serviceAccountTokenCreator`, `roles/secretmanager.*` at project level} | TFT |
| P5-IAM-D02 | P2 | `ids` output | `ids["build"]` is the SA `id` of `galla-build` | TFT |
| P5-IAM-N01 | P2 | prefix: `abc` (3), 24 chars, `Galla`, `1abc`, `ab_c` | `expect_failures = [var.prefix]`; `abcd` and 23 chars accepted | TFT |
| P5-IAM-N02 | P1 | **no project-wide object read for `agent` or `build`** (they could read the data bucket and the state bucket with the JWT secret and agent password; the build account runs third-party npm/pip code) | no project-level storage role for `agent` or `build`; `build`'s read is limited to `<project>_cloudbuild` (IAM condition on `resource.name`); `agent` has none (or a condition on a staging bucket if P9 proves Agent Engine needs it). **[D-95]** | TFT-D |
| P5-IAM-N03 | P1 | demo full deploy: every principal with storage access | only `module.iam.emails["api"]` (objectUser on the data bucket); no other SA, and no project-level storage role at all. **[D-95]** | TFT-V |
| P5-IAM-N04 | P0 | no public principals anywhere (bootstrap plan, demo full deploy, every module) | `allUsers` and `allAuthenticatedUsers` do not occur in any printed plan/state | TFT-V |
| P5-IAM-N05 | P1 | secret access per workload | `galla-jwt-secret` member == `serviceAccount:` + api email only; `galla-agent-password` == agent email only; web and build have no `secretAccessor` (emails distinct per §0.9) | TFT-V |

## 6. AR: artifact_registry

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-AR-D01 | P1 | default plan | format `DOCKER`, location `asia-south1`, id `galla`, `cleanup_policy_dry_run=false`, policies `keep-recent` (KEEP, 10) and `delete-untagged` (DELETE, `UNTAGGED`, `604800s`); one IAM member: `roles/artifactregistry.writer` for the build SA; `repository_url == "asia-south1-docker.pkg.dev/galla-demo-123/galla"` | TFT |
| P5-AR-N01 | P2 | `keep_versions`: `0`, `-1`, `1.5` | `expect_failures = [var.keep_versions]`; `1` accepted | TFT |
| P5-AR-N02 | P2 | `repository_id`: `Galla`, `1g`, 64 chars | `expect_failures = [var.repository_id]`; 63 chars accepted | TFT |

## 7. STO: storage

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-STO-D01 | P0 | default plan | location `asia-south1`, uniform access, PAP `enforced`, `force_destroy=false`; exactly one lifecycle rule: `Delete`, `age=30`, `matches_prefix=["audio/"]`; IAM only `roles/storage.objectUser` for `object_users` | TFT |
| P5-STO-D02 | P1 | the `audio/` prefix matches where the backend writes audio | backend writes `filepath.Join(DataDir, "audio", …)` (`main.go:457`, `pipeline.go:424`); backend WORKDIR `/app`, `DATA_DIR=data`, mount `/app/data` ⇒ objects start with `audio/` | SH |
| P5-STO-D03 | P2 | `audio_retention_days=7` | lifecycle `age=7` | TFT |
| P5-STO-N01 | P1 | retention `0`, `-5`, `2.5` | `expect_failures = [var.audio_retention_days]` | TFT |
| P5-STO-N02 | P2 | bucket names `goog-x`, `a`, 64 chars, `UPPER`, `x_`, `-x` | `expect_failures = [var.bucket_name]` | TFT |
| P5-STO-N03 | P3 | `my-google-data` (contains `google`) | `expect_failures = [var.bucket_name]`. **[D-112]** | TFT-D |
| P5-STO-N04 | P1 | `object_users = {}` | no IAM member | TFT |

## 8. SM: secrets module

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-SM-D01 | P0 | default apply (mock) | secrets `galla-jwt-secret`, `galla-agent-password`; replication `user_managed` with exactly one replica `asia-south1`; JWT `random_password` length 48, `special=false`; password version `secret_data == var.agent_password`; outputs are ids, not values | TFT |
| P5-SM-D02 | P1 | two apply runs, same inputs | `run.second.jwt_version == run.first.jwt_version` (JWT secret not regenerated) | TFT |
| P5-SM-D03 | P2 | unicode password of 8 characters (`pässwörd`) | accepted | TFT |
| P5-SM-N01 | P0 | password 7 chars / padded | `expect_failures = [var.agent_password]` | TFT |
| P5-SM-N02 | P2 | prefix `a b`, `""` | `expect_failures = [var.prefix]` | TFT |
| P5-SM-N03 | P2 | no accessors | secrets created, no IAM member | TFT |

## 9. RUN: cloud_run module

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-RUN-D01 | P1 | api-like inputs (bucket, max 1) | gen2; volume `gcs{bucket, read_only=false, mount_options=["uid=10001","gid=10001","implicit-dirs"]}`; mount `/app/data`; scaling min 0 max 1; startup probe GET `/healthz` on the container port, period 3, threshold 20; `invoker_iam_disabled=true`; ingress `INGRESS_TRAFFIC_ALL`; `deletion_protection=false`; secret env version defaults to `latest` | TFT |
| P5-RUN-D02 | P1 | web-like inputs (no bucket) | no volume, no mount, `execution_environment` null, max 2 accepted | TFT |
| P5-RUN-D03 | P0 | uid/gid of the mount match the image | `docker image inspect -f '{{.Config.User}}' voice-book-keeper-backend:latest` = `app`; `docker run --rm --network none --entrypoint id …` → `uid=10001(app) gid=10001(app)`; `--entrypoint stat … -c %u:%g /app/data` → `10001:10001`; WORKDIR `/app` | DKR |
| P5-RUN-D04 | P1 | web port and health path match nginx | `frontend/nginx.conf` listens 5173 and answers `/healthz` 200; local `GET :5173/healthz` → 200 | SH + STK |
| P5-RUN-D05 | P2 | `public=false` | `invoker_iam_disabled=false`, no IAM binding added | TFT |
| P5-RUN-N01 | P0 | bucket with `max_instances=2` | precondition fails (`expect_failures=[google_cloud_run_v2_service.this]`) | TFT (existing `bucket_requires_single_instance`, re-run only) |
| P5-RUN-N02 | P1 | `max_instances`: `0`, `1.5` | `expect_failures = [var.max_instances]` | TFT |
| P5-RUN-N03 | P1 | image: no tag, `Asia-docker.pkg.dev/…:t`, `…@sha256:abc` | `expect_failures = [var.image]`; full 64-hex digest accepted | TFT |
| P5-RUN-N04 | P3 | image ending in `:latest` | `expect_failures = [var.image]`. **[D-114]** | TFT-D |
| P5-RUN-N05 | P2 | name: `Galla`, `-a`, `a-`, 50 chars, `""` | `expect_failures = [var.name]`; 49 chars accepted | TFT |
| P5-RUN-N06 | P2 | port `0`, `65536`, `80.5` | `expect_failures = [var.port]`; `1`, `65535` accepted | TFT |
| P5-RUN-N07 | P3 | `data_bucket = ""` | `expect_failures = [var.data_bucket]`. **[D-114]** | TFT-D |
| P5-RUN-N08 | P3 | same key in `env` and `secret_env` (`JWT_SECRET`) | rejected at plan (`expect_failures` on `var.env`, `var.secret_env` or the resource precondition). **[D-114]** | TFT-D |
| P5-RUN-N09 | P2 | single writer across revisions: `max_instance_count = 1` is per revision, so during a rollout the old and new revision can both write `store.json` | static: a service-level instance limit of 1 is set (`google_cloud_run_v2_service` `scaling { max_instance_count = 1 }` if provider 8.12 supports it), **or** README "Known limits" names the rollout overlap and how to deploy safely; CLD confirm in P7. **[D-117]** | SH (static) + CLD |

## 10. AE: agent_engine module

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-AE-D01 | P0 | archive contents | tar members == {`galla_agent/__init__.py`, `agent.py`, `client.py`, `config.py`, `queries.py`, `tools.py`, `requirements.txt`} exactly; each extracted file byte-identical to the repo file (`cmp`) | TFT (list) + SH (bytes) |
| P5-AE-D02 | P1 | spec | `agent_framework="google-adk"`, python `3.12`, `entrypoint_module="galla_agent.agent"`, `entrypoint_object="root_agent"`, `requirements_file="requirements.txt"`, SA = input; `min_instances=1`, `max_instances=2`; env names == keys of `var.env`; one `secret_env` `GALLA_API_PASSWORD` version `latest` | TFT |
| P5-AE-D03 | P2 | deterministic archive: two plan runs, then again after `touch`-ing every source file (scratch) | `source_sha256` equal across runs and after `touch`. If it differs: **[D-100]** (P2); if equal: D-100 is NOT A DEFECT | TFT + TFT-S |
| P5-AE-D04 | P0 | the archive alone runs the entrypoint (R6) | archive extracted in a created container of `voice-book-keeper-agent-test` at `/src` (§0.13), `--network none -e PYTHONPATH= -w /src`, env = Terraform `env` + `GALLA_API_PASSWORD=QA-P5-Needle-pw-7f3a9c`: `python -c "import galla_agent, galla_agent.agent as a; print(galla_agent.__file__); print(type(a.root_agent).__name__)"` exits 0; the printed `__file__` starts with `/src/` | DKR |
| P5-AE-D05 | P1 | requirements in the archive | `google-adk==2.16.0`, `httpx==0.28.1`, `tzdata==2026.6`, nothing from `requirements-dev.txt` | SH |
| P5-AE-N01 | P0 | planted files in the scratch agent dir: `agent/.env`, `galla_agent/.env`, `tests/x.py`, `eval/x.json`, `deploy/x.py`, `galla_agent/__pycache__/x.cpython-312.pyc`, `galla_agent/sub/mod.py`, `galla_agent/notes.txt`, `.venv/x` (each holding the needle) | archive still the 7 members of D01; the needle not in the tar bytes | TFT-S |
| P5-AE-N02 | P3 | symlink `galla_agent/leak.py → ../.env` (needle inside) | plan fails or the member is excluded; the needle is not in the archive. **[D-116]** | TFT-S |
| P5-AE-N03 | P1 | scratch dir without `galla_agent/agent.py`; without `__init__.py` | precondition fails (`expect_failures=[google_vertex_ai_reasoning_engine.agent]`) with "agent_dir must contain the galla_agent package" | TFT-S |
| P5-AE-N04 | P2 | scratch dir without `requirements.txt` | plan fails with an error naming `requirements.txt`; no archive written | TFT-S |
| P5-AE-N05 | P0 | `GALLA_API_URL`: `http://h`, `https://h/graphql`, `https://h/`, `https://h?a`, `https://u:p@h`, `HTTPS://h`, `""` | `expect_failures = [var.env]` | TFT |
| P5-AE-N06 | P3 | `https://h:0`, `https://h:99999` (refused by `config.api_url_error`) | `expect_failures = [var.env]`. **[D-98]** | TFT-D |
| P5-AE-N07 | P1 | env missing `GALLA_API_EMAIL`; `GALLA_SHOP_ID="  "`; `GALLA_API_PASSWORD` present | `expect_failures = [var.env]` | TFT |
| P5-AE-N08 | P2 | `max_instances`: `0`, `1.5` | `expect_failures = [var.max_instances]` | TFT |
| P5-AE-N09 | P2 | fresh checkout, direct full apply: scratch tree without `.build/`; demo full-deploy apply (secrets created in the same run → the data source may be deferred) | run passes (no "no file exists"); the printed `source_archive` decodes to the fresh archive's bytes. **[D-99]** | TFT-S + TFT-V |
| P5-AE-N10 | P2 | stale archive, direct full apply: garbage `envs/demo/.build/galla-agent-source.tar.gz`, same apply | uploaded `source_archive` is the fresh archive, not the garbage. **[D-99]** | TFT-S + TFT-V |
| P5-AE-N11 | P0 | no secret in the archive | the password needle and `demo1234` are not in the extracted archive | SH |
| P5-AE-N12 | P2 | realistic trigger (password rotation on `make deploy`): scratch tree, one test file, run 1 = full-deploy apply with password A; then the harness replaces `.build/…tar.gz` with garbage (variant 1) or deletes it (variant 2); run 2 = same apply with password B (secret version changes → data source deferred) | run 2 passes; uploaded `source_archive` == fresh archive bytes in both variants. **[D-99]** | TFT-S + TFT-V |

## 11. GE: gemini_enterprise module

TF-GE setup (R12e): scratch copy of `modules/gemini_enterprise` in `$S/ge`; the harness first asserts `terraform providers` lists only `terraform.io/builtin/terraform`; local state in `$S/ge`; stub `PATH`; `python = $S/fixtures/fake_python.sh` (logs `pwd`, argv one per line and `GE_*` env to `$S/ge.log`, exits `$GE_STUB_EXIT`, default 0); `agent_dir = $S/tree/agent`.

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-GE-D01 | P1 | no app id | `terraform_data.registration` count 0; `registered == false` | TFT (existing, re-run) |
| P5-GE-D02 | P0 | apply with app id `galla-app_1`, engine `projects/galla-demo-123/locations/asia-south1/reasoningEngines/123` | stub called once; cwd = `agent_dir`; argv exactly `deploy/register_gemini_enterprise.py --project galla-demo-123 --location global --app-id galla-app_1 --reasoning-engine projects/galla-demo-123/locations/asia-south1/reasoningEngines/123 --display-name "Galla Assistant"` (display name is **one** argument); static: the command text has no `${var.` | TF-GE |
| P5-GE-D03 | P1 | second apply with the same inputs; then `display_name="Galla Helper"` | first: no new call (count 1); second: replaced, called again (count 2) | TF-GE |
| P5-GE-D04 | P1 | real script, dry run, same arguments | in `voice-book-keeper-agent-test` (`--network none`, script from the image's `/agent`): exit 0; prints url `https://discoveryengine.googleapis.com/v1alpha/projects/galla-demo-123/locations/global/collections/default_collection/engines/galla-app_1/assistants/default_assistant/agents`; `location=us` → host `us-discoveryengine.googleapis.com` | DKR |
| P5-GE-D05 | P2 | `terraform destroy` after D02 | stub not called (no destroy provisioner); matches README "remove in the console" | TF-GE |
| P5-GE-N01 | P0 | `app_id`: `x; rm -rf /`, `$(id)`, `` `id` ``, `a b`, `APP`, 64 chars, `-a` | `expect_failures = [var.app_id]` (`command = plan`); 63 chars accepted | TFT |
| P5-GE-N02 | P0 | `display_name`: `Galla"; id; "`, `$(id)`, `""`, 65 chars, `Galla\nX`, `गल्ला` | `expect_failures = [var.display_name]` (`command = plan`). Report note: display names are ASCII-only by design | TFT |
| P5-GE-N03 | P1 | `python = "true; touch $S/pwned"`, apply | apply fails (`… not found`); `$S/pwned` does not exist | TF-GE |
| P5-GE-N04 | P1 | `reasoning_engine`: `…/reasoningEngines/abc`, `projects/P/…` (upper), trailing `/`, `…/123; id` | `expect_failures = [var.reasoning_engine]` | TFT |
| P5-GE-N05 | P1 | `location`: `asia-south1`, `GLOBAL`, `""` | `expect_failures = [var.location]` | TFT |
| P5-GE-N06 | P1 | `GE_STUB_EXIT=1` | apply exits non-zero and shows the stub's stderr; `terraform state show` marks the resource tainted; next apply (stub exit 0) calls the stub again (count 2); no token text in the output | TF-GE |
| P5-GE-N07 | P2 | idempotent registration: engine replaced (new name) or a retry after a tainted apply | the existing agent is updated or reused; no second "Galla Assistant". **[D-101]** (static: the script only POSTs `…/agents`, no lookup/patch) | SH (static) + CLD |

## 12. CB: cloudbuild.yaml and .gcloudignore

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-CB-D01 | P1 | structure (PyYAML) | step ids in order `check-substitutions`, `test-backend`, `test-agent`, `test-frontend`, `build-api`, `build-web`; tests wait only for `check-substitutions`; builds wait for all 3 tests; `images` == the 2 `…/galla-{api,web}:${_TAG}` refs; no `latest`, no `docker push`; `logging: CLOUD_LOGGING_ONLY`; `timeout: 1800s`; test steps use `--target test` | SH |
| P5-CB-D02 | P1 | check-substitutions script emulated (extract the script, replace `${_TAG}`/`${_API_URL}`/`${_REGION}`, `$$`→`$`, run with bash) with `_TAG=70de31796058`, `_API_URL=https://galla-api-123456789.asia-south1.run.app`, `_REGION=asia-south1` | exit 0 | SH |
| P5-CB-D03 | P1 | web build arg | build-web passes `VITE_API_BASE_URL=${_API_URL}`; `frontend/Dockerfile` has `ARG VITE_API_BASE_URL`; `frontend/src/lib/api.ts` reads `import.meta.env.VITE_API_BASE_URL` | SH |
| P5-CB-D04 | P1 | test targets exist | `backend/Dockerfile`, `agent/Dockerfile`, `frontend/Dockerfile` each have a stage `AS test`; the backend's last stage (built without `--target`) is the API server, not `fake-gemini` (ADR-036) | SH |
| P5-CB-D05 | P1 | `.gcloudignore` keeps the build inputs (§0.10) | not ignored by `$S/gci/.gitignore`: `backend/{Dockerfile,go.mod,cmd/server/main.go,internal/config/config.go}`, `agent/{Dockerfile,requirements.txt,requirements-dev.txt,pyproject.toml,galla_agent/agent.py,tests/conftest.py,.env.example}`, `frontend/{Dockerfile,nginx.conf,package.json,package-lock.json,index.html,tsconfig.json,vite.config.ts,vitest.config.ts,src/main.tsx,public/x}` | SH |
| P5-CB-N01 | P0 | `.gcloudignore` excludes secrets and state (§0.10, source must be `$S/gci/.gitignore`) | ignored: `agent/.env`, `backend/.env.local`, `deploy/terraform/envs/demo/terraform.tfvars`, `…/terraform.tfstate`, `…/terraform.tfstate.backup`, `deploy/terraform/envs/demo/.build/x.tar.gz`, `deploy/.venv/x`, `agent/.venv/x`, `frontend/node_modules/x`, `backend/data/store.json`, `.git/HEAD`, `qa/x`, `mobile/x` | SH |
| P5-CB-N02 | P3 | git-ignored data/secret patterns also excluded from upload (gcloud ignores `.gitignore` once a `.gcloudignore` exists): `data/x`, `x.db`, `x.sqlite3`, `x.log`, `docker-compose.override.yml`, `docker-compose.local.yml`, `x.local`, `coverage/x` | ignored by `$S/gci/.gitignore`. **[D-111]** (fails today with the throw-away repo) | SH |
| P5-CB-N03 | P0 | `_TAG`: `""`, `latest`, `-x`, `a b`, 129 chars | exit 1 with "_TAG must be a commit tag" | SH |
| P5-CB-N04 | P3 | `_TAG`: `Latest`, `LATEST` | exit 1. **[D-105]** | SH |
| P5-CB-N05 | P3 | `_TAG = x" ]] || true; echo PWN; [[ "a` | exit 1 and `PWN` not printed. **[D-105]** | SH |
| P5-CB-N06 | P1 | `_API_URL`: `""`, `http://x`, `https://x/path`, `https://`, `https://u@x`, `https://x:443` | exit 1 with "_API_URL must be https://host" | SH |
| P5-CB-N07 | P3 | `_REGION`: `""`, `us central1`, `asia-south1;x` | exit 1. **[D-105]** | SH |

## 13. MK: deploy/Makefile

Runs: `make -n` for `cloud-up` and other cloud targets; guards and `--eval` introspection for real with the stub PATH and the `env -u …` wrapper (§0.5); repo-unchanged check (§0.11) after every real run. `$P` = `PROJECT=galla-demo-123`. The working tree is dirty during QA (real condition).

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-MK-D01 | P3 | `make -C deploy` | prints the header help, exit 0, no stub call | SH |
| P5-MK-D02 | P0 | `TF_VAR_agent_password=<needle> make -n cloud-up $P ALLOW_DIRTY=1` | commands in order: bootstrap `init`, `apply … -var state_bucket=galla-demo-123-galla-tfstate`; demo `init -reconfigure -backend-config=bucket=galla-demo-123-galla-tfstate`; infra `apply` with the 4 `-target`s; `gcloud projects describe` + `gcloud builds submit … --substitutions=_REGION=asia-south1,_REPO=$repo,_TAG=<T>,_API_URL=https://galla-api-$number.asia-south1.run.app`; deploy `apply … -var image_tag=<T> -var python=<repo>/deploy/.venv/bin/python`; smoke. Same `<T>` in images and deploy; no `-auto-approve`; the needle appears nowhere. Observation (record): `-var region=$(REGION)` always overrides a `region` set in `terraform.tfvars` | SH |
| P5-MK-D03 | P1 | guards pass | `guard-project $P` exit 0 silent; `guard-password` with the env var exit 0; `guard-clean ALLOW_DIRTY=1` exit 0; `guard-tools` with stubs for all 4 tools exit 0; no stub call | SH |
| P5-MK-D04 | P1 | tag rules | `DIRTY=` (clean simulated): tag == 12-char `git rev-parse --short=12 HEAD`; dirty + `ALLOW_DIRTY=1`: tag matches `^<commit>-dirty-[0-9]{14}$` and passes the Terraform and cloudbuild tag rules (checked via `make -n deploy` text) | SH |
| P5-MK-D05 | P2 | `AUTO_APPROVE=1` | `-auto-approve` on bootstrap, infra, deploy, cloud-down (`-n`) | SH |
| P5-MK-D06 | P1 | `make -n cloud-down $P` | one `terraform -chdir=…/envs/demo destroy -input=false -var project_id=… -var region=…`; nothing for bootstrap; no `-auto-approve` | SH |
| P5-MK-D07 | P2 | `make -n venv` | `python3 -m venv …/deploy/.venv` and `pip install --quiet httpx==0.28.1`; `deploy/.venv` not created | SH |
| P5-MK-D08 | P2 | `make -n -j4 cloud-up …` | same order as D02 | SH |
| P5-MK-N01 | P0 | `PROJECT` unset, `Galla`, `a`, `galla_demo`, 31 chars, `galla-demo-` for each of `bootstrap infra images deploy smoke cloud-down cloud-up` (real, stub PATH) | exit 2, "Set PROJECT=<google cloud project id>", `calls.log` empty | SH |
| P5-MK-N02 | P2 | `make guard-project PROJECT='x" ]] \|\| true; touch $S/inj; [[ "a'` | exit 2 and `$S/inj` not created. **[D-91] verified** (the payload runs, then the guard fails) | SH |
| P5-MK-N03 | P2 | `make bootstrap $P REGION='asia-south1;touch $S/inj2'` (real, stub PATH); `make -n images $P ALLOW_DIRTY=1 REGION='us central1'` | real run: exit 2 from a guard, no `$S/inj2`, `calls.log` empty; `-n`: exit 2 or no unquoted `us central1` / `;` in any rendered line. **[D-91] verified** (`make -n images` renders `_REGION=asia-south1;id` unquoted) | SH |
| P5-MK-N04 | P2 | `TAG`, `STATE_BUCKET`, `PYTHON` overridden with `;touch $S/inj3` or a space, and `TAG=''`, `TAG='a b'`, on `images` and `deploy` (real, stub PATH, password set, `ALLOW_DIRTY=1`) | exit 2 from a guard before any stub call; no `$S/inj3`. **[D-91]**, **[D-115]** | SH |
| P5-MK-N05 | P0 | `TF_VAR_agent_password` unset or empty for `infra`, `deploy`, `cloud-down`, `cloud-up` | exit 2 "Export TF_VAR_agent_password …", `calls.log` empty | SH |
| P5-MK-N06 | P3 | `make guard-password TF_VAR_agent_password=x` (command line) | exit 2. **[D-94] verified** (exit 0 today) | SH |
| P5-MK-N07 | P0 | the password is never on a command line | `grep -n TF_VAR_agent_password deploy/Makefile` hits only comments, `guard-password` and the `smoke` env prefix; `make -n` output of every target has no needle | SH |
| P5-MK-N08 | P0 | dirty tree, no `ALLOW_DIRTY` | `make guard-clean` and `make cloud-up $P` (real, stub PATH, password set) exit 2 "Uncommitted changes…" before any stub call | SH |
| P5-MK-N09 | P2 | `AUTO_APPROVE=0`, `AUTO_APPROVE=false`, `ALLOW_DIRTY=0` | treated as off: no `-auto-approve` (`-n`); `guard-clean` exit 2. **[D-92] verified** | SH |
| P5-MK-N10 | P2 | one tag per run (R12a): `date` shim in PATH that returns a new second on every call | in `make -n cloud-up $P ALLOW_DIRTY=1`, the tag in the `images` sub-make's `--substitutions=…_TAG=` and in the `deploy` sub-make's `-var image_tag=` are equal, and equal to the tag passed on both sub-make command lines. **[D-93] verified** (recursive `$(shell date …)`) | SH |
| P5-MK-N11 | P2 | `make deploy $P` alone in the dirty tree without `ALLOW_DIRTY` (README's GE step) (R12b) | accepted outcome A: real run (stub PATH, password set) exits 2 before any stub call (`calls.log` empty). Accepted outcome B: `make -n deploy $P` renders `-var image_tag=` equal to the last built tag (e.g. a tag file written by `images`). Never a new `<commit>-dirty-<now>` tag. **[D-93] verified** (today: no guard, new timestamp tag) | SH |
| P5-MK-N12 | P1 | `guard-tools` with one of `terraform`, `gcloud`, `python3`, `curl` missing from PATH | exit 2 "<tool> not found on PATH". Record row (P3): `images` and `deploy` alone do not depend on `guard-tools` | SH |
| P5-MK-N13 | P2 | `ROOT=$S/nogit` (not a git repo: empty commit) on `make -n deploy`/`images` | no `-var image_tag=` with an empty value and no `_TAG=` empty or `-dirty-…` only; real run exits 2 (see MK-N18). **[D-115]** | SH |
| P5-MK-N14 | P2 | `make smoke` uses the deployed agent settings | smoke gets `SMOKE_EMAIL`/`SMOKE_SHOP` from Terraform (`agent_email`, `shop_id`), and `make smoke` without the password fails instead of passing with the login checks skipped. **[D-103]** | SH (static, `-n`) |
| P5-MK-N15 | P2 | `make images` when `terraform output` fails (Q-4, R5): `ALLOW_DIRTY=1`, `$P`, `env -u AUTO_APPROVE`; PATH asserted per §0.5; stubs: `terraform init` → 0, `terraform output -raw build_service_account` → exit 1, `gcloud projects describe` → prints `123456789`, any `gcloud builds` → log + exit 99 | exit ≠ 0; `calls.log` holds `init`, `projects describe`, `output -raw build_service_account` in that order; **no** `builds submit` | SH (stub run) |
| P5-MK-N16 | P3 | deploy URL check compares v2 `uri` (hash form) with `https://galla-api-<number>.<region>.run.app` | warning only on a real mismatch. **[D-107]** | CLD |
| P5-MK-N17 | P2 | `cloud-down` with a non-empty data bucket and `allow_data_loss=false` | destroy finishes cleanly with the bucket kept, or the README states the real behaviour; `allow_data_loss=true` takes effect without a separate apply. **[D-106]** | CLD |
| P5-MK-N18 | P2 | empty or garbage tag on `deploy`: `make -n deploy $P TAG=`, `TAG='a b'`, `ROOT=$S/nogit`; real `make deploy $P TAG=` (stub PATH, password set) | real run: exit 2 from a tag guard before any stub call; no rendered line ever contains `-var image_tag=` with an empty value (which would plan the destruction of both services, the engine and the registration). **[D-115]** | SH |

## 14. SMK: deploy/smoke.sh

Every STK run: `env -u …` wrapper (§0.5), `TMPDIR=$S/tmp` (empty before), `$S/shim` first in PATH. The `curl` shim writes its argv to `$S/argv.log` and the contents of every referenced file (`--data-binary @f`, `-H @f`) to `$S/files.log`, then execs the real curl; the `python3` shim logs argv to `argv.log` (R12g). `$S/smoke_stub.py` serves scripted answers on `127.0.0.1:<random>`. Repo-unchanged check (§0.11) after the group.

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-SMK-D01 | P0 | local stack: `API_URL=http://localhost:8080 WEB_URL=http://localhost:5173 EXPECT_GEMINI=fake SMOKE_PASSWORD=demo1234` | exit 0; exactly 8 `PASS` lines in order (api healthz, gemini mode `fake`, web healthz, web `/`, no-token refused, login, customerDues, other shop FORBIDDEN); last line `smoke: all checks passed` | STK |
| P5-SMK-D02 | P1 | without `SMOKE_PASSWORD` | 5 PASS + `SKIP  login and read (SMOKE_PASSWORD not set)`, exit 0 | STK |
| P5-SMK-D03 | P2 | without `WEB_URL` | `SKIP  web (WEB_URL not set)`, exit 0 | STK |
| P5-SMK-D04 | P2 | `API_URL=http://localhost:8080/`, `EXPECT_GEMINI=any` | exit 0; URLs in `argv.log` have no `//healthz` or `//graphql` | STK |
| P5-SMK-D05 | P0 | read-only | `argv.log` URLs: GET api `/healthz`, GET web `/healthz` and `/`, POST `/graphql` ×4; `files.log` bodies: 3× the `customerDues` query (no token, `shop-1`, `smoke-other-shop`) and 1× the `login` mutation, no other operation; `customerDues(shop-1)` snapshot identical before/after | STK |
| P5-SMK-D06 | P1 | temp files | during the run the temp dir is mode 700; after pass, fail and usage-error runs `$S/tmp` is empty | STK |
| P5-SMK-N01 | P1 | usage errors: `API_URL` unset, `localhost:8080`, `ftp://x`, `http://x/graphql`, `http://x?a=1`, `http://u:p@x`, bad `WEB_URL`, `EXPECT_GEMINI=mock`, `SMOKE_SHOP` `../x` / `a b` / 65 chars, `SMOKE_TIMEOUT` `0` / `abc` / `1000` / `-1` / `1.5`; PATH without curl; PATH without python3 | exit 2, one `smoke: …` line on stderr naming the variable, `argv.log` has no curl call | STK |
| P5-SMK-N02 | P3 | `http://localhost:99999`, `http://localhost:0` | exit 2 usage. **[D-104]** | STK |
| P5-SMK-N03 | P1 | unreachable `http://127.0.0.1:9`, `SMOKE_TIMEOUT=2` | exit 1; `FAIL  api /healthz (HTTP 000)`; < 30 s. **[D-102] verified** (prints `HTTP 000000`) | STK |
| P5-SMK-N04 | P0 | `EXPECT_GEMINI=google` (default) against the local fake stack | exit 1; `FAIL  api gemini mode is 'fake', expected 'google'` | STK |
| P5-SMK-N05 | P0 | stub `/healthz` = `{"status":"ok","gemini":"google","mock":true}`, `EXPECT_GEMINI=any` | `FAIL  api runs the offline mock (ADR-036 …)`, exit 1 | STK |
| P5-SMK-N06 | P1 | stub `/healthz` 200 non-JSON; 500 | `FAIL  api /healthz (HTTP …)` and gemini mode `unknown` FAIL; exit 1; no traceback | STK |
| P5-SMK-N07 | P0 | stub answers GraphQL without a token with data | `FAIL  graphql without a token was not refused`, exit 1 | STK |
| P5-SMK-N08 | P0 | wrong password on the local stack (`SMOKE_PASSWORD=QA-P5-Needle-pw-7f3a9c`) | `FAIL  login as owner@mondal.store (HTTP 200, UNAUTHENTICATED)`; no dues checks; exit 1; `grep -c` needle in stdout, stderr and `argv.log` = 0 (it appears only in `files.log`, inside the login body) | STK |
| P5-SMK-N09 | P0 | stub: login returns `QA-P5-TOKEN-needle-41d2`; other shop answered with data | `FAIL  another shop was not refused (got '')`, exit 1; `grep -c` token needle in stdout, stderr and `argv.log` = 0; in `files.log` it appears only in `Authorization:` header contents | STK |
| P5-SMK-N10 | P1 | stub: `customerDues` returns `errors` or a non-list | `FAIL  customerDues of shop-1 …`, exit 1 | STK |
| P5-SMK-N11 | P1 | stub sleeps 5 s, `SMOKE_TIMEOUT=1` | every check FAILs, exit 1, runtime < 15 s | STK |
| P5-SMK-N12 | P1 | web stub: `/` 200 without `<html`; `/healthz` 404 | `FAIL  web / (HTTP 200)` / `FAIL  web /healthz (HTTP 404)`, exit 1 | STK |
| P5-SMK-N13 | P1 | password `p"a\ss$(id)wörd`, email `a"b@c` | the stub receives exactly these strings in the JSON variables; no command substitution; login PASS | STK |
| P5-SMK-N14 | P2 | stub `/healthz` answers 302 to another host | not followed; FAIL; exit 1 | STK |
| P5-SMK-N15 | P3 | SIGINT during a slow stub request | process ends; `$S/tmp` empty | STK |
| P5-SMK-N16 | P2 | `SMOKE_PASSWORD` empty | (record) exit 0 with login checks skipped; the cloud run is covered by MK-N14 | STK |

## 15. CHK: check.sh and harness safety

Negative CHK cases run `bash $S/tree/deploy/check.sh` on the scratch tree with one deliberate fault each.

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-CHK-D01 | P0 | `make -C deploy check` on the repo | `ok fmt`; `ok <root>: validate` ×9; `ok tflint`; `ok bash -n` ×2; `ok shellcheck`; `ok cloudbuild.yaml structure`; every `FAIL <root>: test` line maps to TFT-D runs of open defects only (R7a); exit 0 once those are fixed or deferred | SH |
| P5-CHK-D02 | P1 | the run does not change the repo (R3) | §0.11 before/after identical | SH |
| P5-CHK-N01 | P1 | PATH without `tflint` (or `terraform`) | exit 2, `check: tflint not found on PATH`, nothing run | SH |
| P5-CHK-N02 | P1 | scratch: mis-formatted `.tf` | `FAIL  fmt …`, other checks still run, exit 1 | SH |
| P5-CHK-N03 | P1 | scratch: a failing assertion in a test | `FAIL  <root>: test` with the tail of the output, exit 1 | SH |
| P5-CHK-N04 | P1 | scratch: cloudbuild image `:latest`; build-web without `test-frontend` in `waitFor`; logging removed | `FAIL  cloudbuild.yaml` with the matching problem line, exit 1 | SH |
| P5-CHK-N05 | P2 | scratch: syntax error in `smoke.sh` | `FAIL  bash -n smoke.sh`, exit 1 | SH |
| P5-CHK-N06 | P3 | coverage gap | (record) Makefile recipe text is not linted (how D-91 got through) | SH (static) |
| P5-CHK-N07 | P0 | **GE apply safety (R13)**: static scan of every `deploy/terraform/**/tests/qa_p5_*.tftest.hcl` and `qa/p5/deferred/*.tftest.hcl` | no `run` sets a non-empty `app_id` / `gemini_enterprise_app_id` (in the run or inherited from a file-level `variables {}`) without an explicit `command = plan`; otherwise FAIL and the harness refuses to start G1 | SH |

## 16. LEAK: secrets in plan, state, logs, git, archive, docs

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-LEAK-N01 | P0 | demo full-deploy apply with the password needle, `terraform test -verbose` | needle absent from all output; `secret_data` shown as `(sensitive value)`; the generated JWT never printed | TFT-V |
| P5-LEAK-N02 | P0 | files written by all QA runs | `grep -rl QA-P5-Needle-pw-7f3a9c deploy/ agent/` (incl. ignored `.build/`, `.terraform/`) finds nothing | SH |
| P5-LEAK-N03 | P0 | outputs | `envs/demo/outputs.tf` and module outputs expose no `secret_data`, `agent_password` or `random_password` value (static) | SH |
| P5-LEAK-N04 | P0 | git ignores secret-bearing files | `git check-ignore -q` succeeds for `deploy/terraform/envs/demo/terraform.tfvars`, `bootstrap/terraform.tfvars`, `*.tfstate`, `*.tfstate.backup`, `envs/demo/.build/x`, `deploy/.venv/x`, `agent/.env`; fails for both `terraform.tfvars.example` | SH |
| P5-LEAK-N05 | P1 | `set -x` in `images` prints only project, region, repo, tag, URL | `make -n images` text; static | SH |
| P5-LEAK-N06 | P1 | the GE script never takes a token on its argv; error text redacts it | static: `send()` puts the token only in a header; GE-D02 argv has no token | SH |
| P5-LEAK-N07a | P1 | **P5 gate (Q-1, R8)**: static grep of `deploy/terraform/README.md`, `deploy/Makefile`, `deploy/terraform/envs/demo/terraform.tfvars.example`, `deploy/terraform/envs/demo/variables.tf` | no text tells the operator to use the seeded/demo owner password (`demo1234`, "seeded owner password", "demo seed") as `TF_VAR_agent_password` or any cloud secret; `demo1234` appears only in the **local-stack** smoke example (README local section, `smoke.sh:9`); README "Known limits" names D-108: the cloud deploy needs a non-published password, the backend seed must come from the environment (Lane A), required before P7. **[D-108a]** (fails today: README:39, Makefile:3) | SH (static) |
| P5-LEAK-N07b | P1 | **Lane A dependency, P7 entry criterion; not part of P5 pass/fail; reported as BLOCKED until Lane A lands** | once the backend reads the seed owner password from the environment: Terraform sets it on `galla-api` from Secret Manager (`secret_env`, never plain `env`), and `agent_password = "demo1234"` is refused at plan (`expect_failures = [var.agent_password]`). Runs live in `qa/p5/deferred/qa_p5_leak_seed.tftest.hcl` (§0.12). **[D-108b]** | TFT (deferred) |

## 17. RES: ADR-002 residency and ADR-036 honesty

"Warning" = a Terraform `check` block that names ADR-002; asserted with `expect_failures = [check.<name>]` (the plan succeeds). "No warning" = the same run without `expect_failures` passes. The final region choice is made in P9 (Q-2).

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-RES-D01 | P0 | defaults, full deploy | every location is `asia-south1`: state bucket, data bucket, repository, both services, secret replica, Agent Engine region, `GEMINI_LOCATION`; no ADR-002 warning | TFT-V |
| P5-RES-D02 | P0 | backend started with exactly the Terraform env (`GOOGLE_CLOUD_PROJECT=galla-demo-123`, `GEMINI_LOCATION=asia-south1`, both model ids, `DATA_DIR=data`, a 48-char `JWT_SECRET`) | `docker run -d --rm --network none --tmpfs /app/data:uid=10001,gid=10001 voice-book-keeper-backend:latest` (no `-v`), then `docker exec … wget -qO- http://127.0.0.1:8080/healthz` → `status=ok`, `gemini=google`, `mock=false`; container stopped (auto-removed) | DKR |
| P5-RES-D03 | P1 | cloud smoke asserts real Gemini | `make -n smoke` sets no `EXPECT_GEMINI`, so smoke.sh's default `google` applies | SH |
| P5-RES-D04 | P2 | README region notes (Q-2) | README states: all resources in `asia-south1`; any other region gives a warning and is an exception to record; `agent_engine_region` is confirmed in P9. **[D-96]** (doc part) | SH (static) |
| P5-RES-N01 | P0 | `gemini_location`: `global`, `GLOBAL`, `"asia-south1 "` | `expect_failures = [var.gemini_location]` (error) | TFT |
| P5-RES-N02a | P1 | `region = us-central1`; `gemini_location = us-central1`; each also with `asia-south2` | plan **succeeds** with an ADR-002 warning (`expect_failures = [check.<name>]`); `asia-south1` gives no warning. **[D-96]** (no warning today) | TFT-D |
| P5-RES-N02b | P1 | `agent_engine_region`: `global`, `bad region`, `Asia-South1` → error; `us-central1` → warning; `""` and `asia-south1` → no warning; `asia-south2` → no error (warning optional) | errors via `expect_failures = [var.agent_engine_region]`; warning via `[check.<name>]`. **[D-96]** (no validation today: `global` passes) | TFT-D |
| P5-RES-N03 | P2 | Gemini Enterprise app location (Q-3, R10) | README documents that the GE app location is `global`, `us` or `eu` (no Indian location), that conversations through Gemini Enterprise therefore leave India, and that this is a stated ADR-002 exception in the style of ADR-005. Not a blocker. **[D-110]** (README silent today) | SH (static) |
| P5-RES-N04 | P1 | bootstrap `region = us-central1` (the state bucket holds the secrets) | plan succeeds with an ADR-002 check-block warning; `asia-south1` gives none. **[D-96]** | TFT-D |

## 18. PAR: Terraform rules vs the agent's and backend's start-up rules

Rule: every value Terraform accepts must also pass the start-up check of the program that reads it.

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-PAR-D01 | P1 | table of values for `shop_id`, `agent_model`, `agent_email`, `agent_password`, `GALLA_API_URL` (incl. all values of ENV-N06…N08, AE-N05/N06 and the accepted boundaries) | for each value Terraform accepts, `config.load({...})` in `voice-book-keeper-agent-test` (`--network none`, table on stdin) raises no `ConfigError`. Today fails only for `https://h:0` / `:99999` (**[D-98]**) | TFT + DKR |
| P5-PAR-D02 | P3 | backend values: `gemini_audio_model`, `gemini_text_model`, `gemini_location` | every Terraform-accepted value passes the backend's `modelRe`/`locationRe`. Fails for model ids (**[D-97]**) | SH (regex comparison) |

## 19. DOC (record only) and CLD

| ID | Pri | Case | Expected result | Level |
|---|---|---|---|---|
| P5-DOC-D01 | P3 | §2.2 Terraform comment rule | every `resource`/`data` block has a purpose comment directly above it or is named in the file header; every variable description has an example (`e.g.`) or the allowed values. Record-only (listed in the report, not pass/fail): today 14 descriptions without `e.g.` and 6 blocks relying on the file header | SH (static, record) |

**CLD (verified in P7/P9, record only):** Agent Engine source deploy with only `requirements.txt` (does it need `google-cloud-aiplatform[agent_engines]`?); Agent Engine availability in `asia-south1`; model region used by ADK inside Agent Engine; Agent Engine custom-SA roles, which identity reads `secret_env` (runtime SA or the Reasoning Engine service agent) and whether the service agent needs `actAs` on `galla-agent` (input to D-95's fix); GE registration API body (v1alpha) and idempotency (GE-N07); v2 `uri` vs deterministic URL (MK-N16, D-107); GCS FUSE rename of `store.json`; revision overlap on the bucket (RUN-N09, D-117); `cloud-down` with a non-empty bucket (MK-N17, D-106); bootstrap on a second machine (BOOT-N05, D-109).

---

## 20. Suspected defects (severities per review §3)

| ID | Pri | Status | Where | Finding |
|---|---|---|---|---|
| D-91 | P2 | verified | `Makefile` | Make variables pasted unquoted into recipe text; `PROJECT` is validated inside that text, so a crafted value runs before the guard fails; `REGION`, `STATE_BUCKET`, `TAG`, `PYTHON` never validated. |
| D-92 | P2 | verified | `Makefile` | `AUTO_APPROVE`/`ALLOW_DIRTY` on for any non-empty value (`AUTO_APPROVE=0` → `-auto-approve`, also on `cloud-down`). |
| D-93 | P2 | verified | `Makefile` | Recursive `TAG` with `$(shell date)`; `make deploy` alone in a dirty tree / after a new commit deploys a tag with no image. |
| D-94 | P3 | verified | `Makefile` | `TF_VAR_agent_password` on the make command line passes the guard. |
| D-95 | P1 | static | `modules/iam` | `agent` and `build` have project-wide `storage.objectViewer` (data bucket + state bucket with secrets). **P5 blocker.** |
| D-96 | P1 | static | `envs/demo`, `bootstrap` vars, README | No ADR-002 warning outside `asia-south1`; `agent_engine_region` unvalidated (`global` passes); README silent on the region rule. **P5 blocker** (the `global` hole). |
| D-97 | P3 | static | `envs/demo` vars | Gemini model ids not validated; the backend refuses bad ones at start-up. |
| D-98 | P3 | static | `modules/agent_engine` | URL rule accepts port 0 / > 65535. |
| D-99 | P2 | in scope; trigger shown by the test | `agent_engine` + `envs/demo` | `filebase64(output_path)` reads a missing/stale file when the data source is deferred (pending `module.secrets` changes: direct full apply, password rotation). |
| D-100 | P2 if reproduced | suspected (AE-D03 decides) | `modules/agent_engine` | Archive may not be deterministic (gzip/tar header time). |
| D-101 | P2 | static | `gemini_enterprise` + script | Registration not idempotent; duplicates after retry or engine replacement. |
| D-102 | P3 | verified | `smoke.sh:62` | `HTTP 000000` on connection failure. |
| D-103 | P2 | static | `Makefile` smoke | Default email/shop instead of Terraform values; no password → passes with auth checks skipped. |
| D-104 | P3 | static | `smoke.sh:35` | Port 0/99999 accepted (exit 1, not 2). |
| D-105 | P3 | static | `cloudbuild.yaml` | Substitutions spliced into bash; `Latest` passes; `_REGION` not validated. |
| D-106 | P2 | static, CLD | storage + `cloud-down` + README | Non-empty bucket makes destroy fail half-way; `allow_data_loss` needs an apply first. |
| D-107 | P3 | CLD | `Makefile` deploy | URL warning always prints (v2 `uri` is the hash form). |
| D-108 | P1 | static | README:39, Makefile:3; backend seed `main.go:1195-1199` | (a) **P5 blocker**: docs tell the operator to reuse the seeded password as the cloud secret (LEAK-N07a). (b) **Lane A dependency, P7 entry criterion**: seed from the environment, Terraform wires it and refuses `demo1234` (LEAK-N07b, deferred). |
| D-109 | P3 | CLD | bootstrap | Local state only: HTTP 409 on a second machine; document "run once; import elsewhere". |
| D-110 | P2 (doc) | static | README | GE `global` location not documented as an ADR-002 exception. Not a blocker. |
| D-111 | P3 | static (R2 case) | `.gcloudignore` | Misses git-ignored data/secret patterns. |
| D-112 | P3 | static | bucket rules | Names containing `google` pass validation. |
| D-113 | P3 | static | `envs/demo` | GE inputs only validated once `image_tag` is set. |
| D-114 | P3 | static | `modules/cloud_run` | Accepts `:latest`, `data_bucket=""`, duplicate env/secret keys. |
| D-115 | P2 | static | `Makefile` | Empty `TAG` (outside git, or `TAG=`) renders `-var image_tag=` → plans destruction of services, engine, registration; with `AUTO_APPROVE=1` nothing asks. |
| D-116 | P3 | suspected | `modules/agent_engine` | A `*.py` symlink in `galla_agent/` packs its target. |
| D-117 | P2 | suspected (static + CLD) | `envs/demo/main.tf:63`, `cloud_run/main.tf:28-31` | `max_instance_count = 1` is per revision; two writers on `store.json` during a rollout. |

Blocking for the P5 QA pass: **D-95, D-96, D-108a** (P1). P2: fix or waive in the report. P3: backlog (runs move to `qa/p5/deferred/`). D-108b: recorded as a P7 entry criterion.

## 21. Decisions applied (from review §4)

| Q | Decision | Effect |
|---|---|---|
| Q-1 | Not a P5-gate blocker as a whole; P1, must be fixed before P7. P5 docs must not tell users to reuse `demo1234`; once the backend seeds from the environment, the deployment must not ship a published password. | LEAK-N07a (gate), LEAK-N07b (deferred, P7 entry) |
| Q-2 | `region`, `gemini_location` = `asia-south1`; other regions = visible check-block warning; `agent_engine_region` regional only (never `global`). Final in P9. | RES-N02a, RES-N02b, RES-N04, RES-D04, ENV-D06 |
| Q-3 | GE location is a documented exception, not a blocker; must be in the README. | RES-N03 |
| Q-4 | `make images` with stubbed `terraform`/`gcloud` allowed under R5. | MK-N15 |
| Q-5 | QA files in `<root>/tests/qa_p5_*.tftest.hcl` and `qa/p5/*.sh`; a higher test count is fine. | §0.1, §0.12 |

## 22. Case count

| Area | Default | Negative | Total |
|---|---|---|---|
| BOOT | 3 | 5 | 8 |
| ENV | 11 | 15 | 26 |
| IAM | 2 | 5 | 7 |
| AR | 1 | 2 | 3 |
| STO | 3 | 4 | 7 |
| SM | 3 | 3 | 6 |
| RUN | 5 | 9 | 14 |
| AE | 5 | 12 | 17 |
| GE | 5 | 7 | 12 |
| CB | 5 | 7 | 12 |
| MK | 8 | 18 | 26 |
| SMK | 6 | 16 | 22 |
| CHK | 2 | 7 | 9 |
| LEAK | 0 | 8 | 8 |
| RES | 4 | 5 | 9 |
| PAR | 2 | 0 | 2 |
| DOC | 1 | 0 | 1 |
| **Total** | **66** | **123** | **189** |
