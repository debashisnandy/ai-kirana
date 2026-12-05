# P5 Infrastructure as code: review of the QA test plan (step 2 of the QA gate)

| Item | Value |
|---|---|
| Plan reviewed | `qa/p5/test-plan.md` v1 (179 cases: 64 default, 115 negative; 26 suspected defects D-91 … D-116; questions Q-1 … Q-5). The case count was checked against the tables and is correct. |
| Checked against | execution-plan §2.1–§2.4 and P5 (task table, `cloud-up` steps, exit gate); `deploy/terraform/README.md`; `architecture.md` ADR-002, ADR-026, ADR-030, ADR-036 (and ADR-005 as the pattern for a documented exception); code: `deploy/{Makefile,smoke.sh,check.sh,cloudbuild.yaml}`, `.gcloudignore`, `.gitignore`, `deploy/terraform/**` (incl. the existing `tests/*.tftest.hcl`), `agent/galla_agent/config.py`, `agent/deploy/register_gemini_enterprise.py`, `backend/internal/config/config.go`, `backend/cmd/server/main.go` (seed) |
| Main-agent decisions applied | Q-1 … Q-5 as given to the review (§4) |
| How it was checked | Reading only, plus two harmless probes: `git check-ignore -v --no-index` (no write) and a listing of the scratch plugin caches. No terraform, make, docker or cloud command was run. |
| **Verdict** | **CHANGES REQUESTED.** The plan is thorough and its expected behaviour is right in most places. But a few cases cannot fail as written (shared mock identities, `.gitignore` bleeding into the `.gcloudignore` emulation, an untracked-directory blind spot), the Q-1 and Q-2 decisions change several expectations, and the defect cases would leave `make check` permanently red. A second review round only has to check R1–R14 below. |
| Defects | 26 suspected + 1 new (**D-117**). **CONFIRMED 25** (5 with a changed severity, 1 conditional on the probe), **NOT A DEFECT 0**, **SUSPECTED (decided by the test) 2** (D-99 scope, D-100). |
| Blocking for the P5 QA pass | **P1:** D-95, D-96, D-108 part (a). D-108 part (b) is P1 but depends on Lane A and is a **P7 entry criterion**, not a P5-gate blocker (Q-1). P2 defects: fix or waive in the report. P3 defects: backlog. |

## 1. Summary of findings

1. **The expected behaviour is right in substance.** The §2 summaries match the code's intent, the README and the ADRs:
   - least privilege, one service account per workload;
   - private, versioned state and data buckets, with only `audio/` expiring after 30 days (ADR-030);
   - Mumbai everywhere (ADR-002), and real Gemini in the cloud (ADR-036);
   - the password comes from the environment only and is never printed;
   - a deterministic, allow-listed agent archive;
   - `cloud-up` runs in order and asks before every apply.

   The safety rules in §0 fit this environment: scratch only, the stub `PATH` with an abort check, no apply outside `terraform test`, needles, a read-only stack, and only existing images. The plugin caches in §0.3 already exist in the scratchpad (`tfcache` holds google 8.12.0, and `tflint-plugins` exists), so no provider download is needed.
2. **Some cases cannot fail as written.**
   - **The mocked identities are shared.** `demo.tftest.hcl` gives every `google_service_account` the same `email`/`id` (`sa@galla-demo-123…`), and both Cloud Run services the same `uri`. If the QA files copy this (the plan's ENV setup says "same `mock_provider` defaults"), the following checks pass even when the wiring is wrong: "SA = api email", "SA = agent email", "`GALLA_API_URL` == the api uri", "only api reads the bucket" and "jwt only for api". This affects ENV-D01, D03, D04, D05, IAM-N03, IAM-N05 and RES-D01 (R1).
   - **The `.gcloudignore` emulation also reads the repo's `.gitignore`.** Probe: `git -c core.excludesFile=.gcloudignore check-ignore -v --no-index foo/data/x x.log docker-compose.override.yml coverage/x` matches all four through **`.gitignore`** lines 46, 53, 64 and 23. So CB-N02 (D-111) passes on today's code, and CB-N01 cannot tell which file excluded a path (R2).
   - **CHK-D02 has a blind spot.** `git status --porcelain` collapses the untracked `deploy/` and `agent/…` trees into one `??` line each, so a changed lock file or a written file inside them is not visible (R3).
   - **ENV-D09 does not prove what it claims.** With `-var-file=terraform.tfvars.example` on a QA file whose `variables {}` block sets the same names, the file-level values win. The example values are then never validated (R4).
   - **MK-N15 would fail for the wrong reason.** With §0.5's stubs (exit 99) and the dirty tree, `make images` stops at `guard-clean` or at `.demo-init`'s `terraform init`, long before `terraform output`. The case passes without reaching the code it is meant to test (R5).
   - **AE-D04 does not check where the module was imported from.** The agent-test image has its own copy of `galla_agent`, so the case must prove the import came from the extracted archive (R6).
3. **The defect cases and `make check`.** Q-5 puts the QA files in `<root>/tests/`, and `check.sh` runs every file there. The [D-nn] runs fail until each defect is fixed, which is fine and is how the gate works. But a P3 defect that is moved to the backlog would keep `make -C deploy check` red forever. And the "TFT / SH" cases that assert on a child-module error (ENV-N10, N11, N13) cannot be written as a passing `run` at all. G1's "expects exit 0" is therefore wrong as written (R7).
4. **Decisions Q-1 … Q-3 change expectations.**
   - **LEAK-N07 (D-108), Q-1.** The plan asks for "`demo1234` refused at plan, and the seed from a secret". That is the Lane A end state. Today it would make every deploy impossible, because the backend hardcodes the seed (`main.go:1195-1199`). Split the case (R8):
     - **(a) P5, gate.** No P5 doc tells users to reuse the seeded password. Today README:39 and Makefile:3 say *"agent's API login (demo: the seeded owner password)"*, which tells the operator to put `demo1234` into Secret Manager on a public service. This part must be fixed in P5.
     - **(b) Lane A dependency, P7 entry.** Once the backend reads the seed password from the environment, Terraform passes it as a Secret Manager env var and refuses `demo1234`.
   - **RES-N02 (D-96), Q-2.** The plan expects "rejected at plan". The decision is: `region` and `gemini_location` = `asia-south1`; anything else is a **visible warning (check block)**, not an error. `agent_engine_region` must be a regional id: `global` and malformed values are errors, and a region outside India is a warning (R9).
   - **RES-N03 (D-110), Q-3.** This is a documented exception in the README, not a blocker (R10).
5. **Severity changes (§3).**
   - **D-95** goes to **P1**. The exposure is to our own identities, not to the public, but the build account runs third-party code (npm and pip installs in the test steps) that could read the state bucket. The fix is small.
   - **D-91** and **D-93** go to **P2**. The operator injects into their own shell, and the wrong tag fails loudly at apply with a work-around (`TAG=`).
   - **D-99** goes to **P2**. It is loud and needs pending changes in `module.secrets`.
   - **D-116** goes to **P3**. It needs write access to the repo.
   - **D-115** goes **up to P2**. `make deploy` outside a git checkout passes `-var image_tag=`, which plans the **destruction** of both services, the engine and the registration (`count = 0`). With `AUTO_APPROVE=1`, the documented unattended mode, this happens without a question.
   - Case priorities must match their defect's priority (R11).
6. **Coverage gaps (§5).** One new suspected defect: **D-117**, two writers on the bucket during a revision rollout (`max_instance_count = 1` applies per revision). New cases are also needed for:
   - the Q-1 doc check;
   - the Q-2 warning checks, including bootstrap;
   - an empty or garbage `TAG` on `deploy`;
   - `_REGION` in `cloudbuild.yaml`;
   - a password rotation that triggers D-99;
   - a static safety guard for any QA run that sets a GE app id;
   - a record-only check of the §2.2 Terraform comment rule.

## 2. Required changes

### 2.1 Rules for the whole plan

| # | Change |
|---|---|
| **R1** | **Distinct mocked identities in QA files.** QA TFT files must not copy `demo.tftest.hcl`'s constant `email`/`id`/`uri` defaults. For `google_service_account`, leave `email`/`id` without defaults, so the mock generates a different value per instance. Then assert equality with `module.iam.emails["api"]`, `["agent"]`, and so on, plus inequality between workloads. For the URLs, keep the api `uri` default (it must pass the agent's `https://host` rule) and give `module.web` a different `uri`, e.g. `override_module { target = module.web outputs = { uri = "https://galla-web-999.asia-south1.run.app", … } }` in a dedicated run, or an equivalent per-module mock. Apply to ENV-D01 (assert `output.build_service_account == module.iam.ids["build"]`, not a regex the mock satisfies by construction), ENV-D03, D04, D05, IAM-N03, IAM-N05 and RES-D01. Add one sanity assertion per file that the api, web, agent and build emails are pairwise different. |
| **R2** | **`.gcloudignore` emulation without `.gitignore`.** Run the check in a throw-away repo: `git init -q $S/gci && cp .gcloudignore $S/gci/.gitignore`, then `git -C $S/gci check-ignore --no-index -v <paths>`. Paths are relative and do not need to exist. Assert that the matching source is `.gitignore` of `$S/gci`, which is the copied `.gcloudignore`. Applies to CB-D05, CB-N01 and CB-N02. With this, CB-N02 fails today as D-111 predicts. |
| **R3** | **File-change detection that sees inside untracked trees.** CHK-D02 and every "does not change the repo" assertion (including MK real runs and the STK runs) use `git status --porcelain --untracked-files=all` **and** a `sha256sum` manifest of `deploy/` and `agent/`. Exclude `.terraform/` and `.build/`, and also confirm that no **new** files appear under them except `envs/demo/.build/galla-agent-source.tar.gz` and the provider symlinks. Before/after must be identical. Add: `deploy/.venv` does not exist after any MK case (the `venv` target would `pip install` from the network into the repo). |
| **R4** | **Examples validated by themselves.** ENV-D09's third part runs in the scratch tree with a dedicated test file. Its only `variables {}` entry is `agent_password` (the needle); everything else comes from `-var-file=terraform.tfvars.example`, with one `command = plan` run and no `expect_failures`. Do the same for bootstrap. Run with `env -u TF_VAR_agent_password` (as for ENV-N05). |
| **R5** | **Stubs per subcommand for MK-N15 (Q-4).** Q-4 allows `make images` with stubbed `terraform`/`gcloud` after the harness asserts that `command -v terraform gcloud` resolve to `$S/stubbin` and that `~/.local/bin` and `~/google-cloud-sdk/bin` are not on `PATH`. The stubs are scripted per subcommand: `terraform init` → 0; `terraform output -raw build_service_account` → exit 1; `gcloud projects describe` → prints `123456789`; any `gcloud builds` → logs and exits 99. Run with `ALLOW_DIRTY=1`, `PROJECT=galla-demo-123`, `env -u AUTO_APPROVE`. Assert all of: exit ≠ 0; `calls.log` holds `init`, `projects describe`, `output -raw build_service_account` in that order; there is **no** `builds submit`. Without the order assertion the case passes because of the guard. |
| **R6** | **Prove the import source.** AE-D04 also prints `galla_agent.__file__` and asserts it starts with `/src/`. Add `-e PYTHONPATH=` so the image's `/agent` copy cannot be found first. |
| **R7** | **Keep `make check` meaningful.** (a) G1's expected result: "exit 0 once every defect that is fixed is fixed; any failing run maps 1:1 to a [D-nn] in the report". (b) Put the [D-nn] runs in their own files, `<root>/tests/qa_p5_defects_<area>.tftest.hcl`, apart from the regression runs, so that an erroring run cannot skip unrelated runs. (c) Cases that assert on a child-module error message (ENV-N10, ENV-N11, ENV-N13, and any case where `expect_failures` cannot address the failing object) are **TFT-S** in the scratch tree, never in a repo `tests/` folder. (d) When the main agent moves a P3 defect to the backlog, QA moves its runs to `qa/p5/deferred/*.tftest.hcl`, run by the harness in the scratch tree, so the repo check returns to green. They are moved, not skipped and not xfailed. |
| **R13** | **GE apply safety in repo `tests/`.** `terraform test` defaults to `command = apply`, and an apply with a non-empty `gemini_enterprise_app_id` / `app_id` runs the **real** `python3 deploy/register_gemini_enterprise.py`. That is a network call, and `gcloud auth print-access-token` runs on this machine. Add an SH case `P5-CHK-N07` (P0): a static scan of every `deploy/terraform/**/tests/qa_p5_*.tftest.hcl` that fails if any run sets a non-empty app id without an explicit `command = plan`. The harness runs it before G1. |
| **R14** | **Harness environment.** Every `make` and `smoke.sh` call runs under `env -u AUTO_APPROVE -u ALLOW_DIRTY -u TAG -u REGION -u STATE_BUCKET -u PYTHON` (set again explicitly where a case needs one). DKR RES-D02 runs with `--rm --network none --tmpfs /app/data:uid=10001,gid=10001` and with **no** `-v` (no compose volume, no writes to the Docker disk beyond the container layer). Fix §0's reference: the [D-nn] list is in §20, not §16. |

### 2.2 Per case

| # | Case(s) | Change |
|---|---|---|
| **R8** | **LEAK-N07 → split (Q-1)** | **LEAK-N07a (P1, P5 gate, D-108a):** static grep of `deploy/terraform/README.md`, `deploy/Makefile`, `deploy/terraform/envs/demo/terraform.tfvars.example` and `deploy/terraform/envs/demo/variables.tf`. Expected: no text tells the operator to use the seeded or demo owner password (`demo1234`, "seeded owner password") as `TF_VAR_agent_password` or as any cloud secret. `demo1234` may appear only in the **local-stack** smoke example (README:60-61, smoke.sh:9). The README "Known limits" names D-108: the cloud deploy needs a non-published password, the backend seed must come from the environment (Lane A), and this is required before P7. Fails today (README:39, Makefile:3). **LEAK-N07b (P1, D-108b, depends on Lane A, P7 entry criterion; not part of the P5 pass/fail; recorded as BLOCKED until Lane A lands):** once the backend reads the seed owner password from the environment, Terraform sets it on `galla-api` from Secret Manager (`secret_env`, never plain `env`), and `agent_password = "demo1234"` is refused at plan (`expect_failures = [var.agent_password]`). Its TFT run lives in `qa/p5/deferred/` (R7d) until then. Remove "Question Q-1" from the case. |
| **R9** | **RES-N02 (D-96), ENV-N15, ENV-D06, BOOT-N04 (Q-2)** | Rewrite RES-N02 as three rows. (1) `region = us-central1` and `gemini_location = us-central1` (also `asia-south2`): the plan **succeeds** with a warning from a `check` block that names ADR-002 (`expect_failures = [check.<name>]` asserts the warning). `asia-south1` gives no warning. (2) `agent_engine_region`: `global`, `bad region`, `Asia-South1` → `expect_failures = [var.agent_engine_region]` (error); `us-central1` → check-block warning; `""` and `asia-south1` → no warning; `asia-south2` (India) → no error, and a warning is optional. (3) **New:** bootstrap `region = us-central1` → check-block warning, because the state bucket holds the secrets. ENV-N15 and BOOT-N04 (`global`, malformed → error) stay. ENV-D06 additionally asserts that no **error** occurs. Add RES-D04 (below) for the README. Record that the final region choice is made in P9. |
| **R10** | **RES-N03 (D-110, Q-3)** | Expected: the README documents that the Gemini Enterprise app location is `global`, `us` or `eu` (no Indian location exists), that conversations through Gemini Enterprise therefore leave India, and that this is a stated ADR-002 exception in the style of ADR-005. Static grep, P2, **not a blocker**. Fails today (the README is silent). |
| **R11** | Priorities | Align case priority with its defect (§3): IAM-N02, IAM-N03 → P1; MK-N02 → P2; MK-N03 stays P1 → P2; MK-N10, MK-N11 → P2; AE-N09, AE-N10 → P2; AE-N02 → P3; MK-N06 → P3; CB-N04, CB-N05 → P3; MK-N13 → P2; LEAK-N07 per R8. |
| **R12a** | MK-N10 | Drop the `$(flavor TAG) == simple` assertion. It tests one implementation: `TS := $(shell date …)` followed by a recursive `TAG ?= …$(TS)` is an equally valid fix and would fail it. Keep the behavioural check: a `date` shim that returns a new second on every call, then the `images` and `deploy` lines of `make -n cloud-up` carry the same tag. Also check the two sub-makes. |
| **R12b** | MK-N11 | `-n` cannot show a refusal (guard recipes are only printed under `-n`). Use a real run with the stub `PATH` and the password set: `make deploy $P` in the dirty tree without `ALLOW_DIRTY` → exit 2 before any stub call (`calls.log` empty). The alternative accepted outcome is that the rendered `image_tag` equals the last built tag (e.g. from a tag file written by `images`), shown with `-n`. Both branches must be stated. |
| **R12c** | MK-N03, MK-N04 | Name the target and the payload. Use `make bootstrap $P REGION='asia-south1;touch $S/inj2'` (real, stub `PATH`) and `make -n images …`. The payload writes a marker file in `$S`, not `id`. Expected: exit 2 from a guard; no marker; no stub call. Add `TAG=''` and `TAG='a b'` to MK-N04 for `images` and `deploy` (see MK-N18). |
| **R12d** | AE-N09, AE-N10 | Keep them, but add the realistic trigger as **AE-N12** (P2, D-99): in the scratch tree, run 1 = full-deploy apply with password A; then replace `.build/…tar.gz` with garbage (N10) or delete it (N09); run 2 = the same apply with password B, so the secret version changes and the data source is deferred. Expected: run 2 passes and the uploaded `source_archive` is the fresh archive. The "secrets created in the same run" variant (direct `apply` without step 2) stays, as the second trigger. |
| **R12e** | GE-N06, GE-D03, GE-D05 | Provisioner failures cannot be expected inside `terraform test`. Run these with a plain `terraform init && terraform apply -auto-approve` / `destroy` **in the scratch copy of `modules/gemini_enterprise` only**. That module needs no provider (`terraform providers` must list only `terraform.io/builtin/terraform`; the harness asserts this first). It uses local state in `$S`, `python = $S/fixtures/fake_python.sh` and the stub `PATH`. This is approved as safe: no cloud API is reachable from it. |
| **R12f** | ENV-N05 | Run in the scratch tree with a test file that does not set `agent_password`, and with `env -u TF_VAR_agent_password`. Otherwise the shared file's variables or the operator's environment make it pass vacuously. |
| **R12g** | SMK-N08, SMK-N09, SMK-D05 | The curl shim writes argv to `$S/argv.log` and the referenced file contents (`@body`, `@headers`) to `$S/files.log`. "Needle absent from argv" is then a plain `grep -c` on `argv.log` = 0; the body and header checks read `files.log`. |
| **R12h** | ENV-D07 | It is a `command = plan` run (per R13). State that `reasoning_engine` is unknown in a plan with mocked values. |

## 3. Suspected defects: verification

| ID | Verdict | Severity (plan → review) | Where | Reason |
|---|---|---|---|---|
| D-91 | CONFIRMED | P1 → **P2** | `Makefile:117` (guard built from `$(PROJECT)` inside `"…"`), `:45`, `:68`, `:72`, `:85-87`, `:90` (REGION, STATE_BUCKET, TAG, PYTHON unquoted and never validated) | The injection is real. But the input is the operator's own command line or environment (no trust boundary is crossed), and a typo gives a loud failure. Fix: validate every variable in pure-make guards (`$(if $(filter-out …))` or `$(shell)`-free checks) **before** the recipe text is built, and quote everything spliced into the shell. Note: shellcheck does not see recipe text (CHK-N06). |
| D-92 | CONFIRMED | P2 | `Makefile:44`, `:123` | `$(if $(AUTO_APPROVE),…)` treats `0` and `false` as on. That reaches `cloud-down` (`destroy -auto-approve`), so P2 is right. |
| D-93 | CONFIRMED | P1 → **P2** | `Makefile:38-42` (`?=` is recursive), `:62-63`, `:89-90`; README:43-44 | Two `$(shell date)` calls in one recipe expansion rarely cross a second. The documented `make deploy` re-run (GE registration) in a dirty tree, or after a new commit, deploys a tag that has no image. Cloud Run then fails at apply (loud; work-around `TAG=<built tag>`). Fix: compute the tag once, and have `deploy` refuse or reuse the last built tag. |
| D-94 | CONFIRMED | P3 | `Makefile:120` | Command-line variables are exported to recipes, so `TF_VAR_agent_password=x` on the command line passes the guard. Fix: `$(if $(filter command line,$(origin TF_VAR_agent_password)),…exit 2)`. |
| D-95 | CONFIRMED | P0/P1 → **P1** | `modules/iam/main.tf:24`, `:27` | Project-wide `roles/storage.objectViewer` for `agent` and `build` covers the data bucket (khata records, audio: ADR-030) and the state bucket (JWT secret and agent password in the state, so tokens for any shop can be forged). The build account runs third-party code (npm/pip in the test steps). Fix: `build`'s storage read on `<project>_cloudbuild` only, with an IAM condition on `resource.name` because gcloud creates that bucket; `agent` gets none, or a condition on a staging bucket if P9 proves that Agent Engine needs one. Add "Agent Engine custom-SA roles" to §19 CLD. |
| D-96 | CONFIRMED | P1 | `envs/demo/variables.tf:13-21` (`region`), `:65-73` (`gemini_location`), `:85-89` (`agent_engine_region`: no validation, `global` passes) | Expected behaviour per Q-2 (R9): a check-block warning outside `asia-south1` (`region`, `gemini_location`) or outside India (`agent_engine_region`); `agent_engine_region` must be a regional id (error otherwise). The `global` hole for the assistant is the P1 part. |
| D-97 | CONFIRMED | P3 | `envs/demo/variables.tf:75-85` vs `config.go:115` (`modelRe`) | A bad id gives a loud revision failure at start-up. |
| D-98 | CONFIRMED | P3 | `modules/agent_engine/variables.tf` (`(:[0-9]{1,5})?`) | `config.load` refuses it, so the engine fails loudly at import. |
| D-99 | CONFIRMED in scope, trigger to be shown by the test | P1 → **P2** | `modules/agent_engine/main.tf:39` (`filebase64(...output_path)`), `envs/demo/main.tf:124` (`depends_on = [module.secrets]`) | A deferred data source still has its configured `output_path` known at plan, so `filebase64` reads whatever file is on disk at plan time. It is deferred only when `module.secrets` has pending changes: a direct full apply, or a **password rotation** on `make deploy`. The normal step 2 → step 4 flow reads the archive at plan. The result is "no file exists" or an inconsistent-final-plan error, which is loud. Fix: hash and upload from the data source's own attributes (e.g. use `archive_file`'s `output_base64sha256` as a trigger and read the file without the module-wide `depends_on`), or drop the module-level `depends_on` and order the secret version through `password_secret_id`. Cases AE-N09, AE-N10, AE-N12. |
| D-100 | SUSPECTED, decided by AE-D03 | P2 if reproduced | `modules/agent_engine/main.tf:14-25` | Entries are written from `content` (not from file mtimes), so a `touch` should not matter. The gzip/tar header time is the open question. If `source_sha256` changes between identical plans, P2 (re-deploy on every apply); otherwise NOT A DEFECT. |
| D-101 | CONFIRMED | P2 | `register_gemini_enterprise.py:49-62`, `:82-91` (POST only); `gemini_enterprise/main.tf:16-22` (replace on engine change) | A retry after a taint, or a new engine, adds a second "Galla Assistant" and leaves the old one pointing at a deleted engine. |
| D-102 | CONFIRMED | P3 | `smoke.sh:62` | `curl -w '%{http_code}'` prints `000` and `|| echo 000` adds another one. |
| D-103 | CONFIRMED | P2 | `Makefile:98-102` | No `SMOKE_EMAIL`/`SMOKE_SHOP` from Terraform outputs, and no `guard-password`, so `make smoke` alone passes with the auth checks skipped. |
| D-104 | CONFIRMED | P3 | `smoke.sh:35` | |
| D-105 | CONFIRMED | P3 | `cloudbuild.yaml:304-305` | Substitutions are spliced into bash; `!= "latest"` is case-sensitive, while Terraform uses `lower()`. Also not validated: `_REGION` (new case CB-N07). |
| D-106 | CONFIRMED (CLD) | P2 | `storage/main.tf:16`; `Makefile:104-108`; README:46-47 | `force_destroy` is read from the state at destroy, so a non-empty bucket makes `destroy` fail half-way instead of being "kept". The README promise is misleading. |
| D-107 | CONFIRMED (CLD) | P3 | `Makefile:91-95`; `envs/demo/outputs.tf:1-4` | The v2 `uri` is the hash form; the deterministic URL is only in `urls`. The warning would always print. Fix: compare against `urls`, or output the deterministic URL. |
| D-108 | CONFIRMED | P0/P1 → **P1** in two parts (Q-1) | `backend/cmd/server/main.go:1195-1199`, `:1267`; README:39; Makefile:3; `cloud_run` public | **(a) P5, gate blocker:** the docs tell the operator to reuse the seeded password as the cloud secret, so they must not (LEAK-N07a). **(b) Lane A dependency, P7 entry criterion, not a P5-gate blocker:** the seed comes from the environment or a secret, and Terraform refuses `demo1234` and wires the seed secret (LEAK-N07b). The plan's report must record the Lane A dependency. |
| D-109 | CONFIRMED (CLD) | P3 | `bootstrap/` (local state) | Gives HTTP 409 on a second machine. Document "run bootstrap once; import elsewhere". |
| D-110 | CONFIRMED | P2 (doc, not a blocker; Q-3) | README (silent); `gemini_enterprise/variables.tf:11-19` | Document it as an ADR-002 exception (R10). |
| D-111 | CONFIRMED (once R2 is applied) | P3 | `.gcloudignore` (no `#!include:.gitignore`) | gcloud ignores `.gitignore` once a `.gcloudignore` exists. The repo-root `data/`, `*.log` and compose overrides would be uploaded. |
| D-112 | CONFIRMED | P3 | `bootstrap/variables.tf:27`, `storage/variables.tf:16` | GCS refuses names that contain `google`; today that shows up as a loud apply error. |
| D-113 | CONFIRMED | P3 | `envs/demo/main.tf:127-137` (`count = local.deploy`); `variables.tf:136-146` (no validation) | Module variables of a `count = 0` module are never evaluated. |
| D-114 | CONFIRMED | P3 | `cloud_run/variables.tf:26` (`:latest` passes); `main.tf:11` (`!= null`: `""` mounts an empty bucket); no duplicate-key check | Defence in depth only; envs/demo never passes these values. |
| D-115 | CONFIRMED | P3 → **P2** | `Makefile:36-42`, `:90` | Outside a git checkout (or without git), `COMMIT` and `TAG` are empty. `make deploy` then passes `-var image_tag=`, which plans the **destruction** of `galla-api`, `galla-web`, the engine and the registration. With `AUTO_APPROVE=1` (documented for unattended runs) nothing asks first. Same with an explicit `TAG=`. Fix: a `guard-tag` on `images` and `deploy` (non-empty, same rule as Terraform). |
| D-116 | CONFIRMED (static; AE-N02 shows it) | P2 → **P3** | `agent_engine/main.tf:11`, `:23` | Needs someone who can already write to the repo. |
| **D-117 (new)** | SUSPECTED (CLD + static) | **P2** | `envs/demo/main.tf:63`; `cloud_run/main.tf:28-31` (revision-level `scaling` only) | `max_instance_count = 1` limits **each revision**. During a rollout, the old and the new revision can both serve and both write `store.json` on the FUSE bucket (single-writer assumption, `storage/main.tf:1-4`). Fix: service-level `scaling { max_instance_count = 1 }` if provider 8.12 supports it, or document the risk and deploy with traffic pinned. Case RUN-N09. |

## 4. Answers to the plan's questions (main-agent decisions)

| Q | Answer | Effect on the plan |
|---|---|---|
| Q-1 | Not a P5-gate blocker. It is a P1 defect (originally from P1/Lane A) that must be fixed **before P7**. P5 must not make it worse: no doc may tell users to reuse `demo1234` as the cloud password, and once the backend can seed the password from the environment, the deployed service must not ship a password published in the repo. | LEAK-N07 split into N07a (gate) and N07b (Lane A, P7 entry) (R8); D-108 → P1 in two parts. |
| Q-2 | `region` and `gemini_location` = `asia-south1` (ADR-002). `agent_engine_region` must be a regional id, never `global`. A region outside India is allowed only as a documented, visible exception: a **check-block warning**, not a silent accept and not an error. Final decision in P9. | RES-N02 rewritten; RES-D04 and RES-N04 added (R9, §5). |
| Q-3 | A documented exception (Gemini Enterprise apps have no Indian location), not a blocker. It must be in the README. | RES-N03 → doc check, P2 (R10). |
| Q-4 | Yes, with the conditions in R5. | MK-N15 runs. |
| Q-5 | Yes: `<root>/tests/qa_p5_*.tftest.hcl` and `qa/p5/*.sh`. A higher `check.sh` test count is fine. | R7 for the defect files and the deferred ones. |

## 5. New cases

| ID | Pri | Case | Expected | Level |
|---|---|---|---|---|
| P5-CHK-N07 | P0 | Static safety scan (R13) of all `qa_p5_*.tftest.hcl` | No run with a non-empty `app_id` / `gemini_enterprise_app_id` and an implicit or explicit `command = apply`. The harness aborts G1 otherwise. | SH |
| P5-RES-D04 | P2 | README region notes (Q-2) | The README states: all resources in `asia-south1`; any other region gives a warning and is an exception to record; `agent_engine_region` is confirmed in P9. | SH (static) |
| P5-RES-N04 | P1 | Bootstrap `region = us-central1` | Plan succeeds with a check-block warning naming ADR-002; `asia-south1` gives none (part of R9). | TFT |
| P5-MK-N18 | P2 (D-115) | `make -n deploy $P TAG=`, `TAG='a b'`, and `ROOT=$S/nogit`; real run of `make deploy $P TAG= ` with the stub `PATH` | Real run: exit 2 from a tag guard before any stub call. No `-var image_tag=` with an empty value is ever rendered. | SH |
| P5-CB-N07 | P3 (D-105) | `_REGION`: `""`, `us central1`, `asia-south1;x` in the emulated check-substitutions | exit 1 | SH |
| P5-AE-N12 | P2 (D-99) | Password rotation over existing state, with a stale or missing archive (R12d) | Run 2 passes and uploads the fresh archive. | TFT-S + TFT-V |
| P5-RUN-N09 | P2 (D-117) | Single writer across revisions | Static: a service-level instance limit of 1 is set, or the README "Known limits" names the rollout overlap. CLD: confirm in P7. | SH (static) + CLD |
| P5-DOC-D01 | P3 | §2.2 Terraform comment rule | Every `resource`/`data` block has a purpose comment directly above it or in the file header naming it; every variable description has an example (`e.g.`, or the allowed values). Record-only. Today 14 descriptions have no `e.g.` (e.g. `allow_data_loss`, `agent_engine_region`, `gemini_enterprise_app_id`), and 6 blocks rely on the file header only. | SH (static, record) |

## 6. Optional suggestions

- `guard-tools` is a prerequisite only of `cloud-up` and `bootstrap`. `make images` or `make deploy` alone fail later with a less clear message (add a P3 row to MK-N12 if wanted).
- `TF_VARS` always passes `-var region=$(REGION)`, which silently overrides a `region` set in `terraform.tfvars`. Record it in MK-D02 as an observation; it is safe (it defaults to Mumbai) but surprising.
- RUN-D03 could also assert `docker image inspect -f '{{.Config.User}}'` = `app`, so the uid is not inferred only from `id`.
- §19 CLD: add the identity that reads `secret_env` for Agent Engine (runtime SA or the Reasoning Engine service agent), and whether the service agent needs `actAs` on `galla-agent`.
- GE-N02 rejects a Devanagari display name (`गल्ला`). That is consistent with the code, but note in the report that the display name is ASCII-only by design.

---

**Verdict: CHANGES REQUESTED.** Apply R1–R14 and the new cases in §5; a short second review of those items only is needed before QA implements and runs the tests.

---

## Re-review (v2)

| Item | Value |
|---|---|
| Plan reviewed | `qa/p5/test-plan.md` v2 ("v2 changes" table; 189 cases = 179 + 8 new + the LEAK-N07 and RES-N02 splits, count checked against the tables; D-91 … D-117) |
| Scope | Only R1–R14, the 8 new cases of §5, the severity table (§20) and the decisions (§21), as agreed. Reading only; nothing was run. |
| **Verdict** | **APPROVED.** QA applies the four conditions C-1 … C-4 below while writing the tests (step 3), and the report confirms each one. No further review round is needed. |

### R-items and new cases

| Item | Status | Note |
|---|---|---|
| R1 | OK | §0.9: no `email`/`id` defaults, so each SA gets its own value; the api `uri` is fixed and `override_module` gives `module.web` a different one; a pairwise-distinct check in each file. ENV-D01 now compares against `module.iam.ids["build"]`, and ENV-D05 asserts in the run where the web URL differs, so swapping web and api now fails. |
| R2 | OK | §0.10 uses a throw-away repo, and a path counts only when the match comes from its `.gitignore`. CB-N02 now fails on today's code, as D-111 predicts. |
| R3 | OK | §0.11 checks `--untracked-files=all`, a `sha256sum` list, the allowed new files, and that `deploy/.venv` is never created. |
| R4, R12f | OK | Dedicated scratch test files and `env -u TF_VAR_agent_password`. |
| R5 (Q-4) | OK | Stubs answer per subcommand, `PATH` is asserted, and the call order is checked. |
| R6 | OK | Files go in with `docker cp` (no `-v`), `PYTHONPATH=` is cleared, and `__file__` must start with `/src/`. |
| R7 | OK | TFT-D files are kept apart; child-module error cases are TFT-S; backlogged defect runs move to `qa/p5/deferred/` with `DEFERRED-*` status; the G1 and CHK-D01 expectations are rewritten. |
| R8 (Q-1) | OK, with **C-2** | The LEAK-N07a/N07b split, priorities and BLOCKED status match the decision. |
| R9 (Q-2), R10 (Q-3) | OK, with **C-1** | Error vs warning is split correctly; `asia-south2` handling and the P9 note are right; RES-N03 is a P2 doc check, not a blocker. |
| R11 | OK | Case priorities match §20. |
| R12a–h | OK | MK-N10 checks behaviour; MK-N11 runs for real and states both accepted outcomes; MK-N03/N04 name the target and use marker files; AE-N12 adds the password-rotation trigger; the GE provisioner cases run as TF-GE (adding GE-D02 and GE-N03 there was correct); the `files.log` split; ENV-D07 is a plan. |
| R13 | OK, with **C-3** | CHK-N07 also catches app ids inherited from file-level `variables {}`. |
| R14 | OK, with **C-4** | `env -u …`, `--tmpfs`, the §20 reference. |
| §5 new cases | OK | CHK-N07, RES-D04, RES-N04, MK-N18, CB-N07, AE-N12, RUN-N09, DOC-D01 are taken over as proposed (DOC-D01 is record only). |
| §20 severities / §21 decisions | OK | They match review §3 and §4. Blockers: D-95, D-96, D-108a. D-108b is a P7 entry criterion with a Lane A dependency. |

### Conditions (apply in step 3; the report confirms each)

| # | Case(s) | Condition |
|---|---|---|
| **C-1** | RES-N02a, RES-N02b, RES-N04, RES-D01, ENV-D06 | **"No warning" must be observed, not assumed.** In `terraform test`, a failing `check` block that is not listed in `expect_failures` is only a warning, and the run still passes. So a passing run does not prove "no ADR-002 warning". For the `asia-south1` / `""` rows and for RES-D01, run with `-verbose -no-color` and assert that the output contains no `Check block assertion failed` (or the check's own message) for the region check. This makes those rows TFT-V. The warning rows keep `expect_failures = [check.<name>]`. |
| **C-2** | LEAK-N07a | **Drop `"demo seed"` from the needles, or only count it on a line that also mentions the password.** Today `"demo seed"` describes the **email** (`envs/demo/variables.tf` `agent_email` description, and `terraform.tfvars.example` `agent_email … (demo seed)`). The decision is about the password only, so a match there is a false positive and would force unrelated doc edits. Needles: `demo1234` (outside the local-stack example), plus "seeded owner password" / "seeded owner" / "demo seed" only on lines that mention `password` or `TF_VAR_agent_password`. |
| **C-3** | CHK-N07 | **Widen the scan to every `.tftest.hcl` the harness runs**, not only the repo `tests/` and `qa/p5/deferred/`: also `qa/p5/fixtures/*.tftest.hcl` and any file copied into `$S/tree/**/tests/`. TFT-S runs in envs/demo use the real default `python = "python3"`, so a scratch file with an app id and `command = apply` would run the real registration script just the same. |
| **C-4** | MK real runs (MK-N01, N03, N04, N05, N08, N11, N15, N18) | **Put a non-executing `python3` stub in `$S/stubbin`** (it logs and exits 99), so no real run can ever reach `python3 -m venv` / `pip install` (network, writes `deploy/.venv`) if a fix reorders the `deploy` prerequisites. `guard-tools` only needs `command -v python3`. R3 would only *detect* the write afterwards; this *prevents* it. The smoke shims in `qa/p5/fixtures/` stay separate (STK only). |

**Re-review verdict: APPROVED** (with C-1 … C-4 applied in step 3; no further review round).
