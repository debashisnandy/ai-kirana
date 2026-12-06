#!/usr/bin/env bash
# Offline checks of the deployment code (execution-plan P5): no cloud credentials needed.
#
#   deploy/check.sh            # or: make -C deploy check
#
#   1. terraform fmt -check (all of deploy/terraform)
#   2. terraform init -backend=false + validate, for bootstrap, envs/demo and every module
#   3. terraform test (mock Google provider) wherever a tests/ folder exists
#   4. tflint --recursive (terraform + google rulesets, deploy/terraform/.tflint.hcl)
#   5. shell syntax of smoke.sh and check.sh; cloudbuild.yaml parses and pushes only tagged images
#   6. GKE manifests: deploy/k8s/check.sh (render, kubeconform, conftest; P16)
#
# Needs terraform >= 1.9 and tflint on PATH (and network for the first provider download).
# Set TF_PLUGIN_CACHE_DIR to reuse providers between runs. Exit 1 if any check failed.

set -uo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
tf="$here/terraform"
failures=0

step() { printf '\n== %s\n' "$1"; }
ok() { echo "ok    $1"; }
bad() { echo "FAIL  $1"; failures=$((failures + 1)); }

for tool in terraform tflint python3 bash; do
  command -v "$tool" >/dev/null || { echo "check: $tool not found on PATH" >&2; exit 2; }
done

step "terraform fmt"
if terraform -chdir="$tf" fmt -check -recursive -diff; then ok "fmt"; else bad "fmt (run: terraform -chdir=deploy/terraform fmt -recursive)"; fi

roots=("$tf/bootstrap" "$tf/envs/demo" "$tf/envs/demo-k8s")
for m in "$tf"/modules/*/; do roots+=("${m%/}"); done

step "terraform validate and test"
for d in "${roots[@]}"; do
  name="${d#"$tf"/}"
  if ! out="$(terraform -chdir="$d" init -backend=false -input=false -no-color 2>&1)"; then
    echo "$out" | tail -5
    bad "$name: init"
    continue
  fi
  if out="$(terraform -chdir="$d" validate -no-color 2>&1)"; then ok "$name: validate"; else echo "$out"; bad "$name: validate"; fi
  if [[ -d "$d/tests" ]]; then
    if out="$(terraform -chdir="$d" test -no-color 2>&1)"; then
      ok "$name: test ($(echo "$out" | grep -Eo '[0-9]+ passed' | tail -1))"
    else
      echo "$out" | grep -Ev '^\s*$' | tail -25
      bad "$name: test"
    fi
  fi
done

step "tflint"
if (cd "$tf" && tflint --init --config "$tf/.tflint.hcl" >/dev/null && tflint --recursive --config "$tf/.tflint.hcl"); then ok "tflint"; else bad "tflint"; fi

step "no default login (v3)"
# The pre-v3 demo login may appear only in smoke.sh's check that it is refused (tagged
# legacy-login-check). The address is split here so this file does not match itself.
old_login="owner@""mondal.store"
if hits="$(grep -rnF "$old_login" "$here" --exclude-dir=.terraform --exclude-dir=.build | grep -v 'legacy-login-check')"; then
  echo "$hits"; bad "the old demo login is still in deploy/"
else
  ok "no default login in deploy/"
fi
# agent_email must have no default (there is no default account).
if awk '/^variable "agent_email"/{f=1} f&&/^}/{exit} f&&/^[[:space:]]*default[[:space:]]*=/{found=1} END{exit !found}' "$tf/envs/demo/variables.tf"; then
  bad "agent_email has a default"
else
  ok "agent_email has no default"
fi

step "scripts and cloudbuild.yaml"
for s in "$here/smoke.sh" "$here/check.sh" "$here/k8s/check.sh"; do
  if bash -n "$s"; then ok "bash -n $(basename "$s")"; else bad "bash -n $(basename "$s")"; fi
done
if command -v shellcheck >/dev/null; then
  if shellcheck "$here/smoke.sh" "$here/check.sh" "$here/k8s/check.sh"; then ok "shellcheck"; else bad "shellcheck"; fi
else
  echo "skip  shellcheck (not installed)"
fi
if python3 - "$here/cloudbuild.yaml" <<'PY'
import re, sys
try:
    import yaml
except ImportError:
    print("skip  cloudbuild.yaml structure (PyYAML not installed)")
    sys.exit(0)
doc = yaml.safe_load(open(sys.argv[1], encoding="utf-8"))
steps = {s["id"]: s for s in doc["steps"]}
images = doc["images"]
problems = []
if not all(re.fullmatch(r'"?\$\{_REGION\}-docker\.pkg\.dev/\$PROJECT_ID/\$\{_REPO\}/galla-(api|web):\$\{_TAG\}"?', i) for i in images):
    problems.append("images must be <region>-docker.pkg.dev/$PROJECT_ID/<repo>/galla-{api,web}:${_TAG}")
for b in ("build-api", "build-web"):
    if set(steps[b].get("waitFor", [])) != {"test-backend", "test-agent", "test-frontend"}:
        problems.append(f"{b} must wait for every test step")
if doc.get("options", {}).get("logging") != "CLOUD_LOGGING_ONLY":
    problems.append("options.logging must be CLOUD_LOGGING_ONLY (user-managed build account)")
if problems:
    print("\n".join(problems))
    sys.exit(1)
print("ok    cloudbuild.yaml structure")
PY
then :; else bad "cloudbuild.yaml"; fi

step "GKE manifests (deploy/k8s)"
if bash "$here/k8s/check.sh"; then ok "k8s-check"; else bad "k8s-check"; fi

echo
if ((failures > 0)); then
  echo "check: $failures check(s) failed"
  exit 1
fi
echo "check: all checks passed"
