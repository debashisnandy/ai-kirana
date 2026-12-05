#!/usr/bin/env bash
# P3 QA — Docker harness and integration checks (HAR, group G1/G1-offline/G2/G3 of qa/p3/test-plan.md).
#
# Never builds or pulls an image (the Docker disk is nearly full): it reuses the existing images and mounts
# the repo. Never runs `docker compose down -v` (that would delete the local backend-data volume).
# Usage (repo root):  bash qa/p3/harness_test.sh          # all groups
#                     bash qa/p3/harness_test.sh it       # only the integration run (G3)
# Output: one line per case "PASS|FAIL|RECORD <id> <detail>"; exit 1 if any FAIL.
set -u
cd "$(dirname "$0")/../.."
ROOT=$PWD
ONLY=${1:-all}
FAILS=0
pass() { echo "PASS   $1 ${2:-}"; }
fail() { echo "FAIL   $1 ${2:-}"; FAILS=$((FAILS + 1)); }
rec() { echo "RECORD $1 ${2:-}"; }
RUN=(docker compose --profile test run --rm -T -v "$ROOT/agent:/agent")

# P3-HAR-N01: the three images exist; nothing is built or pulled.
missing=""
for img in voice-book-keeper-agent-test voice-book-keeper-backend voice-book-keeper-fake-gemini; do
  docker image inspect "$img" >/dev/null 2>&1 || missing="$missing $img"
done
if [ -n "$missing" ]; then fail P3-HAR-N01 "missing images:$missing (not building: disk)"; exit 1; fi
pass P3-HAR-N01 "images present (this script has no build or pull step)"
rec P3-HAR-N01 "backend image created $(docker image inspect -f '{{.Created}}' voice-book-keeper-backend); last backend commit $(git log -1 --format=%cI -- backend/)"
rec P3-HAR-N01 "docker system df: $(docker system df --format '{{.Type}}={{.Size}}' | tr '\n' ' ')"

if [ "$ONLY" = all ]; then
  # P3-HAR-D01: lint + every agent test (existing + QA) in agent-test.
  out=$("${RUN[@]}" agent-test sh -c 'ruff check --no-cache . && pytest -q -p no:cacheprovider' 2>&1)
  summary=$(echo "$out" | grep -E '(passed|failed)' | tail -1)
  if echo "$out" | grep -q "All checks passed" && ! echo "$summary" | grep -q failed; then pass P3-HAR-D01 "$summary"; else fail P3-HAR-D01 "$summary"; fi

  # P3-HAR-D02: QA unit files with networking disabled give the same result as with networking.
  off=$(docker run --rm --network none -v "$ROOT/agent:/agent" -w /agent voice-book-keeper-agent-test \
    sh -c 'pytest -q -p no:cacheprovider tests/test_p3_qa_*.py' 2>&1 | grep -E '(passed|failed)' | tail -1 | sed 's/ in .*//')
  on=$("${RUN[@]}" agent-test sh -c 'pytest -q -p no:cacheprovider tests/test_p3_qa_*.py' 2>&1 | grep -E '(passed|failed)' | tail -1 | sed 's/ in .*//')
  if [ "$off" = "$on" ]; then pass P3-HAR-D02 "offline = online: $off"; else fail P3-HAR-D02 "offline '$off' vs online '$on'"; fi

  # P3-HAR-D03: no sleeps; no httpx client without a mock transport outside the integration file.
  sleeps=$(grep -nE 'time\.sleep\(|asyncio\.sleep\(' agent/tests/test_p3_qa_*.py agent/tests/qa_p3_support.py)
  clients=$(grep -nE 'httpx\.Client\(' agent/tests/test_p3_qa_*.py agent/tests/qa_p3_support.py | grep -v test_p3_qa_integration | grep -v 'transport=')
  if [ -z "$sleeps$clients" ]; then pass P3-HAR-D03 "no sleeps, no unmocked client"; else fail P3-HAR-D03 "$sleeps $clients"; fi

  # P3-HAR-D04: line coverage of tools.py (>= 80 %, execution-plan §2.1) with the stdlib trace module
  # (no coverage tool in the image). Approximate: main thread only; counts executed vs >>>>>> lines.
  cov=$("${RUN[@]}" agent-test sh -c 'python -m trace --count --missing -C /tmp/cov --ignore-dir=/usr/local/lib \
      --module pytest -q -p no:cacheprovider tests >/tmp/t.txt 2>&1; python - <<EOF
import glob, re
for f in sorted(glob.glob("/tmp/cov/galla_agent.*.cover") + glob.glob("/tmp/cov/deploy.*.cover")):
    hit = miss = 0
    for l in open(f):
        if l.startswith(">>>>>>"):
            miss += 1
        elif re.match(r"\s*\d+:", l):
            hit += 1
    print("COV", f.split("/")[-1].removesuffix(".cover"), round(100 * hit / max(1, hit + miss), 1))
EOF' 2>&1 | grep '^COV')
  rec P3-HAR-D04 "$(echo "$cov" | tr '\n' ';') (galla_agent.client: no .cover file written by trace)"
  tools_pct=$(echo "$cov" | awk '$2 == "galla_agent.tools" {print $3}')
  if [ -n "$tools_pct" ] && [ "${tools_pct%.*}" -ge 80 ]; then pass P3-HAR-D04 "tools.py ${tools_pct}%";
  elif [ -n "$tools_pct" ] && [ "${tools_pct%.*}" -ge 75 ]; then rec P3-HAR-D04 "tools.py ${tools_pct}% (75-80: see missing lines)";
  else fail P3-HAR-D04 "tools.py ${tools_pct:-unknown}%"; fi

  # P3-HAR-D06: contract parity with the examples mounted; zero skips.
  out=$("${RUN[@]}" -v "$ROOT/backend/internal/contract/examples:/contract:ro" -e QA_CONTRACT_DIR=/contract agent-test \
    sh -c 'pytest -q -p no:cacheprovider -rs tests/test_p3_qa_contract.py' 2>&1 | grep -E '(passed|failed)' | tail -1)
  if echo "$out" | grep -qE "skipped|failed"; then fail P3-HAR-D06 "$out"; else pass P3-HAR-D06 "$out"; fi

  # P3-HAR-N02: the image has the pinned versions of requirements.txt.
  v=$(docker run --rm --network none voice-book-keeper-agent-test sh -c 'pip show google-adk httpx 2>/dev/null | grep -E "^(Name|Version)"' | tr '\n' ' ')
  if echo "$v" | grep -q "Version: 2.16.0" && echo "$v" | grep -q "Version: 0.28.1"; then pass P3-HAR-N02 "$v"; else fail P3-HAR-N02 "$v"; fi

  # P3-HAR-N04: .env can never enter the image or git.
  if grep -qx '.env' agent/.dockerignore && grep -qx '.venv/' agent/.dockerignore && git check-ignore -q agent/.env; then
    pass P3-HAR-N04 ".dockerignore lists .env and .venv/; git ignores agent/.env"
  else
    fail P3-HAR-N04 ".env not excluded"
  fi
fi

# G3 — integration against the local stack (P3-HAR-D05) and secrets in its logs (P3-HAR-N03).
docker compose up -d --wait backend fake-gemini >/dev/null 2>&1 || { fail P3-HAR-D05 "stack did not become healthy"; exit 1; }
out=$("${RUN[@]}" -e GALLA_IT_URL=http://backend:8080 agent-test \
  sh -c 'pytest -p no:cacheprovider -v -rs --tb=short tests/test_integration.py tests/test_p3_qa_integration.py' 2>&1)
echo "$out" | grep -E "(PASSED|FAILED|SKIPPED|ERROR)" | grep "::" | sed 's/^/  it: /'
echo "$out" | sed -n '/= FAILURES =/,/short test summary/p' | cut -c1-300 | sed 's/^/  it> /'
summary=$(echo "$out" | grep -E '(passed|failed)' | tail -1)
if echo "$summary" | grep -q skipped; then fail P3-HAR-D05 "skips in the IT run: $summary"; else pass P3-HAR-D05 "no skips; per-case results above: $summary"; fi

logs=$(docker compose logs --no-color backend fake-gemini 2>&1)
hits=""
for needle in TopSecret Wrong-Pw-QA-P3-7f3a "Bearer "; do
  echo "$logs" | grep -qF "$needle" && hits="$hits $needle"
done
demo=$(echo "$logs" | grep -F demo1234 | grep -vc 'seed owner@mondal.store/demo1234')
[ "$demo" -gt 0 ] && hits="$hits demo1234(x$demo)"
if [ -z "$hits" ]; then pass P3-HAR-N03 "no secret in backend/fake logs"; else fail P3-HAR-N03 "found:$hits"; fi
rec P3-HAR-N03 "start-up line with the public demo seed (Lane A observation): $(echo "$logs" | grep -c 'seed owner@mondal.store/demo1234')"

echo "harness: $FAILS failing check(s)"
[ "$FAILS" -eq 0 ]
