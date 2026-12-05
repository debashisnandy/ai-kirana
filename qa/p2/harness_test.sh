#!/usr/bin/env bash
# P2 QA gate: docker/compose harness cases P2-HAR-D01…D07, N06, N07, the stack cases
# (qa/p2/stack_test.sh: P2-HAR-N01…N05) and the regression row P2-REG-01.
#
#   bash qa/p2/harness_test.sh               # everything
#   SKIP_REG=1 bash qa/p2/harness_test.sh    # skip P2-REG-01 (the P1 harness + stack scripts)
#
# Needs docker, curl, jq, sha256sum on the host. The stack is started fresh (`down -v`) and removed
# at the end: it holds test data only. G1 (backend-test) is expected to exit non-zero while the
# confirmed P2 defects are open; P2-HAR-D03 therefore checks time, not the exit code.
# Prints "PASS <id>" / "FAIL <id>: <detail>"; exit code = number of failures.
set -u
cd "$(dirname "$0")/../.."
FAILS=0
pass() { echo "PASS $1"; }
fail() { echo "FAIL $1: $2"; FAILS=$((FAILS + 1)); }
LOG=$(mktemp -d)
RUN="docker compose --profile test run --rm backend-test"

# --- P2-HAR-D01: test image is Debian with cgo, its default command has -race ---
docker compose --profile test build backend-test >"$LOG/build.txt" 2>&1 || fail P2-HAR-D01 "build: $(tail -3 "$LOG/build.txt")"
cgo=$($RUN go env CGO_ENABLED 2>/dev/null | tr -d '\r')
deb=$($RUN cat /etc/debian_version 2>/dev/null | tr -d '\r')
img=$(docker compose --profile test config --images backend-test 2>/dev/null | head -1)
cmd=$(docker compose --profile test config --format json | jq -c '.services["backend-test"].command')
icmd=$(docker image inspect -f '{{json .Config.Cmd}}' "$img" 2>/dev/null)
if [ "$cgo" = 1 ] && [ -n "$deb" ] && echo "$cmd" | grep -q -- '-race' && echo "$icmd" | grep -q -- '-race'; then
  pass P2-HAR-D01
else
  fail P2-HAR-D01 "CGO_ENABLED=$cgo debian=$deb composeCmd=$cmd imageCmd=$icmd"
fi

# --- P2-HAR-D02: parity tests run (no SKIP) with the repo mounted read-only at /repo ---
$RUN go test ./internal/contract ./internal/config -run Parity -count=1 -v >"$LOG/parity.txt" 2>&1
np=$(grep -c -- '--- PASS: TestQA_.*Parity' "$LOG/parity.txt")
ns=$(grep -c -- '--- SKIP' "$LOG/parity.txt")
nf=$(grep -c -- '--- FAIL' "$LOG/parity.txt")
root=$($RUN sh -c 'echo $QA_REPO_ROOT' 2>/dev/null | tr -d '\r')
$RUN sh -c 'touch /repo/docs/x' >/dev/null 2>&1; ro=$?
if [ "$np" -ge 1 ] && [ "$ns" = 0 ] && [ "$nf" = 0 ] && [ "$root" = /repo ] && [ "$ro" != 0 ]; then
  pass P2-HAR-D02
else
  fail P2-HAR-D02 "parity pass=$np skip=$ns fail=$nf QA_REPO_ROOT=$root touchExit=$ro"
fi

# --- P2-HAR-D03 / D04: G1-full (build first, R7), timing, coverage, no time.Sleep in P2 QA files ---
t0=$(date +%s)
docker compose --profile test build backend-test >/dev/null 2>&1
$RUN >"$LOG/g1.txt" 2>&1; g1=$?
t1=$(date +%s)
$RUN go test ./... -count=1 -race -run TestQA_P2 >"$LOG/g1-p2.txt" 2>&1
t2=$(date +%s)
sleeps=$(grep -rn --include='*_p2_qa_test.go' 'time.Sleep(' backend)
full=$((t1 - t0)); p2=$((t2 - t1))
echo "info: G1-full exit=$g1 in ${full}s; P2 QA alone ${p2}s; failing tests: $(grep -c -- '^--- FAIL' "$LOG/g1.txt")"
if [ "$full" -lt 300 ] && [ "$p2" -lt 60 ] && [ -z "$sleeps" ]; then
  pass P2-HAR-D03
else
  fail P2-HAR-D03 "G1-full ${full}s P2 ${p2}s sleeps=[$sleeps]"
fi
cov() { # coverage of package $1 from the G1 log (the line before its ok/FAIL line)
  awk -v p="voice-book-keeper/backend/$1" '/coverage: [0-9.]+%/ {c=$0} $0 ~ p"([ \t]|$)" {print c; exit}' "$LOG/g1.txt" |
    grep -oE '[0-9.]+%' | tail -1 | tr -d '%'
}
d04=""
for p in internal/gemini internal/stt internal/llm; do
  c=$(cov "$p"); echo "info: coverage $p = ${c:-?}%"
  awk -v c="${c:-0}" 'BEGIN{exit !(c >= 80)}' || d04="$d04 $p=${c:-?}%"
done
[ -z "$d04" ] && pass P2-HAR-D04 || fail P2-HAR-D04 "below 80%:$d04"

# --- P2-HAR-D05: service images run as app (10001) ---
docker compose build backend fake-gemini >"$LOG/build2.txt" 2>&1
bimg=$(docker compose config --images backend | head -1)
fimg=$(docker compose config --images fake-gemini | head -1)
d05=""
for i in "$bimg" "$fimg"; do
  u=$(docker image inspect -f '{{.Config.User}}' "$i" 2>/dev/null)
  id=$(docker run --rm --entrypoint id "$i" -u 2>/dev/null | tr -d '\r')
  [ "$u" = app ] && [ "$id" = 10001 ] || d05="$d05 $i:user=$u,uid=$id"
done
[ -z "$d05" ] && pass P2-HAR-D05 || fail P2-HAR-D05 "$d05"

# --- P2-HAR-D06: .env and data/ never reach the build stage (dummies only if absent) ---
made=""
[ -e backend/.env ] || { printf 'SECRET=qa-dummy\n' >backend/.env; made="$made backend/.env"; }
[ -e backend/data/x ] || { mkdir -p backend/data && printf 'x' >backend/data/x; made="$made backend/data/x"; }
docker build -q --target build -t p2qa-build backend >"$LOG/d06.txt" 2>&1
found=$(docker run --rm --entrypoint sh p2qa-build -c 'ls -a /src; ls /src/data 2>/dev/null' 2>&1 | grep -E '^\.env$|^x$|^data$')
for f in $made; do rm -f "$f"; done
rmdir backend/data 2>/dev/null
docker image rm -f p2qa-build >/dev/null 2>&1
[ -z "$found" ] && pass P2-HAR-D06 || fail P2-HAR-D06 "in build stage: $found"

# --- P2-HAR-D07: deploy image has no toolchain, no sources, entrypoint /app/server ---
ep=$(docker image inspect -f '{{json .Config.Entrypoint}}' "$bimg")
left=$(docker run --rm --entrypoint sh "$bimg" -c 'ls -d /usr/local/go /src /go 2>/dev/null; command -v go' 2>/dev/null)
[ "$ep" = '["/app/server"]' ] && [ -z "$left" ] && pass P2-HAR-D07 || fail P2-HAR-D07 "entrypoint=$ep present=[$left]"

# --- P2-HAR-N07: fake image token switch ---
fake_status() { # fake_status <container> → status of an unauthenticated project-path call
  docker exec "$1" sh -c 'wget -S -qO- --header "Content-Type: application/json" --post-data "{\"contents\":[{\"parts\":[{\"text\":\"x\"}]}]}" http://127.0.0.1:8090/v1/projects/p/locations/l/publishers/google/models/m:generateContent 2>&1' |
    grep -oE 'HTTP/1\.[01] [0-9]+' | tail -1 | awk '{print $2}'
}
docker rm -f p2qa-fake-open p2qa-fake-tok >/dev/null 2>&1
docker run -d --name p2qa-fake-open -e FAKE_GEMINI_REQUIRE_TOKEN= "$fimg" >/dev/null
docker run -d --name p2qa-fake-tok -e FAKE_GEMINI_REQUIRE_TOKEN=t "$fimg" >/dev/null
for c in p2qa-fake-open p2qa-fake-tok; do
  for _ in $(seq 1 30); do docker exec "$c" wget -qO- http://127.0.0.1:8090/healthz >/dev/null 2>&1 && break; sleep 1; done
done
so=$(fake_status p2qa-fake-open); stk=$(fake_status p2qa-fake-tok)
docker rm -f p2qa-fake-open p2qa-fake-tok >/dev/null 2>&1
[ "$so" = 200 ] && [ "$stk" = 401 ] && pass P2-HAR-N07 || fail P2-HAR-N07 "no token: $so (want 200); token set, none sent: $stk (want 401)"

# --- Stack: P2-HAR-N01…N05 ---
docker compose down -v --remove-orphans >/dev/null 2>&1
if timeout 600 docker compose up -d --build --wait --wait-timeout 90 fake-gemini backend >"$LOG/up.txt" 2>&1; then
  bash qa/p2/stack_test.sh | tee "$LOG/stack.txt"
  FAILS=$((FAILS + $(grep -c '^FAIL' "$LOG/stack.txt")))
else
  fail P2-HAR-stack "compose up failed: $(tail -5 "$LOG/up.txt")"
fi

# --- P2-HAR-N06: no credentials in the service logs after the stack cases ---
docker compose logs --no-color backend fake-gemini >"$LOG/logs.txt" 2>&1
hits=$(grep -nE 'local-fake-token|x-goog-api-key|Bearer |Authorization|change-me-dev-only|key=' "$LOG/logs.txt" | head -5)
[ -z "$hits" ] && pass P2-HAR-N06 || fail P2-HAR-N06 "$hits"
docker compose down -v --remove-orphans >/dev/null 2>&1

# --- P2-REG-01: P1 harness + stack (P1-HAR-D04 skipped: G1 is reported above, by test) ---
if [ -z "${SKIP_REG:-}" ]; then
  p1fail=$(grep -c -- '^--- FAIL: TestQA_[^P]' "$LOG/g1.txt"; true)
  p1other=$(grep -- '^--- FAIL: ' "$LOG/g1.txt" | grep -vc 'TestQA_P2_'; true)
  SKIP_GATE=1 bash qa/p1/harness_test.sh >"$LOG/p1.txt" 2>&1; p1h=$?
  grep -E '^(PASS|FAIL)' "$LOG/p1.txt" | sed 's/^/  p1: /'
  if [ "$p1other" = 0 ] && [ "$p1h" = 0 ]; then
    pass P2-REG-01
  else
    fail P2-REG-01 "non-P2 failing Go tests=$p1other (TestQA_ P1: $p1fail); P1 harness failures=$p1h"
  fi
fi

echo "logs: $LOG"
echo "harness_test: $FAILS failure(s)"
exit "$FAILS"
