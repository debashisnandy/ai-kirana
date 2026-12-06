#!/usr/bin/env bash
# Upload real audio clips to a deployed (or local) Galla API as one shop, process the day, and
# print the transcript and the extracted records of that day as JSON (execution-plan P11, P13).
#
#   GALLA_API_URL=https://galla-api-...run.app GALLA_TOKEN=... GALLA_SHOP_ID=shop-... \
#   GALLA_DATE=2026-12-05 scripts/upload-samples.sh audio-sample/hindi-sample-00.mp3
#
# Arguments: audio files (default: every audio-sample/*.mp3, sorted). All files go to ONE shop
# day (GALLA_DATE): one chunk per file, chunkSeq 0,1,2..., startedAt 10:00, 10:02, ... IST in the
# order given. Every chunk of a day joins the day's session, so the backend transcribes the
# clips in that order and extracts records from the joined transcript. To measure clips one by
# one (P11), run the script once per clip with a different GALLA_DATE.
#
# Environment:
#   GALLA_API_URL   base URL, http(s)://host[:port] (required)
#   GALLA_TOKEN     an OWNER session token of the shop (required; never printed)
#   GALLA_SHOP_ID   the shop of that token (required)
#   GALLA_DATE      shop day, YYYY-MM-DD (default: today in Asia/Kolkata)
#   GALLA_DEVICE_ID device id for the uploads (default: sample-uploader)
#   GALLA_PROCESS   1 = run triggerProcessing after the uploads (default), 0 = upload only
#
# Side effects: stores audio and records in the shop (every khata record waits for approval).
# Re-running with the same files and date is safe: the server answers duplicate:true and a new
# run replaces the day's unreviewed records.
#
# Output: progress on stderr; on success one JSON object on stdout:
#   {date, job, sessions:[{id, language, status, transcript}], khata:[...], demand:[...], feedback:[...]}
# Exit 0 on success, 1 when an upload or the processing job failed, 2 on bad usage.

set -uo pipefail

API_URL="${GALLA_API_URL:-}"
TOKEN="${GALLA_TOKEN:-}"
SHOP_ID="${GALLA_SHOP_ID:-}"
DATE="${GALLA_DATE:-$(TZ=Asia/Kolkata date +%F)}"
DEVICE_ID="${GALLA_DEVICE_ID:-sample-uploader}"
PROCESS="${GALLA_PROCESS:-1}"

usage() { echo "upload-samples: $*" >&2; exit 2; }

[[ -n "$API_URL" ]] || usage "GALLA_API_URL is required"
[[ "$API_URL" =~ ^https?://[A-Za-z0-9.-]+(:[0-9]{1,5})?/?$ ]] || usage "GALLA_API_URL must be http(s)://host[:port]"
[[ -n "$TOKEN" ]] || usage "GALLA_TOKEN is required"
[[ "$SHOP_ID" =~ ^[A-Za-z0-9_-]{1,64}$ ]] || usage "GALLA_SHOP_ID must be a shop id"
[[ "$DATE" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || usage "GALLA_DATE must be YYYY-MM-DD"
[[ "$DEVICE_ID" =~ ^[A-Za-z0-9_-]{1,64}$ ]] || usage "GALLA_DEVICE_ID must be [A-Za-z0-9_-]"
[[ "$PROCESS" =~ ^[01]$ ]] || usage "GALLA_PROCESS must be 0 or 1"
for tool in curl python3 shasum; do command -v "$tool" >/dev/null || usage "$tool is required"; done
python3 -c 'import datetime,sys; datetime.date.fromisoformat(sys.argv[1])' "$DATE" 2>/dev/null || usage "GALLA_DATE is not a real date: $DATE"
API_URL="${API_URL%/}"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
if (($# == 0)); then
  shopt -s nullglob
  set -- "$ROOT"/audio-sample/*.mp3
  shopt -u nullglob
  (($# > 0)) || usage "no files given and no audio-sample/*.mp3 found"
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
# The token goes to curl through a header file, never on the command line or in the output.
printf 'Authorization: Bearer %s\n' "$TOKEN" >"$TMP/auth"
chmod 600 "$TMP/auth"

codec_of() {
  case "$(printf %s "$1" | tr "[:upper:]" "[:lower:]")" in
    *.mp3) echo "audio/mpeg" ;;
    *.wav) echo "audio/wav" ;;
    *.webm) echo "audio/webm" ;;
    *.ogg) echo "audio/ogg" ;;
    *) return 1 ;;
  esac
}

# Duration in seconds: afinfo (macOS) when present, else an estimate at 128 kbps (the bit rate
# of audio-sample/). The server needs only a positive number.
duration_of() {
  local d=""
  if command -v afinfo >/dev/null; then
    d="$(afinfo "$1" 2>/dev/null | awk '/estimated duration:/ {print $3; exit}')"
  fi
  if [[ -z "$d" ]]; then
    d="$(python3 -c 'import os,sys; print(round(max(os.path.getsize(sys.argv[1])*8/128000, 1), 1))' "$1")"
  fi
  echo "$d"
}

gql() { # gql <json body file> → response on stdout
  curl -sS --max-time 600 -X POST "$API_URL/graphql" -H @"$TMP/auth" \
    -H 'Content-Type: application/json' --data-binary @"$1"
}

seq=0
for f in "$@"; do
  [[ -f "$f" ]] || usage "not a file: $f"
  codec="$(codec_of "$f")" || usage "unsupported file type: $f"
  sum="$(shasum -a 256 "$f" | awk '{print $1}')"
  dur="$(duration_of "$f")"
  started="$(python3 -c 'import sys; m=2*int(sys.argv[2]); print(f"{sys.argv[1]}T{10+m//60:02d}:{m%60:02d}:00+05:30")' "$DATE" "$seq")"
  code="$(curl -sS --max-time 120 -o "$TMP/up.json" -w '%{http_code}' -X POST "$API_URL/api/upload/chunk" \
    -H @"$TMP/auth" \
    -F "file=@$f;type=$codec" \
    --form-string "shopId=$SHOP_ID" --form-string "deviceId=$DEVICE_ID" \
    --form-string "chunkSeq=$seq" --form-string "clientChunkId=sample-$DATE-$seq" \
    --form-string "startedAt=$started" --form-string "durationSec=$dur" \
    --form-string "sampleRate=44100" --form-string "codec=$codec" --form-string "checksum=$sum")"
  if [[ "$code" != "201" && "$code" != "200" ]]; then
    echo "upload-samples: upload of $(basename "$f") failed: HTTP $code $(head -c 300 "$TMP/up.json")" >&2
    exit 1
  fi
  echo "uploaded $(basename "$f") seq=$seq startedAt=$started durationSec=$dur → $(cat "$TMP/up.json")" >&2
  seq=$((seq + 1))
done

if [[ "$PROCESS" == "1" ]]; then
  # shellcheck disable=SC2016  # $s and $d are GraphQL variables, not shell
  python3 -c 'import json,sys; print(json.dumps({"query":"mutation T($s:ID!,$d:Date!){triggerProcessing(shopId:$s,date:$d){id state stage processedChunks totalChunks message}}","variables":{"s":sys.argv[1],"d":sys.argv[2]}}))' "$SHOP_ID" "$DATE" >"$TMP/q.json"
  echo "processing $DATE ..." >&2
  gql "$TMP/q.json" >"$TMP/job.json" || { echo "upload-samples: triggerProcessing request failed" >&2; exit 1; }
else
  echo '{"data":{"triggerProcessing":null}}' >"$TMP/job.json"
fi

# The server resolves one root field per request, so each read is its own query.
read_field() { # read_field <name> <query> → $TMP/<name>.json
  python3 -c 'import json,sys; print(json.dumps({"query":sys.argv[1],"variables":{"s":sys.argv[2],"d":sys.argv[3]}}))' "$2" "$SHOP_ID" "$DATE" >"$TMP/q-$1.json"
  gql "$TMP/q-$1.json" >"$TMP/$1.json" || { echo "upload-samples: reading $1 failed" >&2; exit 1; }
}
# shellcheck disable=SC2016  # $s and $d are GraphQL variables, not shell
{
  read_field transcripts 'query R($s:ID!,$d:Date!){transcripts(shopId:$s,date:$d){id language status transcript}}'
  read_field khataLedger 'query R($s:ID!){khataLedger(shopId:$s){id sessionId customer{name} type amount dueHint excerpt confidence needsReview confirmed}}'
  read_field demandBoard 'query R($s:ID!,$d:Date!){demandBoard(shopId:$s,period:DAILY,date:$d){id sessionId itemName excerpt confidence}}'
  read_field feedbackBoard 'query R($s:ID!,$d:Date!){feedbackBoard(shopId:$s,period:DAILY,date:$d){id sessionId category sentiment text excerpt confidence}}'
}

python3 - "$DATE" "$PROCESS" "$TMP" <<'PY'
import json, sys
import os
date, process, tmp = sys.argv[1], sys.argv[2], sys.argv[3]
docs = {n: json.load(open(os.path.join(tmp, n + ".json"))) for n in ("job", "transcripts", "khataLedger", "demandBoard", "feedbackBoard")}
for n, doc in docs.items():
    if doc.get("errors"):
        print(f"upload-samples: GraphQL error in {n}: " + json.dumps(doc["errors"])[:500], file=sys.stderr)
        sys.exit(1)
j = docs["job"]["data"]["triggerProcessing"]
d = {n: docs[n]["data"][n] for n in ("transcripts", "khataLedger", "demandBoard", "feedbackBoard")}
sessions = d["transcripts"]
ids = {s["id"] for s in sessions}
out = {
    "date": date,
    "job": j,
    "sessions": sessions,
    "khata": [k for k in d["khataLedger"] if k["sessionId"] in ids],
    "demand": [x for x in d["demandBoard"] if x["sessionId"] in ids],
    "feedback": [x for x in d["feedbackBoard"] if x["sessionId"] in ids],
}
print(json.dumps(out, ensure_ascii=False, indent=2))
if process == "1" and (j is None or j.get("state") != "DONE"):
    print(f"upload-samples: processing job state {j and j.get('state')}: {j and j.get('message')}", file=sys.stderr)
    sys.exit(1)
PY
