#!/usr/bin/env bash
# P1 QA gate, group G5: docker/compose harness checks, plus the G4 stack run (stack_test.sh in a
# container on the compose network). Needs only the docker CLI (and jq on the host).
#
#   bash qa/p1/harness_test.sh            # all harness + stack cases
#   SKIP_GATE=1 bash qa/p1/harness_test.sh   # skip P1-HAR-D04 (the 4 test-profile suites)
#
# The stack is started fresh (`down -v`) and removed at the end (`down -v`): it holds test data only.
# Prints "PASS <id>" / "FAIL <id>: <detail>"; exit code = number of failures.
set -u
cd "$(dirname "$0")/../.."
FAILS=0
pass() { echo "PASS $1"; }
fail() { echo "FAIL $1: $2"; FAILS=$((FAILS + 1)); }
LOG=$(mktemp -d)

docker compose down -v --remove-orphans >/dev/null 2>&1

# --- P1-HAR-D03: test-profile services are not part of a plain `up` ---
svcs=$(docker compose config --services | sort | tr '\n' ' ')
case "$svcs" in
  *backend-test*|*frontend-test*|*agent-test*|*tf-check*) fail P1-HAR-D03 "plain config lists: $svcs" ;;
  *) [ "$svcs" = "backend fake-gemini frontend " ] && pass P1-HAR-D03 || fail P1-HAR-D03 "services: $svcs" ;;
esac

# --- P1-HAR-D08: default env points at the fake; the documented override clears it ---
def=$(docker compose config --format json | jq -c '.services.backend.environment | {e:.GEMINI_ENDPOINT, t:.GEMINI_STATIC_TOKEN}')
ovr=$(GEMINI_ENDPOINT= GEMINI_STATIC_TOKEN= GOOGLE_CLOUD_PROJECT=p docker compose config --format json |
  jq -c '.services.backend.environment | {e:.GEMINI_ENDPOINT, t:.GEMINI_STATIC_TOKEN, p:.GOOGLE_CLOUD_PROJECT}')
if [ "$def" = '{"e":"http://fake-gemini:8090","t":"local-fake-token"}' ] && [ "$ovr" = '{"e":"","t":"","p":"p"}' ]; then
  pass P1-HAR-D08
else
  fail P1-HAR-D08 "default=$def override=$ovr"
fi

# --- P1-HAR-D02 (+ D01): images build (go vet in the build stage) and both services get healthy ---
if timeout 600 docker compose up -d --build --wait --wait-timeout 60 fake-gemini backend >"$LOG/up.txt" 2>&1; then
  hf=$(docker inspect -f '{{.State.Health.Status}}' "$(docker compose ps -q fake-gemini)")
  hb=$(docker inspect -f '{{.State.Health.Status}}' "$(docker compose ps -q backend)")
  [ "$hf" = healthy ] && [ "$hb" = healthy ] && pass P1-HAR-D02 || fail P1-HAR-D02 "fake=$hf backend=$hb"
else
  fail P1-HAR-D02 "compose up failed: $(tail -5 "$LOG/up.txt")"
fi

# --- P1-HAR-D06: the deploy image (default target) never contains the fake ---
IMG=$(docker inspect -f '{{.Image}}' "$(docker compose ps -q backend)")
ep=$(docker image inspect -f '{{json .Config.Entrypoint}}' "$IMG")
has=$(docker run --rm --entrypoint sh "$IMG" -c 'ls /usr/local/bin /app /usr/bin /bin 2>/dev/null | grep -c fake-gemini')
[ "$ep" = '["/app/server"]' ] && [ "$has" = 0 ] && pass P1-HAR-D06 || fail P1-HAR-D06 "entrypoint=$ep fake-gemini files=$has"

# --- G4: stack tests (P1-STK-D01, D02, N01, N02, P1-HAR-N03) from a container on the network ---
NET=$(docker inspect -f '{{range $k,$v := .NetworkSettings.Networks}}{{$k}}{{end}}' "$(docker compose ps -q backend)")
docker run --rm --network "$NET" -v "$PWD/qa/p1":/qa:ro -e API=http://backend:8080 -e FAKE=http://fake-gemini:8090 \
  alpine:3.20 sh -c 'apk add --no-cache bash curl jq coreutils >/dev/null && bash /qa/stack_test.sh' | tee "$LOG/stack.txt"
FAILS=$((FAILS + $(grep -c '^FAIL' "$LOG/stack.txt")))

# --- P1-HAR-N06: no credentials in the service logs after the stack run ---
docker compose logs --no-color backend fake-gemini >"$LOG/logs.txt" 2>&1
hits=$(grep -nE 'local-fake-token|change-me-dev-only|key=|Bearer |Authorization' "$LOG/logs.txt" | head -5)
[ -z "$hits" ] && pass P1-HAR-N06 || fail P1-HAR-N06 "$hits"

# --- P1-HAR-N01: bad config fails fast and names the variable (run, not up: restart policy) ---
out=$(timeout 60 docker compose run --rm --no-deps -e GEMINI_ENDPOINT=fake:8090 backend 2>&1); rc=$?
if [ $rc -ne 0 ] && [ $rc -ne 124 ] && echo "$out" | grep -q GEMINI_ENDPOINT; then
  pass P1-HAR-N01
else
  fail P1-HAR-N01 "rc=$rc output=$(echo "$out" | tail -3)"
fi

# --- P1-HAR-D04: regression gate, the four test-profile suites ---
if [ -z "${SKIP_GATE:-}" ]; then
  for s in backend-test agent-test tf-check frontend-test; do
    if docker compose --profile test run --rm --build "$s" >"$LOG/$s.txt" 2>&1; then
      pass "P1-HAR-D04-$s"
    else
      fail "P1-HAR-D04-$s" "exit != 0: $(tail -3 "$LOG/$s.txt" | tr '\n' ' ')"
    fi
  done
fi

docker compose down -v --remove-orphans >/dev/null 2>&1
echo "logs: $LOG"
echo "harness_test: $FAILS failure(s)"
exit "$FAILS"
