#!/usr/bin/env bash
# Checks of the GKE manifests (execution-plan P16): make -C deploy k8s-check, and part of
# make -C deploy check. No cluster and no cloud credentials needed.
#
#   1. render both overlays (kubectl kustomize, or kustomize)
#   2. kubeconform: Kubernetes 1.33 schemas plus the CRDs used (KEDA, GKE Ingress types,
#      SecretProviderClass) from the datree CRDs catalog; nothing may be skipped
#   3. conftest: deploy/k8s/policy (resources, probes, non-root, read-only root, no privilege,
#      no Kubernetes Secrets, default-deny NetworkPolicies, every Deployment autoscaled)
#   4. no placeholder left after the replacements; skaffold diagnose when skaffold is installed
#
# kubeconform and conftest come from PATH, else from their pinned images through docker.
# The schemas are downloaded on first use. Exit 1 if any check failed.

set -uo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
deploy="$(dirname "$here")"
failures=0
ok() { echo "ok    $1"; }
bad() { echo "FAIL  $1"; failures=$((failures + 1)); }

KUBECONFORM_IMAGE="ghcr.io/yannh/kubeconform:v0.8.0"
CONFTEST_IMAGE="openpolicyagent/conftest:v0.71.1"
CRD_SCHEMAS='https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json'

out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT

render() {
  if command -v kubectl >/dev/null; then kubectl kustomize "$1"
  elif command -v kustomize >/dev/null; then kustomize build "$1"
  elif command -v docker >/dev/null; then
    docker run --rm -v "$here":/k8s:ro --entrypoint /bin/kubectl \
      registry.k8s.io/kubectl:v1.33.0 kustomize "/k8s/overlays/${1##*/}"
  else echo "k8s-check: kubectl, kustomize or docker is needed" >&2; return 2; fi
}

# Run a tool from PATH or its image; the rendered files are mounted at /w.
tool() {
  local name="$1" image="$2"; shift 2
  if command -v "$name" >/dev/null; then
    (cd "$out" && "$name" "$@")
  elif command -v docker >/dev/null; then
    docker run --rm -v "$out":/w -v "$here/policy":/policy:ro -w /w "$image" "$@"
  else
    echo "k8s-check: $name not found and docker unavailable" >&2; return 2
  fi
}

for env in staging prod; do
  if render "$here/overlays/$env" >"$out/$env.yaml"; then ok "render $env ($(grep -c '^kind:' "$out/$env.yaml") objects)"; else bad "render $env"; fi
  hosts='API_HOST|APP_HOST|MOBILE_HOST|DOMAIN_(WEB|WWW|MOBILE|API)_HOST'
  if grep -nE "PROJECT_ID|@GSA_DOMAIN|: ($hosts|INGRESS_IP_NAME)\$|- ($hosts)\$" "$out/$env.yaml"; then
    bad "$env: placeholder left after replacements"
  else
    ok "$env: no placeholder left"
  fi
done

# Cloud SQL instance connection name <project>:<region>:<instance> (terraform output
# cloudsql_connection_name); the Auth Proxy sidecars cannot start with anything else.
for env in staging prod; do
  conn="$(sed -n 's/^CLOUDSQL_CONNECTION_NAME=//p' "$here/overlays/$env/settings.env")"
  if [[ "$conn" =~ ^[a-z][a-z0-9-]{4,28}[a-z0-9]:[a-z]+-[a-z]+[0-9]+:[a-z][a-z0-9-]*$ ]]; then
    ok "$env: Cloud SQL connection name $conn"
  else
    bad "$env: CLOUDSQL_CONNECTION_NAME must be <project>:<region>:<instance>, got '$conn'"
  fi
done

policy_dir="$here/policy"
[[ -n "$(command -v conftest)" ]] || policy_dir=/policy

if res="$(tool kubeconform "$KUBECONFORM_IMAGE" -strict -summary -kubernetes-version 1.33.0 \
  -schema-location default -schema-location "$CRD_SCHEMAS" staging.yaml prod.yaml 2>&1)"; then
  if grep -q 'Skipped: 0' <<<"$res"; then ok "kubeconform: $(tail -1 <<<"$res")"; else echo "$res"; bad "kubeconform skipped resources"; fi
else
  echo "$res" | tail -20; bad "kubeconform"
fi

if res="$(tool conftest "$CONFTEST_IMAGE" test --combine --no-color -p "$policy_dir" staging.yaml prod.yaml 2>&1)"; then
  ok "conftest: $(tail -1 <<<"$res")"
else
  echo "$res" | tail -30; bad "conftest"
fi

if command -v skaffold >/dev/null; then
  for p in staging prod; do
    if (cd "$deploy" && SKAFFOLD_COLLECT_METRICS=false skaffold diagnose --yaml-only -p "$p" >/dev/null); then ok "skaffold diagnose $p"; else bad "skaffold diagnose $p"; fi
  done
else
  echo "skip  skaffold diagnose (skaffold not installed)"
fi

if ((failures > 0)); then echo "k8s-check: $failures check(s) failed"; exit 1; fi
echo "k8s-check: all checks passed"
