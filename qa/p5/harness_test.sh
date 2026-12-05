#!/usr/bin/env bash
# P5 QA harness (qa/p5/test-plan.md v2, review conditions C-1 … C-4).
#
#   bash qa/p5/harness_test.sh            # all groups
#   bash qa/p5/harness_test.sh SAFE MK    # only some groups (SAFE always runs first)
#
# Groups: SAFE (CHK-N07 scan, stub checks), STATIC (SH greps), TFS (TFT-S/TFT-V in scratch trees),
# GE (TF-GE: plain terraform in a scratch copy of modules/gemini_enterprise), DKR (existing images,
# --network none, no -v), CB, MK, CHK, LEAK.
# Nothing touches the cloud: terraform runs only as `terraform test` with mocked Google, or (GE)
# with the builtin terraform provider and a stub interpreter; make runs with stub terraform, gcloud
# and python3 on PATH (C-4). Scratch: $S. Results: $S/results.tsv (id, status, note).
# Exit 1 if any case FAILs. Expected FAILs map 1:1 to the defects of qa/p5/test-plan.md §20.

set -uo pipefail
# The sandbox sets BASH_ENV to a file that prepends the real gcloud to PATH in every non-interactive
# bash, including make's recipe shell: it would shadow the stubs (C-4). Never inherit it.
unset BASH_ENV ENV

R="$(cd "$(dirname "$0")/../.." && pwd)"
S="${QA_P5_SCRATCH:-/tmp/claude-1000/s/365278159352/scratchpad/qa-p5}"
F="$R/qa/p5/fixtures"
TOOLS=(python3 "$F/qa_p5_tools.py")
NEEDLE="QA-P5-Needle-pw-7f3a9c"
TFBIN="$(command -v terraform)"
export TF_PLUGIN_CACHE_DIR="${TF_PLUGIN_CACHE_DIR:-/tmp/claude-1000/s/365278159352/scratchpad/tfcache}"
export TFLINT_PLUGIN_DIR="${TFLINT_PLUGIN_DIR:-/tmp/claude-1000/s/365278159352/scratchpad/tflint-plugins}"
export TF_IN_AUTOMATION=1 CHECKPOINT_DISABLE=1
mkdir -p "$S"
RES="$S/results.tsv"
: >"$RES"
GROUPS_WANTED=("$@")

res() { printf '%s\t%s\t%s\n' "$1" "$2" "$(tr '\n\t' '  ' <<<"${3:-}" | sed 's/ *$//')" >>"$RES"; printf '%-14s %-15s %s\n' "$2" "$1" "${3:-}"; }
ok() { res "$1" PASS "${2:-}"; }
ko() { res "$1" FAIL "$2"; }
rec() { res "$1" RECORD "$2"; }
want() { [[ ${#GROUPS_WANTED[@]} -eq 0 ]] || [[ " ${GROUPS_WANTED[*]} " == *" $1 "* ]]; }
# verdict ID NOTE-ON-FAIL CONDITION...  (condition evaluated with eval)
verdict() { local id=$1 note=$2; shift 2; if eval "$@"; then ok "$id"; else ko "$id" "$note"; fi; }

# ------------------------------------------------------------------ scratch trees and terraform
mktree() { # NAME [keep-tests] -> path of a scratch copy of deploy/ + the agent sources
  local d="$S/trees/$1"
  rm -rf "$d"
  mkdir -p "$d/agent"
  cp -a "$R/deploy" "$d/"
  find "$d" \( -name .terraform -o -name .build -o -name .venv \) -prune -exec rm -rf {} +
  if [[ "${2:-}" == keep-tests ]]; then
    find "$d/deploy/terraform" -path '*/tests/qa_p5_*' -delete
  else
    find "$d/deploy/terraform" -path '*/tests/*.tftest.hcl' -delete
  fi
  cp -a "$R/agent/galla_agent" "$R/agent/requirements.txt" "$R/agent/deploy" "$d/agent/"
  find "$d/agent" -name __pycache__ -prune -exec rm -rf {} +
  echo "$d"
}
instrument() { # add the output-only probes of qa/p5/fixtures/tftest/probes (TFT-V)
  local t="$1/deploy/terraform" m
  for m in cloud_run agent_engine storage secrets iam artifact_registry gemini_enterprise; do
    cp "$F/tftest/probes/$m.tf" "$t/modules/$m/qa_probe.tf"
  done
  cp "$F/tftest/probes/demo.tf" "$t/envs/demo/qa_probe.tf"
}
# seed_archive TREE: the archive the module itself builds (deterministic, AE-D03), from the AE scratch run
# or, before that run, a read-only copy of the repo's own .build archive. A stale seed is D-99 (AE-N10).
seed_archive() {
  local src="$S/fresh-archive.tar.gz"
  [[ -f $src ]] || src="$R/deploy/terraform/envs/demo/.build/galla-agent-source.tar.gz"
  mkdir -p "$1/deploy/terraform/envs/demo/.build" && cp "$src" "$1/deploy/terraform/envs/demo/.build/galla-agent-source.tar.gz"
}
tfinit() { "$TFBIN" -chdir="$1" init -backend=false -input=false -no-color >/dev/null 2>&1; }
# tft DIR FILE [args]: safety scan of DIR/tests first (C-3), then terraform test of FILE.
tft() {
  local dir=$1 file=$2
  shift 2
  if ! "${TOOLS[@]}" scan "$dir/tests" >"$S/scan.last" 2>&1; then
    cat "$S/scan.last"
    echo "ABORT: unsafe test file in $dir/tests (CHK-N07)"
    exit 3
  fi
  TFO="$("$TFBIN" -chdir="$dir" test -no-color -filter="tests/$file" "$@" 2>&1)"
  TFRC=$?
  printf '%s\n' "$TFO" >"$S/out/$(basename "$dir")-$file.log"
}
runst() { grep -oE "run \"$1\"\.\.\. [a-z]+" <<<"$TFO" | awk '{print $NF}' | tail -1; }
DEMO_PRELUDE="$(cat "$F/tftest/demo_common.hcl.txt")"
mkdir -p "$S/out"

# demo_file TREE NAME BODY: writes envs/demo/tests/NAME.tftest.hcl with the R1 mock prelude.
demo_file() { printf '%s\n%s\n' "$DEMO_PRELUDE" "$3" >"$1/deploy/terraform/envs/demo/tests/$2.tftest.hcl"; }

# ------------------------------------------------------------------ manifest (R3)
manifest() {
  {
    git -C "$R" status --porcelain --untracked-files=all
    (cd "$R" && find deploy agent -type f -not -path '*/.terraform/*' -not -path '*/.build/*' -not -path '*/__pycache__/*' \
      -not -path '*/.pytest_cache/*' -not -path '*/.ruff_cache/*' -not -path 'agent/.venv/*' -print0 | sort -z | xargs -0 sha256sum)
  } >"$1"
  (cd "$R" && find deploy -path '*/.build/*' -type f | sort) >"$1.build"
}
MAN0="$S/manifest.start"
manifest "$MAN0"

# ------------------------------------------------------------------ stubs (C-4, §0.5)
STUB="$S/stubbin"
rm -rf "$STUB" && mkdir -p "$STUB"
for t in terraform gcloud python3; do
  printf '#!/bin/bash\necho "%s $*" >>"%s/calls.log"\nexit 99\n' "$t" "$S" >"$STUB/$t"
  chmod +x "$STUB/$t"
done
PATH_STUB="$STUB:/usr/local/bin:/usr/bin:/bin"
calls_reset() { : >"$S/calls.log"; }
calls_empty() { [[ ! -s "$S/calls.log" ]]; }
safe_path_ok() {
  [[ "$(env PATH="$PATH_STUB" /bin/bash -c 'command -v gcloud; command -v terraform; command -v python3' | tr '\n' ' ')" == "$STUB/gcloud $STUB/terraform $STUB/python3 " ]] &&
  [[ "$(PATH="$PATH_STUB" command -v terraform)" == "$STUB/terraform" && "$(PATH="$PATH_STUB" command -v gcloud)" == "$STUB/gcloud" &&
    "$(PATH="$PATH_STUB" command -v python3)" == "$STUB/python3" && "$PATH_STUB" != *google-cloud-sdk* && "$PATH_STUB" != *.local/bin* ]]
}
# mk ARGS: make in deploy/ with the clean environment (R14) and the stub PATH.
mk() { env -u AUTO_APPROVE -u ALLOW_DIRTY -u TAG -u REGION -u STATE_BUCKET -u PYTHON -u TF_VAR_agent_password \
  PATH="$PATH_STUB" /usr/bin/make -s --no-print-directory -C "$R/deploy" "$@" 2>&1; }
mkpw() { env -u AUTO_APPROVE -u ALLOW_DIRTY -u TAG -u REGION -u STATE_BUCKET -u PYTHON TF_VAR_agent_password="$NEEDLE" \
  PATH="$PATH_STUB" /usr/bin/make -s --no-print-directory -C "$R/deploy" "$@" 2>&1; }
P="PROJECT=galla-demo-123"

# Variables-only scratch roots (PAR-D01/D02): plan with no resources and no providers, offline.
VAL="$S/val"
rm -rf "$VAL" && mkdir -p "$VAL/ae" "$VAL/demo"
cp "$R/deploy/terraform/modules/agent_engine/variables.tf" "$VAL/ae/"
cp "$R/deploy/terraform/envs/demo/variables.tf" "$VAL/demo/"
for d in ae demo; do "$TFBIN" -chdir="$VAL/$d" init -input=false -no-color >/dev/null 2>&1; done
if grep -qE '^\s*(resource|data|module|provider)\s' "$VAL"/*/variables.tf; then echo "ABORT: variables.tf holds more than variables"; exit 3; fi

########################################################################## SAFE
echo "== SAFE"
if ! safe_path_ok; then echo "ABORT: stub PATH does not shadow terraform/gcloud/python3"; exit 3; fi
mkdir -p "$S/ctl"
printf 'variables {\n  gemini_enterprise_app_id = "x"\n}\nrun "a" {\n  command = plan\n}\nrun "b" {\n}\n' >"$S/ctl/b1.tftest.hcl"
printf 'run "c" {\n  command = apply\n  variables {\n    app_id = "galla"\n  }\n}\n' >"$S/ctl/b2.tftest.hcl"
ctl="$("${TOOLS[@]}" scan "$S/ctl")"
scan_out="$("${TOOLS[@]}" scan "$R/deploy/terraform" "$R/qa/p5/deferred" "$R/qa/p5/fixtures" 2>&1)"
scan_rc=$?
if [[ $scan_rc -eq 0 && $(grep -c 'without command = plan' <<<"$ctl") -eq 2 ]]; then
  ok P5-CHK-N07 "$(head -1 <<<"$scan_out"); negative controls caught 2/2; scratch trees scanned before every run (C-3)"
else
  ko P5-CHK-N07 "$scan_out"
  echo "ABORT: CHK-N07"
  exit 3
fi

########################################################################## STATIC
if want STATIC; then
  echo "== STATIC"
  T="$R/deploy/terraform"
  verdict P5-BOOT-D02 "backend block or tfstate not ignored" \
    '! grep -qE "^\s*backend\s+\"" "$T"/bootstrap/*.tf && git -C "$R" check-ignore -q deploy/terraform/bootstrap/terraform.tfstate'
  a="$("${TOOLS[@]}" tfvars "$T/envs/demo/variables.tf" "$T/envs/demo/terraform.tfvars.example")"
  a_rc=$?
  b="$("${TOOLS[@]}" tfvars "$T/bootstrap/variables.tf" "$T/bootstrap/terraform.tfvars.example")"
  b_rc=$?
  ENV_D09_DOC=$((a_rc + b_rc))
  [[ $ENV_D09_DOC -eq 0 ]] || echo "$a $b"
  lines="$(grep -n 'var\.agent_password' "$T"/envs/demo/*.tf | grep -v '/variables.tf:')"
  sec="$(awk '/^module "secrets"/{f=1} f&&/^}/{f=0} f&&/var\.agent_password/' "$T/envs/demo/main.tf")"
  verdict P5-ENV-D10 "var.agent_password used outside module.secrets: $lines" \
    '[[ "$(grep -c . <<<"$lines")" == 1 && -n "$sec" ]] && ! grep -qE "secret|password|jwt" "$T"/envs/demo/outputs.tf'
  verdict P5-STO-D02 "audio path / mount parity broken" \
    'grep -q "filepath.Join(a.DataDir, \"audio\"" "$R/backend/cmd/server/main.go" && grep -q "filepath.Join(a.DataDir, \"audio\"" "$R/backend/cmd/server/pipeline.go" &&
     grep -q "^WORKDIR /app" "$R/backend/Dockerfile" && grep -q "DATA_DIR=data" "$R/backend/Dockerfile" && grep -q "default     = \"/app/data\"" "$T/modules/cloud_run/variables.tf" &&
     grep -qE "DATA_DIR\s+= \"data\"" "$T/envs/demo/main.tf" && grep -q "matches_prefix = \[\"audio/\"\]" "$T/modules/storage/main.tf"'
  verdict P5-RUN-D04 "nginx port/health" 'grep -q "listen 5173" "$R/frontend/nginx.conf" && grep -q "location = /healthz" "$R/frontend/nginx.conf" && grep -q "return 200" "$R/frontend/nginx.conf"'
  verdict P5-RUN-N09 "[D-117] no service-level instance limit and README silent on the rollout overlap" \
    'awk "/^  template \{/{exit} /scaling/{f=1} END{exit !f}" "$T/modules/cloud_run/main.tf" || grep -qiE "rollout|revision" "$T/README.md"'
  verdict P5-GE-N07 "[D-101] register script only POSTs a new agent (no lookup/patch): duplicates on retry or engine replacement" \
    'grep -qE "\.(get|patch)\(" "$R/agent/deploy/register_gemini_enterprise.py"'
  verdict P5-LEAK-N03 "outputs expose a secret value" \
    '! grep -nE "secret_data|random_password|var\.agent_password" "$T"/envs/demo/outputs.tf "$T"/modules/*/outputs.tf "$T"/bootstrap/outputs.tf'
  ign_ok=1
  for p in deploy/terraform/envs/demo/terraform.tfvars deploy/terraform/bootstrap/terraform.tfvars deploy/terraform/envs/demo/terraform.tfstate \
    deploy/terraform/bootstrap/terraform.tfstate.backup deploy/terraform/envs/demo/.build/x deploy/.venv/x agent/.env; do
    git -C "$R" check-ignore -q "$p" || { ign_ok=0; echo "not ignored: $p"; }
  done
  for p in deploy/terraform/envs/demo/terraform.tfvars.example deploy/terraform/bootstrap/terraform.tfvars.example; do
    ! git -C "$R" check-ignore -q "$p" || { ign_ok=0; echo "ignored: $p"; }
  done
  verdict P5-LEAK-N04 "git ignore rules" '[[ $ign_ok == 1 ]]'
  verdict P5-LEAK-N06 "token may reach argv" \
    'grep -q "\"Authorization\": f\"Bearer {token}\"" "$R/agent/deploy/register_gemini_enterprise.py" && ! grep -qE "argv.*token|--token" "$R/agent/deploy/register_gemini_enterprise.py"'
  out="$("${TOOLS[@]}" leak-docs "$T/README.md" "$R/deploy/Makefile" "$T/envs/demo/terraform.tfvars.example" "$T/envs/demo/variables.tf")"
  verdict P5-LEAK-N07a "[D-108a] docs tell the operator to reuse the seeded password: $(tr '\n' ' ' <<<"$out")" '[[ -z "$out" ]] && grep -q "D-108" "$T/README.md"'
  verdict P5-RES-D03 "cloud smoke does not default to google" \
    '! grep -A5 "^smoke:" "$R/deploy/Makefile" | grep -q EXPECT_GEMINI && grep -q "EXPECT_GEMINI=\"\${EXPECT_GEMINI:-google}\"" "$R/deploy/smoke.sh"'
  verdict P5-RES-D04 "[D-96] README has no region rule (asia-south1 only, warning otherwise, agent region in P9)" \
    'grep -qiE "warning" "$T/README.md" && grep -qiE "region" "$T/README.md" && grep -qE "P9" "$T/README.md" && grep -iE "warn" "$T/README.md" | grep -qi region'
  verdict P5-RES-N03 "[D-110] README does not document the Gemini Enterprise global location as an ADR-002 exception" \
    'grep -iE "gemini enterprise|GE app" "$T/README.md" | grep -qiE "global" && grep -qiE "(leave|outside) India" "$T/README.md" && grep -qiE "ADR-002.*exception|exception.*ADR-002" "$T/README.md"'
  out="$(python3 "$F/par_tf.py" "$VAL" d02 "$R/backend/internal/config/config.go")"
  verdict P5-PAR-D02 "[D-97] $(tr '\n' ';' <<<"$out")" '[[ -z "$out" ]]'
  rec P5-DOC-D01 "$("${TOOLS[@]}" doc-record "$T" | tr '\n' ' ' | cut -c1-400)"
  rec P5-CHK-N06 "check.sh lints smoke.sh and check.sh only; Makefile recipe text is not linted (how D-91 got through)"
  verdict P5-MK-N14 "[D-103] make smoke: default email/shop, no guard-password" \
    'grep -A6 "^smoke:" "$R/deploy/Makefile" | grep -q SMOKE_EMAIL && grep -A6 "^smoke:" "$R/deploy/Makefile" | grep -q SMOKE_SHOP && grep -q "^smoke:.*guard-password" "$R/deploy/Makefile"'
  res P5-BOOT-N05 CLD "[D-109] second machine: needs the cloud (P7)"
  res P5-MK-N16 CLD "[D-107] v2 uri vs deterministic URL (P7)"
  res P5-MK-N17 CLD "[D-106] cloud-down with a non-empty bucket (P7); static: force_destroy=false, destroy would stop on the bucket"
fi

########################################################################## TFS (scratch trees)
if want TFS; then
  echo "== TFS"
  # ---- ENV-D09 (R4): example values validated by themselves
  t="$(mktree d09)"
  D="$t/deploy/terraform/envs/demo"
  B="$t/deploy/terraform/bootstrap"
  seed_archive "$t"
  printf '%s\n' 'mock_provider "google" {}' '' 'variables {' "  agent_password = \"$NEEDLE\"" '}' '' \
    '# P5-ENV-D09: every other value comes from -var-file=terraform.tfvars.example' 'run "env_d09_example" {' '  command = plan' '  assert {' \
    '    condition     = var.project_id == "galla-demo-123" && var.region == "asia-south1"' '    error_message = "values come from the example"' '  }' '}' \
    >"$D/tests/qa_s_d09.tftest.hcl"
  printf '%s\n' 'mock_provider "google" {}' '' '# P5-ENV-D09: bootstrap example by itself' 'run "env_d09_boot" {' '  command = plan' '  assert {' \
    '    condition     = var.state_bucket == "galla-demo-123-galla-tfstate"' '    error_message = "values come from the example"' '  }' '}' >"$B/tests/qa_s_d09.tftest.hcl"
  tfinit "$D"
  tfinit "$B"
  TF_VAR_agent_password='' tft "$D" qa_s_d09.tftest.hcl -var-file=terraform.tfvars.example
  d1=$TFRC
  tft "$B" qa_s_d09.tftest.hcl -var-file=terraform.tfvars.example
  d2=$TFRC
  verdict P5-ENV-D09 "example: doc rc=${ENV_D09_DOC:-?}, demo test rc=$d1, bootstrap test rc=$d2" '[[ "${ENV_D09_DOC:-0}" == 0 && $d1 == 0 && $d2 == 0 ]]'

  # ---- ENV-N05 (R12f): no agent_password anywhere
  printf '%s\n' 'mock_provider "google" {}' 'variables {' '  project_id = "galla-demo-123"' '}' '# P5-ENV-N05' 'run "env_n05_no_password" {' '  command = plan' '}' \
    >"$D/tests/qa_s_n05.tftest.hcl"
  (unset TF_VAR_agent_password; tft "$D" qa_s_n05.tftest.hcl; [[ $TFRC != 0 ]] && grep -q "No value for required variable" <<<"$TFO" && grep -q agent_password <<<"$TFO")
  n05=$?
  verdict P5-ENV-N05 "missing agent_password not reported" '[[ $n05 == 0 ]]'

  # ---- plan-must-fail helper: expect_fail ID DIR NAME VARS MESSAGE (vars as HCL lines)
  expect_fail() {
    local id=$1 dir=$2 name=$3 vars=$4 msg=$5 prelude=$6
    printf '%s\n\n# %s\nrun "%s" {\n  command = plan\n  variables {\n%s\n  }\n}\n' "$prelude" "$id" "$name" "$vars" >"$dir/tests/qa_s_$name.tftest.hcl"
    tft "$dir" "qa_s_$name.tftest.hcl"
    [[ $TFRC != 0 ]] && grep -qF -- "$msg" <<<"$TFO"
  }
  n10=0
  for v in goog-data UPPER a; do expect_fail P5-ENV-N10 "$D" "n10_$v" "    data_bucket_name = \"$v\"" "bucket_name: 3-63" "$DEMO_PRELUDE" || n10=1; done
  verdict P5-ENV-N10 "a bad data_bucket_name was not refused with the storage message" '[[ $n10 == 0 ]]'
  n11=0
  expect_fail P5-ENV-N11 "$D" n11_repo1 '    repository_id = "Galla"' "repository_id: lower-case" "$DEMO_PRELUDE" || n11=1
  expect_fail P5-ENV-N11 "$D" n11_repo2 '    repository_id = "1galla"' "repository_id: lower-case" "$DEMO_PRELUDE" || n11=1
  for v in 0 -1 1.5; do expect_fail P5-ENV-N11 "$D" "n11_ret${v/./_}" "    audio_retention_days = $v" "audio_retention_days: a whole number" "$DEMO_PRELUDE" || n11=1; done
  verdict P5-ENV-N11 "a bad repository_id / retention was not refused with the module message" '[[ $n11 == 0 ]]'
  n13=0
  expect_fail P5-ENV-N13 "$D" n13_app "$(printf '    image_tag = "3f2c1ab"\n    gemini_enterprise_app_id = "x; rm -rf /"')" "app_id: lower-case" "$DEMO_PRELUDE" || n13=1
  expect_fail P5-ENV-N13 "$D" n13_loc "$(printf '    image_tag = "3f2c1ab"\n    gemini_enterprise_location = "asia-south1"')" "location: global, us or eu" "$DEMO_PRELUDE" || n13=1
  verdict P5-ENV-N13 "bad GE input with image_tag not refused by the module" '[[ $n13 == 0 ]]'

  # ---- RUN-N07 / RUN-N08 [D-114]: plan must fail (any object)
  t="$(mktree run)"
  C="$t/deploy/terraform/modules/cloud_run"
  tfinit "$C"
  RUNP="$(printf '%s\n' 'mock_provider "google" {}' 'variables {' '  project_id            = "galla-demo-123"' '  region                = "asia-south1"' \
    '  name                  = "galla-api"' '  image                 = "asia-south1-docker.pkg.dev/galla-demo-123/galla/galla-api:3f2c1ab"' '  port                  = 8080' \
    '  service_account_email = "galla-api@galla-demo-123.iam.gserviceaccount.com"' '}')"
  expect_fail P5-RUN-N07 "$C" run_n07 '    data_bucket = ""' "Error" "$RUNP"
  n07=$?
  verdict P5-RUN-N07 "[D-114] data_bucket = \"\" accepted at plan" '[[ $n07 == 0 ]]'
  expect_fail P5-RUN-N08 "$C" run_n08 "$(printf '    env = { JWT_SECRET = "plain" }\n    secret_env = { JWT_SECRET = { secret = "galla-jwt-secret" } }')" "Error" "$RUNP"
  n08=$?
  verdict P5-RUN-N08 "[D-114] the same key in env and secret_env accepted at plan" '[[ $n08 == 0 ]]'

  # ---- AE: archive from a scratch module run
  AEP="$(printf '%s\n' 'mock_provider "google" {}' 'variables {' '  project_id            = "galla-demo-123"' '  region                = "asia-south1"' \
    '  agent_dir             = "../../../../agent"' '  archive_path          = ".build/qa-agent-source.tar.gz"' \
    '  service_account_email = "galla-agent@galla-demo-123.iam.gserviceaccount.com"' '  password_secret_id    = "galla-agent-password"' \
    '  env = { GALLA_API_URL = "https://galla-api-123456789.asia-south1.run.app", GALLA_API_EMAIL = "owner@mondal.store", GALLA_SHOP_ID = "shop-1" }' '}')"
  ae_tree() { # NAME -> tree with the module initialised and a plan test file
    local tt
    tt="$(mktree "$1")"
    tfinit "$tt/deploy/terraform/modules/agent_engine"
    printf '%s\n\nrun "ae_plan" {\n  command = plan\n}\n' "$AEP" >"$tt/deploy/terraform/modules/agent_engine/tests/qa_s_ae.tftest.hcl"
    echo "$tt"
  }
  MEMBERS="galla_agent/__init__.py galla_agent/agent.py galla_agent/client.py galla_agent/config.py galla_agent/queries.py galla_agent/tools.py requirements.txt"
  t="$(ae_tree ae)"
  A="$t/deploy/terraform/modules/agent_engine"
  tft "$A" qa_s_ae.tftest.hcl
  AR="$A/.build/qa-agent-source.tar.gz"
  cp "$AR" "$S/fresh-archive.tar.gz"
  rm -rf "$S/ae_extract" "$S/ae_packed" && mkdir -p "$S/ae_extract" "$S/ae_packed" && tar xzf "$AR" -C "$S/ae_extract" && tar xzf "$AR" -C "$S/ae_packed"
  modes="$(tar tvzf "$AR" | awk '{print $1}' | sort -u | tr '\n' ' ')"
  chmod -R u+rwX "$S/ae_extract"
  mem="$(tar tzf "$AR" | sort | tr '\n' ' ' | sed 's/ $//')"
  same=1
  for m in $MEMBERS; do cmp -s "$S/ae_extract/$m" "$R/agent/$m" || same=0; done
  verdict P5-AE-D01 "members '$mem' / bytes differ" '[[ $TFRC == 0 && "$mem" == "$MEMBERS" && $same == 1 ]]'
  req="$(cat "$S/ae_extract/requirements.txt")"
  verdict P5-AE-D05 "requirements in the archive" 'grep -qx "google-adk==2.16.0" <<<"$req" && grep -qx "httpx==0.28.1" <<<"$req" && grep -qx "tzdata==2026.6" <<<"$req" && ! grep -qiE "pytest|ruff" <<<"$req"'
  rec P5-AE-D01 "member modes in the archive: $modes(archive_file content blocks give mode 0000) -> see AE-D04b"
  verdict P5-AE-N11 "secret in the archive" '! grep -rqF -e "$NEEDLE" -e demo1234 "$S/ae_extract"'
  # AE-D03: deterministic across plans and after touch
  h1="$(sha256sum <"$AR")"
  tft "$A" qa_s_ae.tftest.hcl
  h2="$(sha256sum <"$AR")"
  find "$t/agent" -type f -exec touch -d '2030-01-01 00:00:00' {} +
  tft "$A" qa_s_ae.tftest.hcl
  h3="$(sha256sum <"$AR")"
  verdict P5-AE-D03 "[D-100] archive changes between identical plans or after touch" '[[ "$h1" == "$h2" && "$h2" == "$h3" ]]'
  # AE-N01: planted files
  t="$(ae_tree plant)"
  A="$t/deploy/terraform/modules/agent_engine"
  mkdir -p "$t/agent/tests" "$t/agent/eval" "$t/agent/galla_agent/__pycache__" "$t/agent/galla_agent/sub" "$t/agent/.venv"
  for f in .env galla_agent/.env tests/x.py eval/x.json deploy/x.py galla_agent/__pycache__/x.cpython-312.pyc galla_agent/sub/mod.py galla_agent/notes.txt .venv/x; do
    echo "$NEEDLE" >"$t/agent/$f"
  done
  tft "$A" qa_s_ae.tftest.hcl
  AR="$A/.build/qa-agent-source.tar.gz"
  mem="$(tar tzf "$AR" | sort | tr '\n' ' ' | sed 's/ $//')"
  verdict P5-AE-N01 "planted files reached the archive: $mem" '[[ $TFRC == 0 && "$mem" == "$MEMBERS" ]] && ! zcat "$AR" | grep -qF "$NEEDLE"'
  # AE-N02 [D-116]: symlink
  t="$(ae_tree symlink)"
  A="$t/deploy/terraform/modules/agent_engine"
  echo "GALLA_API_PASSWORD=$NEEDLE" >"$t/agent/.env"
  ln -s ../.env "$t/agent/galla_agent/leak.py"
  tft "$A" qa_s_ae.tftest.hcl
  AR="$A/.build/qa-agent-source.tar.gz"
  verdict P5-AE-N02 "[D-116] a .py symlink packed its target (.env) into the archive" '[[ $TFRC != 0 ]] || ! zcat "$AR" | grep -qF "$NEEDLE"'
  # AE-N02b (fix-round probe, D-116 residual): a *listed* module replaced by a symlink to .env
  t="$(ae_tree symlink2)"
  A="$t/deploy/terraform/modules/agent_engine"
  echo "GALLA_API_PASSWORD=$NEEDLE" >"$t/agent/.env"
  rm -f "$t/agent/galla_agent/queries.py"
  ln -s ../.env "$t/agent/galla_agent/queries.py"
  tft "$A" qa_s_ae.tftest.hcl
  AR="$A/.build/qa-agent-source.tar.gz"
  verdict P5-AE-N02b "[D-116 residual] galla_agent/queries.py -> ../.env (a listed name) packs .env into the archive (plan rc=$TFRC)" \
    '[[ $TFRC != 0 ]] || ! zcat "$AR" | grep -qF "$NEEDLE"'
  # AE-N03: missing package files -> precondition
  n03=0
  for miss in galla_agent/agent.py galla_agent/__init__.py; do
    t="$(ae_tree "miss-${miss//\//_}")"
    A="$t/deploy/terraform/modules/agent_engine"
    rm -f "$t/agent/$miss"
    printf '%s\n\nrun "ae_n03" {\n  command = plan\n  expect_failures = [google_vertex_ai_reasoning_engine.agent]\n}\n' "$AEP" >"$A/tests/qa_s_ae.tftest.hcl"
    tft "$A" qa_s_ae.tftest.hcl
    [[ $TFRC == 0 ]] || n03=1
  done
  verdict P5-AE-N03 "missing package file not caught by the precondition" '[[ $n03 == 0 ]]'
  # AE-N04: no requirements.txt
  t="$(ae_tree noreq)"
  A="$t/deploy/terraform/modules/agent_engine"
  rm -f "$t/agent/requirements.txt"
  tft "$A" qa_s_ae.tftest.hcl
  verdict P5-AE-N04 "missing requirements.txt not reported" '[[ $TFRC != 0 ]] && grep -q "requirements.txt" <<<"$TFO" && [[ ! -e "$A/.build/qa-agent-source.tar.gz" ]]'

  # ---- TFT-V wiring (instrumented trees)
  t="$(mktree v)"
  instrument "$t"
  seed_archive "$t"
  D="$t/deploy/terraform/envs/demo"
  cp "$F/tftest/demo_v/"*.tftest.hcl "$D/tests/"
  tfinit "$D"
  tft "$D" qa_p5_v_wiring.tftest.hcl -verbose
  VW="$TFO"
  for pair in env_d03_api:P5-ENV-D03 env_d04_web:P5-ENV-D04 env_d05_agent:P5-ENV-D05 env_d07_registration_plan:P5-ENV-D07 iam_n04_no_public:P5-IAM-N04 iam_n05_secret_access:P5-IAM-N05; do
    st="$(runst "${pair%%:*}")"
    verdict "${pair#*:}" "run ${pair%%:*}: ${st:-missing}" '[[ "$st" == pass ]]'
  done
  st1="$(runst env_d08_bucket_default)"
  st2="$(runst env_d08_bucket_custom)"
  verdict P5-ENV-D08 "runs: $st1/$st2" '[[ "$st1" == pass && "$st2" == pass ]]'
  st="$(runst env_d06_agent_region)"
  verdict P5-ENV-D06 "run env_d06_agent_region: $st" '[[ "$st" == pass ]]'
  # C-1: "no warning" is observed in the -verbose output
  st="$(runst res_d01_locations)"
  # only the res_d01 section of the verbose output (ENV-D06 in the same file expects a warning)
  d01out="$(awk '/^  run "/{f=($0 ~ /run "res_d01_locations"/)} f' <<<"$VW")"
  verdict P5-RES-D01 "run res_d01_locations: $st, or a check warning in its output" '[[ "$st" == pass && -n "$d01out" ]] && ! grep -qiE "Check block assertion failed|ADR-002" <<<"$d01out"'
  tft "$D" qa_p5_v_defect_iam_n03.tftest.hcl
  st="$(runst iam_n03_storage_principals)"
  verdict P5-IAM-N03 "[D-95] project-level storage roles for agent/build (run: $st)" '[[ "$st" == pass ]]'
  # LEAK-N01: verbose output of a full deploy apply
  verdict P5-LEAK-N01 "needle or secret value printed" '! grep -qF "$NEEDLE" <<<"$VW" && grep -qE "secret_data +=  ?\(sensitive value\)" <<<"$VW" && grep -qE "result +=  ?\(sensitive value\)" <<<"$VW"'

  # ---- RES warnings (Q-2, C-1): one plan per row, -verbose
  # Fix round (Terraform 1.17): a failed check block is a warning in `terraform plan` but an error in
  # `terraform test` unless the run lists it in expect_failures (plan rows RES-N02a/b, N04 say so).
  # warnrun NAME VARS-HCL [CHECK]: with CHECK, the run expects that check to fail (warning row:
  # WRC 0 only if it did fail); without, WRC 0 and W 0 mean "no warning" (C-1).
  warnrun() {
    local ef=""
    [[ -n "${3:-}" ]] && ef="  expect_failures = [check.$3]"
    printf '%s\n\nrun "%s" {\n  command = plan\n  variables {\n%s\n  }\n%s\n}\n' "$DEMO_PRELUDE" "$1" "$2" "$ef" >"$D/tests/qa_s_$1.tftest.hcl"
    tft "$D" "qa_s_$1.tftest.hcl" -verbose
    WRC=$TFRC
    if grep -qE "Check block assertion failed" <<<"$TFO" && grep -q "ADR-002" <<<"$TFO"; then W=1; else W=0; fi
  }
  n02a=""
  for row in 'region = "us-central1"' 'gemini_location = "us-central1"' 'region = "asia-south2"' 'gemini_location = "asia-south2"'; do
    # with agent_engine_region = "" the agent follows region, so a region row warns twice
    ck=adr_002_residency
    [[ $row == region* ]] && ck="adr_002_residency, check.adr_002_agent_region"
    warnrun "res_w$(echo "$row" | tr -dc 'a-z0-9')" "    $row" "$ck"
    [[ $WRC == 0 ]] || n02a+="[$row: expected check.adr_002_residency warning, rc=$WRC] "
  done
  warnrun res_w_ok '    region = "asia-south1"'
  [[ $WRC == 0 && $W == 0 ]] || n02a+="[asia-south1 must give no warning: rc=$WRC warning=$W] "
  verdict P5-RES-N02a "[D-96] no ADR-002 warning outside asia-south1: $n02a" '[[ -z "$n02a" ]]'
  n02b=""
  warnrun res_e_us '    agent_engine_region = "us-central1"' adr_002_agent_region
  [[ $WRC == 0 ]] || n02b+="[us-central1: expected check.adr_002_agent_region warning, rc=$WRC] "
  for row in '""' '"asia-south1"'; do
    warnrun "res_e_none$(echo "$row" | tr -dc 'a-z0-9')" "    agent_engine_region = $row"
    [[ $WRC == 0 && $W == 0 ]] || n02b+="[$row: rc=$WRC warning=$W, want none] "
  done
  # asia-south2: no error; the warning is optional -> pass with or without the expected check
  warnrun res_e_s2 '    agent_engine_region = "asia-south2"'
  if [[ $WRC != 0 ]]; then
    warnrun res_e_s2w '    agent_engine_region = "asia-south2"' adr_002_agent_region
    [[ $WRC == 0 ]] || n02b+="[asia-south2: error] "
  fi
  # error rows are TFT-D in the repo (qa_p5_defects_res_n02b_error_*); their result is read in CHK-D01
  verdict P5-RES-N02b "[D-96] agent_engine_region rows: $n02b" '[[ -z "$n02b" ]]'
  # bootstrap
  B="$t/deploy/terraform/bootstrap"
  tfinit "$B"
  bw() {
    local ef=""
    [[ -n "${3:-}" ]] && ef="  expect_failures = [check.$3]"
    printf '%s\n%s\n\nrun "%s" {\n  command = plan\n  variables {\n    region = "%s"\n  }\n%s\n}\n' 'mock_provider "google" {}' \
      "$(printf 'variables {\n  project_id   = "galla-demo-123"\n  state_bucket = "galla-demo-123-galla-tfstate"\n}')" "$1" "$2" "$ef" >"$B/tests/qa_s_$1.tftest.hcl"
    tft "$B" "qa_s_$1.tftest.hcl" -verbose
    WRC=$TFRC
    if grep -qE "Check block assertion failed" <<<"$TFO" && grep -q "ADR-002" <<<"$TFO"; then W=1; else W=0; fi
  }
  n04=""
  bw boot_us us-central1 adr_002_residency
  [[ $WRC == 0 ]] || n04+="[us-central1: expected check.adr_002_residency warning, rc=$WRC] "
  bw boot_s1 asia-south1
  [[ $WRC == 0 && $W == 0 ]] || n04+="[asia-south1: rc=$WRC warning=$W, want none] "
  verdict P5-RES-N04 "[D-96] bootstrap region rows: $n04" '[[ -z "$n04" ]]'

  # ---- AE-N09 / N10 / N12 [D-99]: deferred archive data source
  AEV='    image_tag = "3f2c1ab"'
  ASSERT_ARCH='  assert {
    condition     = output.qa_ae[0].qa_engine.spec[0].source_code_spec[0].inline_source[0].source_archive == filebase64(".build/galla-agent-source.tar.gz")
    error_message = "uploaded archive is not the fresh archive"
  }'
  d99() { # NAME SEED(none|garbage) -> fresh apply with secrets created in the same run
    local tt dd
    tt="$(mktree "$1")"
    instrument "$tt"
    dd="$tt/deploy/terraform/envs/demo"
    if [[ $2 == garbage ]]; then mkdir -p "$dd/.build" && printf 'qa-p5-garbage' >"$dd/.build/galla-agent-source.tar.gz"; fi
    printf '%s\n\nrun "ae_d99" {\n  command = apply\n  variables {\n%s\n  }\n%s\n}\n' "$DEMO_PRELUDE" "$AEV" "$ASSERT_ARCH" >"$dd/tests/qa_s_d99.tftest.hcl"
    tfinit "$dd"
    tft "$dd" qa_s_d99.tftest.hcl
  }
  d99 ae09 none
  verdict P5-AE-N09 "[D-99] fresh checkout, direct apply: $(grep -m1 -oE 'no file exists[^;]*|Test assertion failed' <<<"$TFO" | head -1)" '[[ $TFRC == 0 ]]'
  d99 ae10 garbage
  verdict P5-AE-N10 "[D-99] stale archive uploaded: $(grep -m1 -oE 'Test assertion failed|Provider produced inconsistent final plan|Error: [A-Za-z ]+' <<<"$TFO" | head -1)" '[[ $TFRC == 0 ]]'
  n12=""
  for mode in garbage delete; do
    tt="$(mktree "ae12$mode")"
    instrument "$tt"
    seed_archive "$tt"
    dd="$tt/deploy/terraform/envs/demo"
    mkdir -p "$dd/tests/qa_corrupt"
    cp "$F/tftest/corrupt/main.tf" "$dd/tests/qa_corrupt/main.tf"
    printf '%s\n\n# P5-AE-N12 run 1: deploy with password A\nrun "ae_n12_a" {\n  command = apply\n  variables {\n%s\n  }\n}\n\n# run 2: the archive on disk becomes %s\nrun "ae_n12_corrupt" {\n  module {\n    source = "./tests/qa_corrupt"\n  }\n  variables {\n    mode = "%s"\n  }\n}\n\n# run 3: password rotation (secret version changes)\nrun "ae_n12_b" {\n  command = apply\n  variables {\n%s\n    agent_password = "QA-P5-Other-pw-2b8e"\n  }\n%s\n}\n' \
      "$DEMO_PRELUDE" "$AEV" "$mode" "$mode" "$AEV" "$ASSERT_ARCH" >"$dd/tests/qa_s_n12.tftest.hcl"
    tfinit "$dd"
    tft "$dd" qa_s_n12.tftest.hcl
    a1="$(runst ae_n12_a)"; a2="$(runst ae_n12_corrupt)"; a3="$(runst ae_n12_b)"
    [[ "$a1/$a2/$a3" == pass/pass/pass ]] || n12+="[$mode: $a1/$a2/$a3 $(grep -m1 -oE 'no file exists|Test assertion failed|inconsistent final plan' <<<"$TFO")] "
  done
  verdict P5-AE-N12 "[D-99] password rotation over existing state: $n12" '[[ -z "$n12" ]]'

  # ---- LEAK-N07b (deferred, Lane A): run from qa/p5/deferred in a scratch copy
  cp "$R/qa/p5/deferred/qa_p5_leak_seed.tftest.hcl" "$D/tests/"
  tft "$D" qa_p5_leak_seed.tftest.hcl
  if [[ $TFRC == 0 ]]; then res P5-LEAK-N07b DEFERRED-PASS "demo1234 refused"; else res P5-LEAK-N07b DEFERRED-FAIL "[D-108b] BLOCKED until Lane A: demo1234 accepted at plan"; fi
fi

########################################################################## GE (TF-GE)
if want GE; then
  echo "== GE"
  G="$S/ge"
  rm -rf "$G" && mkdir -p "$G"
  cp "$R"/deploy/terraform/modules/gemini_enterprise/*.tf "$G/"
  GEAGENT="$(mktree geagent)/agent"
  "$TFBIN" -chdir="$G" init -input=false -no-color >/dev/null 2>&1
  prov="$("$TFBIN" -chdir="$G" providers -no-color 2>&1)"
  if grep -q 'registry.terraform.io\|hashicorp/' <<<"$prov"; then
    echo "ABORT GE: the module needs a provider other than builtin terraform: $prov"
  else
    export QA_GE_LOG="$S/ge.log"
    ENGINE="projects/galla-demo-123/locations/asia-south1/reasoningEngines/123"
    ge() { # STATE ARGS...
      local st=$1
      shift
      (cd "$G" && PATH="$PATH_STUB" "$TFBIN" "$@" -input=false -no-color -state="$S/ge-$st.tfstate" -var project_id=galla-demo-123 \
        -var reasoning_engine="$ENGINE" -var agent_dir="$GEAGENT" 2>&1)
    }
    calls() { grep -c '^CALL' "$QA_GE_LOG" 2>/dev/null || echo 0; }
    : >"$QA_GE_LOG"
    rm -f "$S"/ge-*.tfstate*
    o="$(ge d02 apply -auto-approve -var app_id=galla-app_1 -var python="$F/fake_python.sh")"
    rc=$?
    want_args="$(printf 'ARG=%s\n' deploy/register_gemini_enterprise.py --project galla-demo-123 --location global --app-id galla-app_1 --reasoning-engine "$ENGINE" --display-name "Galla Assistant")"
    got_args="$(grep '^ARG=' "$QA_GE_LOG")"
    verdict P5-GE-D02 "rc=$rc calls=$(calls) args differ or cwd wrong" \
      '[[ $rc == 0 && "$(calls)" == 1 && "$got_args" == "$want_args" ]] && grep -qx "PWD=$GEAGENT" "$QA_GE_LOG" && ! grep -q "\${var\." "$G/main.tf"'
    o="$(ge d02 apply -auto-approve -var app_id=galla-app_1 -var python="$F/fake_python.sh")"
    c1="$(calls)"
    o="$(ge d02 apply -auto-approve -var app_id=galla-app_1 -var python="$F/fake_python.sh" -var 'display_name=Galla Helper')"
    c2="$(calls)"
    verdict P5-GE-D03 "re-apply calls: $c1 (want 1), after display_name change: $c2 (want 2)" '[[ "$c1" == 1 && "$c2" == 2 ]]'
    o="$(ge d02 destroy -auto-approve -var app_id=galla-app_1 -var python="$F/fake_python.sh" -var 'display_name=Galla Helper')"
    rc=$?
    verdict P5-GE-D05 "destroy rc=$rc calls=$(calls) (want 2)" '[[ $rc == 0 && "$(calls)" == 2 ]]'
    rm -f "$S/pwned"
    o="$(ge n03 apply -auto-approve -var app_id=galla-app_1 -var "python=true; touch $S/pwned")"
    rc=$?
    verdict P5-GE-N03 "python value executed as shell (rc=$rc)" '[[ $rc != 0 && ! -e "$S/pwned" ]]'
    : >"$QA_GE_LOG"
    o="$(GE_STUB_EXIT=1 ge n06 apply -auto-approve -var app_id=galla-app_1 -var python="$F/fake_python.sh")"
    rc=$?
    tainted="$(cd "$G" && "$TFBIN" state show -no-color -state="$S/ge-n06.tfstate" 'terraform_data.registration[0]' 2>&1 | head -1)"
    o2="$(ge n06 apply -auto-approve -var app_id=galla-app_1 -var python="$F/fake_python.sh")"
    rc2=$?
    verdict P5-GE-N06 "rc=$rc tainted='$tainted' retry rc=$rc2 calls=$(calls)" \
      '[[ $rc != 0 && $rc2 == 0 && "$(calls)" == 2 ]] && grep -q "fake registration stderr" <<<"$o" && grep -qi tainted <<<"$tainted" && ! grep -qi bearer <<<"$o$o2"'
    unset QA_GE_LOG
  fi
fi

########################################################################## DKR (existing images, --network none, no -v)
if want DKR; then
  echo "== DKR"
  BI=voice-book-keeper-backend:latest
  AI=voice-book-keeper-agent-test:latest
  user="$(docker image inspect -f '{{.Config.User}}' $BI 2>&1)"
  wd="$(docker image inspect -f '{{.Config.WorkingDir}}' $BI 2>&1)"
  idout="$(docker run --rm --network none --entrypoint id $BI 2>&1)"
  st="$(docker run --rm --network none --entrypoint stat $BI -c %u:%g /app/data 2>&1)"
  verdict P5-RUN-D03 "user=$user wd=$wd id=$idout stat=$st" '[[ "$user" == app && "$wd" == /app && "$idout" == "uid=10001(app) gid=10001(app)"* && "$st" == 10001:10001 ]]'
  # AE-D04: the archive alone runs the entrypoint (R6)
  if [[ -d "$S/ae_extract/galla_agent" ]]; then
    cid="$(docker create --network none -e PYTHONPATH= -w /src -e GALLA_API_URL=https://galla-api-123456789.asia-south1.run.app \
      -e GALLA_API_EMAIL=owner@mondal.store -e GALLA_SHOP_ID=shop-1 -e GALLA_AGENT_MODEL=gemini-3.5-flash -e GALLA_API_PASSWORD="$NEEDLE" $AI \
      python -c 'import galla_agent, galla_agent.agent as a; print(galla_agent.__file__); print(type(a.root_agent).__name__)')"
    docker cp "$S/ae_extract/." "$cid:/src" >/dev/null
    o="$(docker start -a "$cid" 2>&1)"
    rc=$?
    docker rm "$cid" >/dev/null
    verdict P5-AE-D04 "rc=$rc out=$(tail -2 <<<"$o" | tr '\n' ' ')" '[[ $rc == 0 && "$(head -1 <<<"$o")" == /src/* ]]'
    # AE-D04b (outside the plan, D-118): the archive as packed, unpacked by tar as a non-root user
    cid="$(docker create --network none --user 10001:10001 -e PYTHONPATH= -w /tmp -e GALLA_API_URL=https://galla-api-123456789.asia-south1.run.app \
      -e GALLA_API_EMAIL=owner@mondal.store -e GALLA_SHOP_ID=shop-1 -e GALLA_API_PASSWORD="$NEEDLE" $AI \
      sh -c 'mkdir /tmp/src && tar xzf /tmp/a.tar.gz -C /tmp/src && ls -l /tmp/src/galla_agent/__init__.py && cd /tmp/src && python -c "import galla_agent.agent"')"
    docker cp "$S/fresh-archive.tar.gz" "$cid:/tmp/a.tar.gz" >/dev/null
    o="$(docker start -a "$cid" 2>&1)"
    rc=$?
    docker rm "$cid" >/dev/null
    rec P5-AE-D04b "[D-118] non-root tar extract + import: rc=$rc $(tail -2 <<<"$o" | tr '\n' ' ' | cut -c1-200)"
  else
    ko P5-AE-D04 "no extracted archive (run TFS first)"
  fi
  # GE-D04: real script dry run
  gerun() {
    local cid o
    cid="$(docker create --network none -w /src $AI python /src/register_gemini_enterprise.py --project galla-demo-123 --location "$1" \
      --app-id galla-app_1 --reasoning-engine projects/galla-demo-123/locations/asia-south1/reasoningEngines/123 --dry-run)"
    rm -rf "$S/gecopy" && mkdir -p "$S/gecopy" && cp "$R/agent/deploy/register_gemini_enterprise.py" "$S/gecopy/"
    docker cp "$S/gecopy/." "$cid:/src" >/dev/null
    o="$(docker start -a "$cid" 2>&1)"
    echo "rc=$?"
    echo "$o"
    docker rm "$cid" >/dev/null
  }
  g1="$(gerun global)"
  g2="$(gerun us)"
  verdict P5-GE-D04 "dry run: $(head -3 <<<"$g1" | tr '\n' ' ')" \
    'grep -q "^rc=0" <<<"$g1" && grep -qF "\"url\": \"https://discoveryengine.googleapis.com/v1alpha/projects/galla-demo-123/locations/global/collections/default_collection/engines/galla-app_1/assistants/default_assistant/agents\"" <<<"$g1" && grep -q "https://us-discoveryengine.googleapis.com/" <<<"$g2"'
  # RES-D02: backend with exactly the Terraform env -> google, not mock
  cid="$(docker run -d --rm --network none --tmpfs /app/data:uid=10001,gid=10001 -e GOOGLE_CLOUD_PROJECT=galla-demo-123 -e GEMINI_LOCATION=asia-south1 \
    -e GEMINI_AUDIO_MODEL=gemini-3.5-flash-lite -e GEMINI_TEXT_MODEL=gemini-3.5-flash -e DATA_DIR=data -e JWT_SECRET=QAp5abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJ $BI 2>&1)"
  h=""
  for _ in $(seq 1 30); do
    h="$(docker exec "$cid" wget -qO- http://127.0.0.1:8080/healthz 2>/dev/null)" && [[ -n "$h" ]] && break
    sleep 0.5
  done
  docker stop "$cid" >/dev/null 2>&1
  verdict P5-RES-D02 "healthz=$h" 'python3 -c "import json,sys; b=json.loads(sys.argv[1]); sys.exit(0 if (b[\"status\"],b[\"gemini\"],b[\"mock\"])==(\"ok\",\"google\",False) else 1)" "$h"'
  # PAR-D01: every value the current Terraform code accepts (par_tf.py, variables-only roots) passes
  # config.load of the packed agent code. Fix round: the run-1 version hard-coded the old TF rules.
  python3 "$F/par_tf.py" "$VAL" d01 "$S/par-accepted.json"
  cat >"$S/par.py" <<'PY'
import json, sys
sys.path.insert(0, "/src")
from galla_agent import config
base = {"GALLA_API_URL": "https://h", "GALLA_API_EMAIL": "a@b", "GALLA_API_PASSWORD": "pass1234", "GALLA_SHOP_ID": "shop-1"}
bad = []
acc = json.load(open("/src/par-accepted.json"))
for key, v in acc:
    try:
        config.load(dict(base, **{key: v}))
    except config.ConfigError as e:
        bad.append(f"{key}={v!r}: accepted by Terraform, refused by config.load ({e})")
print("\n".join(bad) or f"all {len(acc)} Terraform-accepted values pass config.load")
sys.exit(1 if bad else 0)
PY
  cid="$(docker create --network none -e PYTHONPATH= -w /src $AI python /src/par.py)"
  docker cp "$S/ae_extract/." "$cid:/src" >/dev/null 2>&1
  docker cp "$S/par.py" "$cid:/src/par.py" >/dev/null
  docker cp "$S/par-accepted.json" "$cid:/src/par-accepted.json" >/dev/null
  o="$(docker start -a "$cid" 2>&1)"
  rc=$?
  docker rm "$cid" >/dev/null
  verdict P5-PAR-D01 "[D-98] $(tr '\n' ';' <<<"$o" | cut -c1-300)" '[[ $rc == 0 && -s "$S/par-accepted.json" ]]'
fi

########################################################################## CB
if want CB; then
  echo "== CB"
  Y="$R/deploy/cloudbuild.yaml"
  o="$("${TOOLS[@]}" cb-structure "$Y")"
  verdict P5-CB-D01 "$o" '[[ "$o" == "structure ok" ]]'
  # Fix round 2: values reach the step through its env (Cloud Build substitutes args and env as
  # data); cb-run emulates that and refuses a script that still splices ${_...} (exit 3).
  cbrun() { "${TOOLS[@]}" cb-run "$Y" "$1" "$2" "$3" 2>&1; }
  GOOD_URL=https://galla-api-123456789.asia-south1.run.app
  o="$(cbrun 70de31796058 "$GOOD_URL" asia-south1)"
  rc=$?
  verdict P5-CB-D02 "valid substitutions refused: $o" '[[ $rc == 0 ]]'
  bad=""
  for tag in "" latest -x "a b" "$(printf 'a%.0s' {1..129})"; do
    o="$(cbrun "$tag" "$GOOD_URL" asia-south1)" && bad+="[${tag:0:12}] "
    grep -q "_TAG must be a commit tag" <<<"$o" || bad+="[msg ${tag:0:12}] "
  done
  verdict P5-CB-N03 "accepted: $bad" '[[ -z "$bad" ]]'
  bad=""
  for tag in Latest LATEST; do cbrun "$tag" "$GOOD_URL" asia-south1 >/dev/null && bad+="[$tag] "; done
  verdict P5-CB-N04 "[D-105] accepted: $bad" '[[ -z "$bad" ]]'
  o="$(cbrun 'x" ]] || true; echo PWN; [[ "a' "$GOOD_URL" asia-south1)"
  rc=$?
  verdict P5-CB-N05 "[D-105] injection: rc=$rc out=$(tr '\n' ' ' <<<"$o")" '[[ $rc != 0 ]] && ! grep -q PWN <<<"$o"'
  # CB-N05b (fix-round probe, D-119): a value with a line break ends the quoted here-document early
  rm -f "$S/cbpwn"
  ml=$'x\nGALLA_END_OF_VALUE\n)"; touch '"$S/cbpwn"$'; tag="$(cat <<\'GALLA_END_OF_VALUE\'\nx'
  o="$(cbrun "$ml" "$GOOD_URL" asia-south1)"
  rc=$?
  verdict P5-CB-N05b "[D-119] multi-line _TAG ran a command (marker=$([[ -e $S/cbpwn ]] && echo yes || echo no)) and passed the check (rc=$rc: $o)" '[[ $rc != 0 && ! -e "$S/cbpwn" ]]'
  bad=""
  for u in "" http://x https://x/path https:// https://u@x https://x:443; do
    o="$(cbrun 70de31796058 "$u" asia-south1)" && bad+="[$u] "
    grep -q "_API_URL must be https://host" <<<"$o" || bad+="[msg $u] "
  done
  verdict P5-CB-N06 "accepted: $bad" '[[ -z "$bad" ]]'
  bad=""
  for r in "" "us central1" "asia-south1;x"; do cbrun 70de31796058 "$GOOD_URL" "$r" >/dev/null && bad+="[$r] "; done
  verdict P5-CB-N07 "[D-105] _REGION not checked: $bad" '[[ -z "$bad" ]]'
  verdict P5-CB-D03 "web build arg" 'grep -q "VITE_API_BASE_URL=\${_API_URL}" "$Y" && grep -q "^ARG VITE_API_BASE_URL" "$R/frontend/Dockerfile" && grep -q "import.meta.env.VITE_API_BASE_URL" "$R/frontend/src/lib/api.ts"'
  verdict P5-CB-D04 "test targets / server stage" 'grep -qE "^FROM .* AS test" "$R/backend/Dockerfile" && grep -qE "^FROM .* AS test" "$R/agent/Dockerfile" && grep -qE "^FROM .* AS test" "$R/frontend/Dockerfile" && [[ "$(grep "^FROM" "$R/backend/Dockerfile" | tail -1)" == "FROM alpine:3.20" ]]'
  # .gcloudignore emulation in a throw-away repo (R2)
  GCI="$S/gci"
  rm -rf "$GCI" && git init -q "$GCI" && cp "$R/.gcloudignore" "$GCI/.gitignore"
  # -v also prints a matching negation (!pattern): only a non-negated last match means "ignored"
  ign() { git -C "$GCI" check-ignore --no-index -v "$1" 2>/dev/null | grep -qE "^\.gitignore:[0-9]+:[^!]"; }
  bad=""
  for p in backend/Dockerfile backend/go.mod backend/cmd/server/main.go backend/internal/config/config.go agent/Dockerfile agent/requirements.txt \
    agent/requirements-dev.txt agent/pyproject.toml agent/galla_agent/agent.py agent/tests/conftest.py agent/.env.example frontend/Dockerfile frontend/nginx.conf \
    frontend/package.json frontend/package-lock.json frontend/index.html frontend/tsconfig.json frontend/vite.config.ts frontend/vitest.config.ts frontend/src/main.tsx frontend/public/x; do
    ! ign "$p" || bad+="$p "
  done
  verdict P5-CB-D05 "build inputs excluded: $bad" '[[ -z "$bad" ]]'
  bad=""
  for p in agent/.env backend/.env.local deploy/terraform/envs/demo/terraform.tfvars deploy/terraform/envs/demo/terraform.tfstate deploy/terraform/envs/demo/terraform.tfstate.backup \
    deploy/terraform/envs/demo/.build/x.tar.gz deploy/.venv/x agent/.venv/x frontend/node_modules/x backend/data/store.json .git/HEAD qa/x mobile/x; do
    ign "$p" || bad+="$p "
  done
  verdict P5-CB-N01 "uploaded: $bad" '[[ -z "$bad" ]]'
  bad=""
  for p in data/x x.db x.sqlite3 x.log docker-compose.override.yml docker-compose.local.yml x.local coverage/x; do ign "$p" || bad+="$p "; done
  verdict P5-CB-N02 "[D-111] uploaded although git-ignored: $bad" '[[ -z "$bad" ]]'
fi

########################################################################## MK (stub PATH, C-4)
if want MK; then
  echo "== MK"
  calls_reset
  o="$(mk)"
  rc=$?
  verdict P5-MK-D01 "help" '[[ $rc == 0 ]] && grep -q "Galla AI cloud orchestration" <<<"$o" && calls_empty'
  o="$(mkpw -n cloud-up $P ALLOW_DIRTY=1)"
  echo "$o" >"$S/out/mk-d02.txt"
  TAGI="$(grep -oE '_TAG=[^,]+' <<<"$o" | head -1 | cut -d= -f2)"
  TAGD="$(grep -oE 'image_tag=[^ ]+' <<<"$o" | head -1 | cut -d= -f2)"
  order="$(python3 - "$S/out/mk-d02.txt" "$R" <<'PY'
import re, sys
text = open(sys.argv[1]).read(); R = sys.argv[2]
pats = [rf"terraform -chdir={R}/deploy/terraform/bootstrap init -input=false",
        rf"terraform -chdir={R}/deploy/terraform/bootstrap apply -input=false +-var project_id=galla-demo-123 -var region=asia-south1 -var state_bucket=galla-demo-123-galla-tfstate",
        rf"envs/demo init -input=false -reconfigure -backend-config=bucket=galla-demo-123-galla-tfstate",
        r"envs/demo apply -input=false +-var project_id=galla-demo-123 -var region=asia-south1 -target=module.iam -target=module.artifact_registry -target=module.storage -target=module.secrets",
        r"gcloud projects describe galla-demo-123",
        r"gcloud builds submit .*--substitutions=_REGION=asia-south1,_REPO=\$\$?repo,_TAG=[^,]+,_API_URL=https://galla-api-\$\$?number\.asia-south1\.run\.app",
        rf"envs/demo apply -input=false +-var project_id=galla-demo-123 -var region=asia-south1 -var image_tag=\S+ -var python={R}/deploy/\.venv/bin/python",
        r"smoke\.sh"]
pos = 0
for p in pats:
    m = re.search(p, text[pos:], re.S)
    if not m:
        print("missing/out of order:", p); sys.exit(1)
    pos += m.end()
PY
)"
  verdict P5-MK-D02 "$order tags=$TAGI/$TAGD" '[[ -z "$order" && -n "$TAGI" && "$TAGI" == "$TAGD" ]] && ! grep -q -- "-auto-approve" <<<"$o" && ! grep -qF "$NEEDLE" <<<"$o"'
  rec P5-MK-D02 "observation: TF_VARS always passes -var region=\$(REGION), which overrides a region set in terraform.tfvars"
  calls_reset
  g1="$(mk guard-project $P)"; r1=$?
  g2="$(mkpw guard-password)"; r2=$?
  g3="$(mk guard-clean ALLOW_DIRTY=1)"; r3=$?
  mkdir -p "$S/tools4" && for t in terraform gcloud python3 curl; do cp "$STUB/terraform" "$S/tools4/$t" 2>/dev/null || true; done; for t in git head; do ln -sf "/usr/bin/$t" "$S/tools4/$t"; done
  g4="$(env PATH="$S/tools4" /usr/bin/make -s --no-print-directory -C "$R/deploy" guard-tools 2>&1)"; r4=$?
  verdict P5-MK-D03 "rc=$r1/$r2/$r3/$r4 out=$g1$g2$g3$g4" '[[ "$r1$r2$r3$r4" == 0000 && -z "$g1$g2$g3$g4" ]] && calls_empty'
  commit="$(git -C "$R" rev-parse --short=12 HEAD)"
  t1="$(mkpw -n deploy $P DIRTY= | grep -oE 'image_tag=[^ ]+' | cut -d= -f2)"
  t2="$(mkpw -n deploy $P ALLOW_DIRTY=1 | grep -oE 'image_tag=[^ ]+' | cut -d= -f2)"
  verdict P5-MK-D04 "clean=$t1 dirty=$t2" '[[ "$t1" == "$commit" && "$t2" =~ ^${commit}-dirty-[0-9]{14}$ && "$t2" =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]'
  o="$(for tg in bootstrap infra deploy cloud-down; do mkpw -n "$tg" $P AUTO_APPROVE=1 ALLOW_DIRTY=1; done)"
  verdict P5-MK-D05 "apply/destroy without -auto-approve" '! grep -E "terraform .* (apply|destroy) " <<<"$o" | grep -v -- "-auto-approve" | grep -q . && [[ $(grep -cE "terraform .* (apply|destroy) .*-auto-approve" <<<"$o") -ge 4 ]]'
  o="$(mkpw -n cloud-down $P)"
  verdict P5-MK-D06 "cloud-down: $o" '[[ $(grep -c "destroy" <<<"$o") == 1 ]] && grep -qE "envs/demo destroy -input=false +-var project_id=galla-demo-123 -var region=asia-south1$" <<<"$o" && ! grep -q bootstrap <<<"$o" && ! grep -q -- -auto-approve <<<"$o"'
  o="$(mk -n venv)"
  verdict P5-MK-D07 "venv: $o" 'grep -q "python3 -m venv $R/deploy/.venv" <<<"$o" && grep -q "pip install --quiet httpx==0.28.1" <<<"$o" && [[ ! -e "$R/deploy/.venv" ]]'
  o8="$(mkpw -n -j4 cloud-up $P ALLOW_DIRTY=1)"
  ord() { grep -oE "bootstrap init|bootstrap apply|reconfigure|-target=module.iam|projects describe|builds submit|image_tag=|smoke.sh" <<<"$1" | awk '!s[$0]++' | tr '\n' ,; }
  verdict P5-MK-D08 "order -j4: $(ord "$o8")" '[[ "$(ord "$o8")" == "$(ord "$(cat "$S/out/mk-d02.txt")")" ]]'
  # MK-N01: bad project ids, real runs (cloud-up: its guard prerequisites only, never the target itself)
  grep -q "^cloud-up: guard-project guard-password guard-clean guard-tools$" "$R/deploy/Makefile" || echo "WARN: cloud-up prerequisites changed"
  bad=""
  for pj in "" Galla a galla_demo galla-demo-1234567890123456789x galla-demo-; do
    for tg in bootstrap infra images deploy smoke cloud-down "guard-project guard-password guard-clean guard-tools"; do
      calls_reset
      # shellcheck disable=SC2086
      o="$(mkpw $tg PROJECT="$pj" ALLOW_DIRTY=1)"
      rc=$?
      [[ $rc == 2 ]] && grep -q "Set PROJECT=<google cloud project id>" <<<"$o" && calls_empty || bad+="[$tg '$pj' rc=$rc] "
    done
  done
  verdict P5-MK-N01 "$bad" '[[ -z "$bad" ]]'
  # MK-N02 [D-91]
  rm -f "$S/inj"
  calls_reset
  o="$(mk guard-project PROJECT="x\" ]] || true; touch $S/inj; [[ \"a")"
  rc=$?
  verdict P5-MK-N02 "[D-91] payload ran before the guard failed (rc=$rc, marker=$([[ -e $S/inj ]] && echo yes || echo no))" '[[ $rc == 2 && ! -e "$S/inj" ]] && calls_empty'
  # MK-N03 [D-91]
  rm -f "$S/inj2"
  calls_reset
  o="$(mkpw bootstrap $P "REGION=asia-south1;touch $S/inj2")"
  rc=$?
  cl="$(tr '\n' ';' <"$S/calls.log")"
  o2="$(mkpw -n images $P ALLOW_DIRTY=1 'REGION=us central1')"
  rc2=$?
  verdict P5-MK-N03 "[D-91] no REGION guard: rc=$rc calls=$cl; -n images rc=$rc2 renders unquoted region" \
    '[[ $rc == 2 && ! -e "$S/inj2" && -z "$cl" ]] && { [[ $rc2 == 2 ]] || ! grep -q "us central1" <<<"$o2"; }'
  # MK-N04 [D-91, D-115]
  bad=""
  rm -f "$S/inj3"
  for spec in "images TAG=x;touch_$S/inj3" "deploy TAG=x;touch_$S/inj3" "bootstrap STATE_BUCKET=b;touch_$S/inj3" "deploy PYTHON=p;touch_$S/inj3" \
    "deploy PYTHON=a_b" "images TAG=" "deploy TAG=" "images TAG=a_b" "deploy TAG=a_b"; do
    tg="${spec%% *}"
    kv="${spec#* }"
    kv="${kv//;touch_/;touch }"
    kv="${kv//=a_b/=a b}"
    calls_reset
    o="$(mkpw "$tg" $P ALLOW_DIRTY=1 "$kv")"
    rc=$?
    [[ $rc == 2 ]] && calls_empty && [[ ! -e "$S/inj3" ]] || bad+="[$tg $kv rc=$rc calls=$(head -1 "$S/calls.log" | cut -c1-30)] "
  done
  verdict P5-MK-N04 "[D-91][D-115] $bad" '[[ -z "$bad" ]]'
  # MK-N05
  bad=""
  for pw in unset empty; do
    for tg in infra deploy cloud-down "guard-project guard-password guard-clean guard-tools"; do
      calls_reset
      # shellcheck disable=SC2086
      if [[ $pw == unset ]]; then o="$(mk $tg $P ALLOW_DIRTY=1)"; else o="$(env TF_VAR_agent_password= PATH="$PATH_STUB" /usr/bin/make -s --no-print-directory -C "$R/deploy" $tg $P ALLOW_DIRTY=1 2>&1)"; fi
      rc=$?
      [[ $rc == 2 ]] && grep -q "Export TF_VAR_agent_password" <<<"$o" && calls_empty || bad+="[$pw $tg rc=$rc] "
    done
  done
  verdict P5-MK-N05 "$bad" '[[ -z "$bad" ]]'
  # MK-N06 [D-94]
  o="$(mk guard-password TF_VAR_agent_password=x)"
  rc=$?
  verdict P5-MK-N06 "[D-94] command-line password accepted (rc=$rc)" '[[ $rc == 2 ]]'
  # MK-N07
  lines="$(grep -n TF_VAR_agent_password "$R/deploy/Makefile" | grep -vE '^[0-9]+:#|^[0-9]+:guard-password|^[0-9]+:\s+@\[\[ -n "\$\$\{TF_VAR_agent_password|SMOKE_PASSWORD=')"
  o="$(for tg in cloud-up bootstrap infra images deploy smoke cloud-down; do mkpw -n "$tg" $P ALLOW_DIRTY=1; done)"
  verdict P5-MK-N07 "unexpected uses: $lines" '[[ -z "$lines" ]] && ! grep -qF "$NEEDLE" <<<"$o"'
  # MK-N08 (cloud-up: its guard chain, never the target)
  calls_reset
  o1="$(mk guard-clean)"; r1=$?
  o2="$(mkpw guard-project guard-password guard-clean guard-tools $P)"; r2=$?
  verdict P5-MK-N08 "dirty tree: rc=$r1/$r2" '[[ $r1 == 2 && $r2 == 2 ]] && grep -q "Uncommitted changes" <<<"$o1$o2" && calls_empty'
  # MK-N09 [D-92]
  a0="$(mkpw -n infra $P AUTO_APPROVE=0)"
  af="$(mkpw -n infra $P AUTO_APPROVE=false)"
  calls_reset
  mk guard-clean ALLOW_DIRTY=0 >/dev/null
  rc=$?
  verdict P5-MK-N09 "[D-92] AUTO_APPROVE=0/false adds -auto-approve; ALLOW_DIRTY=0 rc=$rc" '! grep -q -- -auto-approve <<<"$a0$af" && [[ $rc == 2 ]]'
  # MK-N10 [D-93]: date shim returns a new second on every call
  DS="$S/dateshim"
  mkdir -p "$DS"
  printf '#!/bin/bash\nn=$(( $(cat "%s/date.n" 2>/dev/null || echo 0) + 1 ))\necho $n >"%s/date.n"\nprintf "202612050000%%02d\\n" "$n"\n' "$S" "$S" >"$DS/date"
  chmod +x "$DS/date"
  rm -f "$S/date.n"
  o="$(env -u AUTO_APPROVE -u TAG TF_VAR_agent_password="$NEEDLE" PATH="$DS:$PATH_STUB" /usr/bin/make -s --no-print-directory -C "$R/deploy" -n cloud-up $P ALLOW_DIRTY=1 2>&1)"
  tags="$( { grep -oE 'make images TAG=[^ ]+|make deploy TAG=[^ ]+|_TAG=[^,]+|image_tag=[^ ]+' <<<"$o" | sed 's/.*=//'; } | sort -u | tr '\n' ' ')"
  verdict P5-MK-N10 "[D-93] tags seen in one cloud-up: $tags" '[[ $(wc -w <<<"$tags") == 1 ]]'
  # MK-N11 [D-93] (R12b)
  calls_reset
  o="$(mkpw deploy $P)"
  rc=$?
  cl="$(head -1 "$S/calls.log")"
  tb="$(mkpw -n deploy $P ALLOW_DIRTY=1 | grep -oE 'image_tag=[^ ]+' | cut -d= -f2)"
  verdict P5-MK-N11 "[D-93] deploy alone in a dirty tree: rc=$rc first call='$cl'; -n tag=$tb (no tag file of the last build)" \
    '{ [[ $rc == 2 ]] && calls_empty; } || [[ -f "$R/deploy/.last-image-tag" && "$tb" == "$(cat "$R/deploy/.last-image-tag")" ]]'
  # MK-N12
  bad=""
  for miss in terraform gcloud python3 curl; do
    d="$S/tools-$miss"
    rm -rf "$d" && mkdir -p "$d"
    for t in terraform gcloud python3 curl; do [[ $t == "$miss" ]] || cp "$STUB/terraform" "$d/$t"; done
    for t in git head; do ln -s "/usr/bin/$t" "$d/$t"; done
    o="$(env PATH="$d" /usr/bin/make -s --no-print-directory -C "$R/deploy" guard-tools 2>&1)"
    rc=$?
    [[ $rc == 2 ]] && grep -q "$miss not found on PATH" <<<"$o" || bad+="[$miss rc=$rc] "
  done
  verdict P5-MK-N12 "$bad" '[[ -z "$bad" ]]'
  rec P5-MK-N12 "P3 row: images and deploy do not depend on guard-tools ($(grep -E '^(images|deploy):' "$R/deploy/Makefile" | tr '\n' ' '))"
  # MK-N13 / MK-N18 [D-115]
  mkdir -p "$S/nogit"
  o1="$(mkpw -n deploy $P ROOT="$S/nogit")"
  o2="$(mkpw -n images $P ROOT="$S/nogit" ALLOW_DIRTY=1)"
  calls_reset
  o3="$(mkpw deploy $P ROOT="$S/nogit")"
  rc=$?
  verdict P5-MK-N13 "[D-115] outside git: rendered '$(grep -oE 'image_tag=[^ ]*' <<<"$o1")' / '$(grep -oE '_TAG=[^,]*' <<<"$o2")', real rc=$rc calls=$(head -1 "$S/calls.log" | cut -c1-40)" \
    '! grep -qE "image_tag=( |$)" <<<"$o1" && ! grep -qE "_TAG=(,|-dirty)" <<<"$o2" && [[ $rc == 2 ]] && calls_empty'
  bad=""
  for v in "TAG=" "TAG=a b"; do
    o="$(mkpw -n deploy $P "$v")"
    grep -qE "image_tag=( |$)|image_tag=a b" <<<"$o" && bad+="[-n $v renders $(grep -oE 'image_tag=[^-]*' <<<"$o" | head -1)] "
  done
  calls_reset
  o="$(mkpw deploy $P TAG=)"
  rc=$?
  [[ $rc == 2 ]] && calls_empty || bad+="[real TAG= rc=$rc calls=$(head -1 "$S/calls.log" | cut -c1-40)] "
  verdict P5-MK-N18 "[D-115] $bad" '[[ -z "$bad" ]]'
  # MK-N15 (Q-4, R5): per-subcommand stubs, order of calls
  S15="$S/stub15"
  rm -rf "$S15" && mkdir -p "$S15"
  cat >"$S15/terraform" <<EOF
#!/bin/bash
sub=""; for a in "\$@"; do [[ \$a == -* ]] || { sub=\$a; break; }; done
echo "terraform \$sub \$*" >>"$S/calls15.log"
case "\$sub" in
  init) exit 0 ;;
  output) [[ "\$*" == *"-raw build_service_account"* ]] && exit 1; exit 99 ;;
  *) exit 99 ;;
esac
EOF
  cat >"$S15/gcloud" <<EOF
#!/bin/bash
echo "gcloud \$*" >>"$S/calls15.log"
[[ "\$1 \$2" == "projects describe" ]] && { echo 123456789; exit 0; }
exit 99
EOF
  cp "$STUB/python3" "$S15/python3"
  chmod +x "$S15"/*
  : >"$S/calls15.log"
  if [[ "$(PATH="$S15:/usr/bin:/bin" command -v terraform)" == "$S15/terraform" && "$(PATH="$S15:/usr/bin:/bin" command -v gcloud)" == "$S15/gcloud" ]]; then
    o="$(env -u AUTO_APPROVE -u TAG TF_VAR_agent_password="$NEEDLE" PATH="$S15:/usr/bin:/bin" /usr/bin/make -s --no-print-directory -C "$R/deploy" images $P ALLOW_DIRTY=1 2>&1)"
    rc=$?
    seq15="$(awk '{print $1, $2}' "$S/calls15.log" | tr '\n' ';')"
    verdict P5-MK-N15 "rc=$rc calls=$seq15" '[[ $rc != 0 ]] && grep -q "^terraform init" "$S/calls15.log" && [[ "$(grep -oE " init -input|projects describe|output -raw build_service_account|builds" "$S/calls15.log" | tr "\n" ,)" == " init -input,projects describe,output -raw build_service_account," ]]'
  else
    ko P5-MK-N15 "stub PATH check failed"
  fi
  [[ ! -e "$R/deploy/.venv" ]] || ko P5-CHK-D02 "deploy/.venv exists after the MK cases"
fi

########################################################################## LEAK (repo verbose run)
if want LEAK; then
  echo "== LEAK"
  tfinit "$R/deploy/terraform/envs/demo"
  o="$("$TFBIN" -chdir="$R/deploy/terraform/envs/demo" test -no-color -verbose -filter=tests/qa_p5_env.tftest.hcl 2>&1)"
  rc=$?
  verdict P5-LEAK-N05 "set -x line carries a secret" '! mkpw -n images $P ALLOW_DIRTY=1 | grep -qF "$NEEDLE"'
  # LEAK-N01 also on the repo (non-instrumented) tree
  if [[ $rc == 0 ]] && ! grep -qF "$NEEDLE" <<<"$o" && grep -qE "secret_data += \(sensitive value\)" <<<"$o"; then
    ok P5-LEAK-N01 "repo (non-instrumented) verbose run: needle absent, secret_data sensitive"
  else
    ko P5-LEAK-N01 "repo verbose run rc=$rc: leaked or no sensitive marker"
  fi
fi

########################################################################## CHK
if want CHK; then
  echo "== CHK"
  MANB="$S/manifest.check-before"
  manifest "$MANB"
  o="$(env PATH="$(dirname "$TFBIN"):/usr/local/bin:/usr/bin:/bin" /usr/bin/make -C "$R/deploy" check 2>&1)"
  rc=$?
  echo "$o" >"$S/out/make-check.txt"
  MANA="$S/manifest.check-after"
  manifest "$MANA"
  base_ok=1
  for l in "ok    fmt" "ok    tflint" "ok    bash -n smoke.sh" "ok    bash -n check.sh" "ok    shellcheck" "ok    cloudbuild.yaml structure"; do grep -qF "$l" <<<"$o" || base_ok=0; done
  [[ $(grep -c ": validate$" <<<"$o") == 9 ]] || base_ok=0
  # map every failing run to a defect file (per-root, per-file runs)
  unmapped=""
  failing=""
  for d in "$R"/deploy/terraform/bootstrap "$R"/deploy/terraform/envs/demo "$R"/deploy/terraform/modules/*; do
    for f in "$d"/tests/*.tftest.hcl; do
      r="$("$TFBIN" -chdir="$d" test -no-color -filter="tests/$(basename "$f")" 2>&1)" && continue
      b="$(basename "$f")"
      failing+="$b "
      [[ $b == qa_p5_defects_* ]] || unmapped+="$b "
    done
  done
  echo "$failing" >"$S/out/failing-files.txt"
  verdict P5-GE-D01 "existing gemini_enterprise tests (no app id: count 0, registered false) not green" 'grep -qE "^ok    modules/gemini_enterprise: test" <<<"$o"'
  verdict P5-CHK-D01 "make check rc=$rc base_ok=$base_ok; failing non-defect files: ${unmapped:-none}" '[[ $base_ok == 1 && -z "$unmapped" ]]'
  # R3: identical manifests; only allowed new files under .build
  newbuild="$(comm -13 "$MAN0.build" "$MANA.build" | grep -vE 'envs/demo/.build/galla-agent-source.tar.gz|modules/agent_engine/.build/test-agent-source.tar.gz')"
  verdict P5-CHK-D02 "repo changed by make check / harness: $(diff "$MANB" "$MANA" | head -3 | tr '\n' ' ') $newbuild" \
    'diff -q "$MANB" "$MANA" >/dev/null && [[ -z "$newbuild" && ! -e "$R/deploy/.venv" ]]'
  # CHK-N01: tflint missing
  d="$S/path-notflint"
  rm -rf "$d" && mkdir -p "$d"
  for t in terraform python3 bash dirname; do ln -s "$(command -v $t)" "$d/$t"; done
  o="$(env PATH="$d" /bin/bash "$R/deploy/check.sh" 2>&1)"
  rc=$?
  verdict P5-CHK-N01 "rc=$rc $o" '[[ $rc == 2 ]] && grep -q "check: tflint not found on PATH" <<<"$o" && ! grep -q "== terraform fmt" <<<"$o"'
  chkfault() { # NAME -> tree with existing tests (no QA files); prints the check output
    local tt
    tt="$(mktree "$1" keep-tests)"
    echo "$tt"
  }
  runcheck() { env PATH="$(dirname "$TFBIN"):/usr/local/bin:/usr/bin:/bin" /bin/bash "$1/deploy/check.sh" 2>&1; }
  t="$(chkfault chk2)"
  printf '\nlocals {\n  qa_misformatted   =   1\n}\n' >>"$t/deploy/terraform/modules/iam/main.tf"
  o="$(runcheck "$t")"; rc=$?
  verdict P5-CHK-N02 "rc=$rc" '[[ $rc == 1 ]] && grep -q "^FAIL  fmt" <<<"$o" && grep -q "ok    tflint\|FAIL  tflint" <<<"$o"'
  t="$(chkfault chk3)"
  printf 'mock_provider "google" {}\nvariables {\n  project_id = "galla-demo-123"\n}\nrun "qa_fail" {\n  command = plan\n  assert {\n    condition     = var.project_id == \"never\"\n    error_message = \"deliberate\"\n  }\n}\n' >"$t/deploy/terraform/modules/iam/tests/qa_fail.tftest.hcl"
  o="$(runcheck "$t")"; rc=$?
  verdict P5-CHK-N03 "rc=$rc" '[[ $rc == 1 ]] && grep -q "^FAIL  modules/iam: test" <<<"$o" && grep -q "deliberate" <<<"$o"'
  t="$(chkfault chk4)"
  python3 - "$t/deploy/cloudbuild.yaml" <<'PY'
import sys
p = sys.argv[1]; s = open(p).read()
s = s.replace('galla-api:${_TAG}"\n  - ', 'galla-api:latest"\n  - ', 1) if 'images:\n  - "${_REGION}-docker.pkg.dev/$PROJECT_ID/${_REPO}/galla-api:${_TAG}"' in s else s
s = s.replace('images:\n  - "${_REGION}-docker.pkg.dev/$PROJECT_ID/${_REPO}/galla-api:${_TAG}"', 'images:\n  - "${_REGION}-docker.pkg.dev/$PROJECT_ID/${_REPO}/galla-api:latest"')
s = s.replace("    waitFor: [test-backend, test-agent, test-frontend]\n    args:\n      - build", "    waitFor: [test-backend, test-agent]\n    args:\n      - build")
s = s.replace("  logging: CLOUD_LOGGING_ONLY\n", "")
open(p, "w").write(s)
PY
  o="$(runcheck "$t")"; rc=$?
  verdict P5-CHK-N04 "rc=$rc $(grep -A3 'scripts and cloudbuild' <<<"$o" | tail -3 | tr '\n' ' ')" \
    '[[ $rc == 1 ]] && grep -q "^images must be" <<<"$o" && grep -q "build-web must wait for every test step" <<<"$o" && grep -q "options.logging must be CLOUD_LOGGING_ONLY" <<<"$o" && grep -q "^FAIL  cloudbuild.yaml" <<<"$o"'
  t="$(chkfault chk5)"
  printf '\nif then\n' >>"$t/deploy/smoke.sh"
  o="$(runcheck "$t")"; rc=$?
  verdict P5-CHK-N05 "rc=$rc" '[[ $rc == 1 ]] && grep -q "^FAIL  bash -n smoke.sh" <<<"$o"'
fi

########################################################################## end
# LEAK-N02: the needle of every QA run is nowhere in deploy/ or agent/ (ignored folders included)
hits="$(grep -rlF --exclude="qa_p5_*.tftest.hcl" "$NEEDLE" "$R/deploy" "$R/agent" 2>/dev/null | head -5)"
verdict P5-LEAK-N02 "needle found in: $hits" '[[ -z "$hits" ]]'
MANZ="$S/manifest.end"
manifest "$MANZ"
if ! diff -q "$MAN0" "$MANZ" >/dev/null; then
  ko P5-CHK-D02b "repo changed during the harness: $(diff "$MAN0" "$MANZ" | head -5 | tr '\n' ' ')"
fi
echo
echo "== summary"
cut -f2 "$RES" | sort | uniq -c
grep -qP '\tFAIL\t' "$RES" && exit 1
exit 0
