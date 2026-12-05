#!/usr/bin/env bash
# P2 QA gate: stack cases P2-HAR-N01…N05 against the compose stack (fake-gemini + backend).
# Runs on the host (it stops / restarts services), with the published ports:
#   API=http://localhost:8080 FAKE=http://localhost:8090 bash qa/p2/stack_test.sh
# Precondition: fresh stack (`docker compose down -v && docker compose up -d --build --wait fake-gemini backend`).
# Needs docker, curl, jq, sha256sum. Prints "PASS <id>" / "FAIL <id>: <detail>"; exit = failures.
# Two rows wait for the real Gemini backoff (2 s + 8 s): P2-HAR-N01 and the 429 row of P2-HAR-N03.
set -u
cd "$(dirname "$0")/../.."
API=${API:-http://localhost:8080}
FAKE=${FAKE:-http://localhost:8090}
AUDIO_M=gemini-3.5-flash-lite
TEXT_M=gemini-3.5-flash
FAILS=0
TMP=$(mktemp -d)
pass() { echo "PASS $1"; }
fail() { echo "FAIL $1: $2"; FAILS=$((FAILS + 1)); }

gql() { # gql <token> <query> <variables-json>
  jq -nc --arg q "$2" --argjson v "$3" '{query:$q, variables:$v}' |
    curl -s -X POST "$API/graphql" -H 'Content-Type: application/json' -H "Authorization: Bearer $1" --data-binary @-
}
upload() { # upload <token> <marker> <seq> <startedAt> → HTTP status
  printf '%s' "$2" >"$TMP/chunk.webm"
  local sum; sum=$(sha256sum "$TMP/chunk.webm" | cut -d' ' -f1)
  curl -s -o "$TMP/up.json" -w '%{http_code}' -X POST "$API/api/upload/chunk" -H "Authorization: Bearer $1" \
    --form-string shopId=shop-1 --form-string deviceId=device-1 --form-string chunkSeq="$3" \
    --form-string startedAt="$4" --form-string durationSec=30 --form-string sampleRate=16000 \
    --form-string codec=audio/webm --form-string checksum="$sum" --form-string clientChunkId="c-$3" \
    -F "file=@$TMP/chunk.webm;type=audio/webm"
}
admin() { local body='{}'; [ $# -ge 2 ] && body=$2; curl -s -X POST "$FAKE/__admin/$1" -H 'Content-Type: application/json' -d "$body" >/dev/null; }
wait_healthy() { # wait_healthy <service>
  for _ in $(seq 1 60); do
    [ "$(docker inspect -f '{{.State.Health.Status}}' "$(docker compose ps -q "$1")" 2>/dev/null)" = healthy ] && return 0
    sleep 1
  done
  return 1
}

Q_TRIG='mutation($d: Date!){ triggerProcessing(shopId:"shop-1", date:$d){ state } }'
Q_NR='{ needsReview(shopId:"shop-1"){ id amount customer{name} sessionId } }'
Q_DUES='{ customerDues(shopId:"shop-1"){ customer{name} totalDue } }'
trig() { gql "$TOK" "$Q_TRIG" "{\"d\":\"$1\"}" | jq -r '.data.triggerProcessing.state // .errors[0].extensions.code'; }
ids() { gql "$TOK" "$Q_NR" '{}' | jq -c '[.data.needsReview[].id] | sort'; }

TOK=$(gql "" 'mutation($e: String!, $p: String!){ login(email:$e, password:$p){ token } }' '{"e":"owner@mondal.store","p":"demo1234"}' | jq -r '.data.login.token')
[ -n "$TOK" ] && [ "$TOK" != null ] || { echo "FAIL login: no token"; exit 99; }

# --- P2-HAR-N05: exit-gate smoke ---
h=$(curl -s -D "$TMP/h.txt" -o "$TMP/b.txt" -w '%{http_code}' -X OPTIONS "$API/healthz")
cl=$(grep -i '^content-length:' "$TMP/h.txt" | tr -d '\r' | awk '{print $2}')
bad=$(gql "$TOK" "$Q_TRIG" '{"d":"2026-13-45"}' | jq -r '.errors[0].extensions.code')
hz=$(curl -s "$API/healthz" | jq -c 'to_entries|sort_by(.key)|from_entries')
if [ "$h" = 204 ] && { [ -z "$cl" ] || [ "$cl" = 0 ]; } && [ ! -s "$TMP/b.txt" ] && [ "$bad" = BAD_USER_INPUT ] && [ "$hz" = '{"gemini":"fake","mock":false,"status":"ok"}' ]; then
  pass P2-HAR-N05
else
  fail P2-HAR-N05 "OPTIONS=$h content-length=${cl:-absent} badDate=$bad healthz=$hz"
fi

# --- P2-HAR-N04: shop-local date with the embedded tzdata of the alpine image ---
st=$(upload "$TOK" "tz-bytes" 0 2026-12-04T19:00:00Z)
n=$(gql "$TOK" '{ chunks(shopId:"shop-1", date:"2026-12-05"){ id } }' '{}' | jq '.data.chunks | length')
[ "$st" = 201 ] && [ "$n" = 1 ] && pass P2-HAR-N04 || fail P2-HAR-N04 "upload=$st body=$(cat "$TMP/up.json") chunks(2026-12-05)=$n"

# --- P2-HAR-N02: data survives a backend restart ---
admin reset
upload "$TOK" FIXTURE:hi-credit-suresh 0 2026-11-20T10:00:00+05:30 >/dev/null
s=$(trig 2026-11-20)
kid=$(gql "$TOK" "$Q_NR" '{}' | jq -r '[.data.needsReview[] | select(.customer.name=="Suresh")][0].id')
gql "$TOK" 'mutation($id: ID!){ confirmExtraction(id:$id, kind:KHATA) }' "{\"id\":\"$kid\"}" >/dev/null
snap() {
  { gql "$TOK" "$Q_NR" '{}'; gql "$TOK" "$Q_DUES" '{}'
    gql "$TOK" '{ transcripts(shopId:"shop-1", date:"2026-11-20"){ id transcript status } }' '{}'
    gql "$TOK" '{ processingStatus(shopId:"shop-1", date:"2026-11-20"){ state message } }' '{}'; } | jq -cS .
}
before=$(snap)
docker compose restart backend >/dev/null 2>&1 && wait_healthy backend
after=$(snap)
[ "$s" = DONE ] && [ "$before" = "$after" ] && pass P2-HAR-N02 || fail P2-HAR-N02 "run=$s changed=$([ "$before" = "$after" ] && echo no || echo yes)"

# --- P2-HAR-N03: failure modes end to end; each failed run keeps the date's records ---
# row: <date> <mode> <count> <model> <expected state of the injected run>
rows=(
  "2026-11-01 500 3 $AUDIO_M FAILED"
  "2026-11-02 400 1 $AUDIO_M FAILED"
  "2026-11-03 empty 1 $AUDIO_M FAILED"
  "2026-11-04 blocked 1 $AUDIO_M FAILED"
  "2026-11-05 invalid_json 1 $AUDIO_M DONE"
  "2026-11-06 invalid_json 2 $TEXT_M FAILED"
  "2026-11-07 429 2 $AUDIO_M DONE"
)
for r in "${rows[@]}"; do
  set -- $r
  d=$1 mode=$2 cnt=$3 model=$4 want=$5
  admin reset
  upload "$TOK" FIXTURE:hi-credit-suresh 0 "${d}T10:00:00+05:30" >/dev/null
  s0=$(trig "$d"); i0=$(ids)
  admin failures "{\"mode\":\"$mode\",\"count\":$cnt,\"model\":\"$model\"}"
  s1=$(trig "$d"); i1=$(ids)
  admin reset
  s2=$(trig "$d"); i2=$(ids)
  if [ "$s0" = DONE ] && [ "$s1" = "$want" ] && [ "$s2" = DONE ] && [ "$i0" = "$i1" ] && [ "$i1" = "$i2" ]; then
    pass "P2-HAR-N03 $mode x$cnt"
  else
    fail "P2-HAR-N03 $mode x$cnt" "first=$s0 injected=$s1 (want $want) rerun=$s2 recordsKept=$([ "$i0" = "$i1" ] && [ "$i1" = "$i2" ] && echo yes || echo no)"
  fi
done

# --- P2-HAR-N01: fake down → FAILED, no records, health still 200; fake back → DONE ---
admin reset
upload "$TOK" FIXTURE:bn-credit-ramesh 0 2026-12-03T10:00:00+05:30 >/dev/null
i0=$(ids)
docker compose stop fake-gemini >/dev/null 2>&1
hz=$(curl -s -o /dev/null -w '%{http_code}' "$API/healthz")
s1=$(trig 2026-12-03); i1=$(ids)
docker compose start fake-gemini >/dev/null 2>&1 && wait_healthy fake-gemini
s2=$(trig 2026-12-03); i2=$(ids)
if [ "$hz" = 200 ] && [ "$s1" = FAILED ] && [ "$i0" = "$i1" ] && [ "$s2" = DONE ] && [ "$i2" != "$i1" ]; then
  pass P2-HAR-N01
else
  fail P2-HAR-N01 "healthz=$hz downRun=$s1 noNewRecords=$([ "$i0" = "$i1" ] && echo yes || echo no) upRun=$s2"
fi

echo "stack_test: $FAILS failure(s)"
exit "$FAILS"
