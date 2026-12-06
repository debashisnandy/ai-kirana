#!/usr/bin/env bash
# Run a judge-shop migration with the production Cloud Deploy image and migrator identity.
set -euo pipefail

project=build-with-gemini-516904
shop="shop-c57d64faaf61"
here="$(cd "$(dirname "$0")" && pwd)"
context="gke_${project}_asia-south1_galla"
kube=(kubectl --context="$context" -n galla)
bucket="$(terraform -chdir="$here/terraform/envs/demo" output -raw data_bucket)"
repository="$(terraform -chdir="$here/terraform/envs/demo" output -raw repository_url)"
image="${GALLA_MIGRATE_IMAGE:?set GALLA_MIGRATE_IMAGE to the production migrate digest}"
[[ "${image%@*}" == "$repository/migrate" && "${image##*@}" =~ ^sha256:[a-f0-9]{64}$ ]] ||
  { echo "Expected the Galla migrate image digest" >&2; exit 2; }

case "${1:-}" in
  import-dry-run) args=(import-store --dry-run --object "gs://$bucket/store.json");;
  import) args=(import-store --object "gs://$bucket/store.json");;
  reset)
    [[ "${2:-}" == "$shop" ]] || { echo "Confirm the demo shop id to reset" >&2; exit 2; }
    args=(demo-reset --shop "$shop" --confirm "$shop")
    ;;
  *) echo "Usage: $0 import-dry-run|import|reset $shop" >&2; exit 2;;
esac

job="judge-${1}-$(date +%s)"
"${kube[@]}" create --dry-run=client -k "$here/k8s/overlays/prod" -o json |
  jq -se --arg name "$job" --arg image "$image" --args '
    map(if .kind == "List" then .items[] else . end)
    | map(select(.kind == "Job" and .metadata.name == "migrate"))
    | if length == 1 then .[0] else error("expected one migration Job") end
    | .metadata = {name: $name, namespace: "galla"}
    | del(.spec.selector, .status)
    | .spec.template.spec.containers[0] |=
        (.image = $image | .args = $ARGS.positional
         | if .args[0] == "demo-reset" then .env += [{name:"DATA_BUCKET",value:""}] else . end)
  ' -- "${args[@]}" |
  "${kube[@]}" create -f -
"${kube[@]}" wait --for=condition=complete "job/$job" --timeout=240s ||
  { "${kube[@]}" logs "job/$job" -c migrate; exit 1; }
"${kube[@]}" logs "job/$job" -c migrate

if [[ "$1" == reset ]]; then
  # The migrator's bucket access is intentionally limited to store.json. Use the operator's
  # existing Storage credentials to delete any objects in the six exact judge-shop prefixes.
  for prefix in audio/raw audio/clean transcripts/raw transcripts/clean analysis quarantine; do
    uri="gs://$bucket/$prefix/$shop/**"
    if listing="$(gcloud storage ls "$uri" 2>&1)"; then
      if [[ -n "$listing" ]]; then
        gcloud storage rm "$uri" --quiet
      fi
    elif [[ "$listing" != *"One or more URLs matched no objects"* ]]; then
      printf '%s\n' "$listing" >&2
      exit 1
    fi
  done
fi
