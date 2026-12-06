#!/usr/bin/env bash
# Prepare the P22 judge shop through the public v4 API, then check its state.
# Set GALLA_API_URL, GALLA_TOKEN (owner), GALLA_SHOP_ID and optionally GALLA_DATE.
# --check reads the shop and reports discrepancies without changing it.
set -euo pipefail
if [[ "${1:-}" == --reset ]]; then
  [[ "$#" == 2 && "$2" == shop-c57d64faaf61 && "${GALLA_SHOP_ID:-}" == "$2" &&
     "${GALLA_API_URL:-}" == https://api.galla-ai.in && -n "${GALLA_TOKEN:-}" ]] ||
    { echo "Reset requires the production judge session and --reset shop-c57d64faaf61" >&2; exit 2; }
  bash "$(dirname "$0")/../deploy/judge-migration.sh" reset "$2"
  shift 2
fi
exec python3 "$(dirname "$0")/api_samples.py" demo "$@"
