#!/usr/bin/env bash
# Upload signed chunks for one shop day and print the P11 records JSON.
# GALLA_API_URL, GALLA_TOKEN (owner), GALLA_SHOP_ID are required.
# GALLA_DATE defaults to today in Asia/Kolkata. GALLA_DEVICE_ID may be a
# registered device ID or a label. GALLA_PROCESS=0 skips triggering the day.
# Without arguments, uploads the four files in audio-sample/.
set -euo pipefail
exec python3 "$(dirname "$0")/api_samples.py" samples "$@"
