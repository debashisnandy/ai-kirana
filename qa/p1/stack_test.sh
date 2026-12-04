#!/usr/bin/env bash
# P1 QA gate, group G4: stack tests against the running compose stack (fake-gemini + backend).
# Runs inside a container on the compose network (see qa/p1/test-plan.md §1 G4):
#   API=http://backend:8080 FAKE=http://fake-gemini:8090 bash /qa/stack_test.sh
# Precondition: fresh stack (`docker compose down -v && docker compose up -d --build --wait fake-gemini backend`).
# Prints "PASS <id>" / "FAIL <id>: <detail>" per case; exit code = number of failures.
set -u
API=${API:-http://backend:8080}
FAKE=${FAKE:-http://fake-gemini:8090}
FAILS=0
TMP=$(mktemp -d)

pass() { echo "PASS $1"; }
fail() { echo "FAIL $1: $2"; FAILS=$((FAILS + 1)); }

gql() { # gql <token> <query> <variables-json>
  jq -nc --arg q "$2" --argjson v "$3" '{query:$q, variables:$v}' |
    curl -s -X POST "$API/graphql" -H 'Content-Type: application/json' -H "Authorization: Bearer $1" --data-binary @-
}
upload() { # upload <token> <marker> <seq> <startedAt> → prints HTTP status
  printf '%s' "$2" > "$TMP/chunk.webm"
  local sum; sum=$(sha256sum "$TMP/chunk.webm" | cut -d' ' -f1)
  curl -s -o "$TMP/up.json" -w '%{http_code}' -X POST "$API/api/upload/chunk" -H "Authorization: Bearer $1" \
    --form-string shopId=shop-1 --form-string deviceId=device-1 --form-string chunkSeq="$3" \
    --form-string startedAt="$4" --form-string durationSec=30 --form-string sampleRate=16000 \
    --form-string codec=audio/webm --form-string checksum="$sum" --form-string clientChunkId="c-$3" \
    -F "file=@$TMP/chunk.webm;type=audio/webm"
}
admin() { local body='{}'; [ $# -ge 2 ] && body=$2; curl -s -X POST "$FAKE/__admin/$1" -H 'Content-Type: application/json' -d "$body" >/dev/null; }
calls() { curl -s "$FAKE/__admin/requests" | jq "[.requests[] | select(.kind==\"$1\")] | length"; }

S1='{"shopId":"shop-1"}'
Q_NR='query($shopId: ID!){ needsReview(shopId: $shopId){ id customer { name } amount confirmed needsReview sessionId } }'
Q_DUES='query($shopId: ID!){ customerDues(shopId: $shopId){ customer { name } totalDue } }'
Q_TRIG='mutation($shopId: ID!, $date: Date!){ triggerProcessing(shopId: $shopId, date: $date){ state } }'
Q_SESS='query($shopId: ID!, $date: Date!){ sessions(shopId: $shopId, date: $date){ id } }'
Q_DEM='query($shopId: ID!, $date: Date!){ demandBoard(shopId: $shopId, period: DAILY, date: $date){ sessionId } }'
Q_FB='query($shopId: ID!, $date: Date!){ feedbackBoard(shopId: $shopId, period: DAILY, date: $date){ sessionId } }'

# --- P1-STK-D01: health of both services ---
b=$(curl -s "$API/healthz" | jq -c 'to_entries|sort_by(.key)|from_entries')
[ "$b" = '{"gemini":"fake","mock":false,"status":"ok"}' ] && pass P1-STK-D01-backend || fail P1-STK-D01-backend "$b"
f=$(curl -s "$FAKE/healthz" | jq -c 'to_entries|sort_by(.key)|from_entries')
[ "$f" = '{"fake":true,"status":"ok"}' ] && pass P1-STK-D01-fake || fail P1-STK-D01-fake "$f"

# --- P1-HAR-N03: the fake enforces its bearer token on the compose network ---
c=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$FAKE/v1/projects/p/locations/l/publishers/google/models/m:generateContent" \
  -H 'Content-Type: application/json' -d '{"contents":[{"role":"user","parts":[{"text":"x"}]}]}')
[ "$c" = 401 ] && pass P1-HAR-N03 || fail P1-HAR-N03 "status $c, want 401"

# login (contract call 02)
TOK=$(gql "" 'mutation($e: String!, $p: String!){ login(email: $e, password: $p){ token } }' '{"e":"owner@mondal.store","p":"demo1234"}' | jq -r '.data.login.token')
[ -n "$TOK" ] && [ "$TOK" != null ] || { fail login "no token"; exit 99; }

# --- P1-STK-D02 (+ D03): Hindi fixture → pending ₹300 Suresh → dues only after approval ---
admin reset
st=$(upload "$TOK" FIXTURE:hi-credit-suresh 0 2026-12-01T10:00:00+05:30)
state=$(gql "$TOK" "$Q_TRIG" '{"shopId":"shop-1","date":"2026-12-01"}' | jq -r '.data.triggerProcessing.state')
nr=$(gql "$TOK" "$Q_NR" "$S1")
k=$(echo "$nr" | jq -c '[.data.needsReview[] | select(.customer.name=="Suresh" and .amount==300 and .confirmed==false and .needsReview==true)] | length')
tc=$(calls transcribe); ec=$(calls extract)
d0=$(gql "$TOK" "$Q_DUES" "$S1" | jq -c '.data.customerDues')
kid=$(echo "$nr" | jq -r '.data.needsReview[0].id')
gql "$TOK" 'mutation($id: ID!, $kind: ExtractionKind!){ confirmExtraction(id: $id, kind: $kind) }' "{\"id\":\"$kid\",\"kind\":\"KHATA\"}" >/dev/null
d1=$(gql "$TOK" "$Q_DUES" "$S1" | jq -c '[.data.customerDues[] | {n:.customer.name, d:.totalDue}]')
if [ "$st" = 201 ] && [ "$state" = DONE ] && [ "$k" = 1 ] && [ "$tc" = 1 ] && [ "$ec" = 1 ] && [ "$d0" = '[]' ] && [ "$d1" = '[{"n":"Suresh","d":300}]' ]; then
  pass P1-STK-D02
else
  fail P1-STK-D02 "upload=$st state=$state pendingSuresh300=$k transcribe=$tc extract=$ec duesBefore=$d0 duesAfter=$d1"
fi

# --- P1-STK-N01 (slow, ~10 s): 503 ×3 on the model → FAILED, no records for that date ---
admin reset
admin failures '{"mode":"503","count":3}'
st=$(upload "$TOK" FIXTURE:bn-credit-ramesh 0 2026-12-02T10:00:00+05:30)
state=$(gql "$TOK" "$Q_TRIG" '{"shopId":"shop-1","date":"2026-12-02"}' | jq -r '.data.triggerProcessing.state')
V2='{"shopId":"shop-1","date":"2026-12-02"}'
sids=$(gql "$TOK" "$Q_SESS" "$V2" | jq -c '[.data.sessions[].id]')
leak=$( { gql "$TOK" "$Q_NR" "$S1" | jq -c '[.data.needsReview[].sessionId]'; gql "$TOK" "$Q_DEM" "$V2" | jq -c '[.data.demandBoard[].sessionId]'; gql "$TOK" "$Q_FB" "$V2" | jq -c '[.data.feedbackBoard[].sessionId]'; } |
  jq -s --argjson s "$sids" '[.[][] | select(. as $x | $s | index($x))] | length')
admin reset
if [ "$st" = 201 ] && [ "$state" = FAILED ] && [ "$sids" != '[]' ] && [ "$leak" = 0 ]; then
  pass P1-STK-N01
else
  fail P1-STK-N01 "upload=$st state=$state sessions=$sids recordsForFailedSession=$leak"
fi

# --- P1-STK-N02: retry with no failures queued → DONE with a pending Ramesh ₹450 ---
state=$(gql "$TOK" "$Q_TRIG" "$V2" | jq -r '.data.triggerProcessing.state')
r=$(gql "$TOK" "$Q_NR" "$S1" | jq '[.data.needsReview[] | select(.customer.name=="Ramesh" and .amount==450 and .confirmed==false)] | length')
[ "$state" = DONE ] && [ "$r" = 1 ] && pass P1-STK-N02 || fail P1-STK-N02 "state=$state pendingRamesh450=$r"

rm -rf "$TMP"
echo "stack_test: $FAILS failure(s)"
exit "$FAILS"
