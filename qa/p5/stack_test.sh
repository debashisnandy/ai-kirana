#!/usr/bin/env bash
# P5 QA stack tests (STK): deploy/smoke.sh against the local compose stack and qa/p5/smoke_stub.py.
#
#   bash qa/p5/stack_test.sh
#
# Read-only: smoke.sh only reads (healthz, GraphQL customerDues, login). customerDues(shop-1) is
# snapshotted before and after. curl and python3 shims log argv to $S/argv.log and referenced
# files to $S/files.log (R12g). Results: $S/stack-results.tsv. Exit 1 if any case FAILs.

set -uo pipefail
unset BASH_ENV ENV

R="$(cd "$(dirname "$0")/../.." && pwd)"
S="${QA_P5_SCRATCH:-/tmp/claude-1000/s/365278159352/scratchpad/qa-p5}/stk"
SMOKE="$R/deploy/smoke.sh"
API=http://localhost:8080
WEB=http://localhost:5173
PWNEEDLE="QA-P5-Needle-pw-7f3a9c"
TOKNEEDLE="QA-P5-TOKEN-needle-41d2"
rm -rf "$S" && mkdir -p "$S/shim" "$S/tmp"
RES="$S/stack-results.tsv"
: >"$RES"
res() { printf '%s\t%s\t%s\n' "$1" "$2" "$(tr '\n\t' '  ' <<<"${3:-}")" >>"$RES"; printf '%-8s %-14s %s\n' "$2" "$1" "${3:-}"; }
verdict() { local id=$1 note=$2; shift 2; if eval "$@"; then res "$id" PASS; else res "$id" FAIL "$note"; fi; }

# ---- shims (R12g)
cat >"$S/shim/curl" <<EOF
#!/bin/bash
printf 'curl' >>"$S/argv.log"; printf ' %q' "\$@" >>"$S/argv.log"; echo >>"$S/argv.log"
prev=""
for a in "\$@"; do
  if [[ \$prev == -H || \$prev == --data-binary ]] && [[ \$a == @* ]]; then
    f="\${a#@}"; { echo "== \$prev \$f"; cat "\$f" 2>/dev/null; echo; } >>"$S/files.log"
    echo "TMPMODE \$(stat -c %a "\$(dirname "\$f")")" >>"$S/files.log"
  fi
  prev="\$a"
done
exec /usr/bin/curl "\$@"
EOF
cat >"$S/shim/python3" <<EOF
#!/bin/bash
printf 'python3' >>"$S/argv.log"; printf ' %q' "\$@" >>"$S/argv.log"; echo >>"$S/argv.log"
exec /usr/bin/python3 "\$@"
EOF
chmod +x "$S/shim/curl" "$S/shim/python3"
SPATH="$S/shim:/usr/local/bin:/usr/bin:/bin"

# smoke ENV... -> runs smoke.sh with a clean environment; sets OUT, ERR, RC, SECS
smoke() {
  : >"$S/argv.log"
  : >"$S/files.log"
  local t0=$SECONDS
  env -i HOME="$HOME" PATH="$SPATH" TMPDIR="$S/tmp" "$@" /bin/bash "$SMOKE" >"$S/out" 2>"$S/err"
  RC=$?
  SECS=$((SECONDS - t0))
  OUT="$(cat "$S/out")"
  ERR="$(cat "$S/err")"
}
tmp_empty() { [[ -z "$(ls -A "$S/tmp")" ]]; }
nocurl() { ! grep -q '^curl' "$S/argv.log"; }
STUBS=()
stub() { # SCENARIO -> prints base URL
  local pf="$S/port.$1.$RANDOM"
  /usr/bin/python3 "$R/qa/p5/smoke_stub.py" "$1" "$pf" "$S/stub-$1.log" >/dev/null 2>&1 &
  STUBS+=($!)
  for _ in $(seq 1 50); do [[ -s $pf ]] && break; sleep 0.1; done
  echo "http://127.0.0.1:$(cat "$pf")"
}
trap 'kill "${STUBS[@]}" 2>/dev/null' EXIT

# ---- snapshot (read-only)
snapshot() {
  local tok
  tok="$(/usr/bin/curl -s -m 10 -H 'Content-Type: application/json' --data-binary \
    '{"query":"mutation($e:String!,$p:String!){login(email:$e,password:$p){token}}","variables":{"e":"owner@mondal.store","p":"demo1234"}}' "$API/graphql" |
    /usr/bin/python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["login"]["token"])')"
  /usr/bin/curl -s -m 10 -H 'Content-Type: application/json' -H "Authorization: Bearer $tok" --data-binary \
    '{"query":"{ customerDues(shopId: \"shop-1\") { totalDue } }"}' "$API/graphql" | sha256sum
}
SNAP0="$(snapshot)"
code="$(/usr/bin/curl -s -m 5 "$API/healthz")"
[[ "$code" == *'"gemini":"fake"'* ]] || { echo "ABORT: local stack not up ($code)"; exit 3; }

echo "== local stack"
smoke API_URL=$API WEB_URL=$WEB EXPECT_GEMINI=fake SMOKE_PASSWORD=demo1234
want="$(printf 'PASS  %s\n' "api /healthz ok" "api gemini mode: fake" "web /healthz ok" "web / serves the dashboard" "graphql without a token is refused" \
  "login as owner@mondal.store" "customerDues of shop-1 readable" "another shop is FORBIDDEN")"
verdict P5-SMK-D01 "rc=$RC out=$OUT" '[[ $RC == 0 && "$(grep -E "^(PASS|FAIL|SKIP)" <<<"$OUT")" == "$want" && "$(tail -1 <<<"$OUT")" == "smoke: all checks passed" ]]'
# D05: the requests of that run
urls="$(grep '^curl' "$S/argv.log" | grep -oE "(-X [A-Z]+).* (http://[^ ]+)$" | sed -E 's/^-X ([A-Z]+).* (http[^ ]+)$/\1 \2/')"
want_urls="$(printf '%s\n' "GET $API/healthz" "GET $WEB/healthz" "GET $WEB/" "POST $API/graphql" "POST $API/graphql" "POST $API/graphql" "POST $API/graphql")"
bodies="$(grep -A1 '^== --data-binary' "$S/files.log" | grep -v '^==\|^--' )"
ops_ok="$(/usr/bin/python3 - "$bodies" <<'PY'
import json, sys
lines = [l for l in sys.argv[1].splitlines() if l.strip()]
ops = []
for l in lines:
    b = json.loads(l)
    q = b["query"]
    ops.append(("login" if "login(" in q else "dues:" + b["variables"].get("shopId", "?")) if ("login(" in q or "customerDues(" in q) else "OTHER")
print(",".join(ops))
PY
)"
D01_TMPMODES="$(grep '^TMPMODE' "$S/files.log" | sort -u | tr '\n' ' ')"
SNAP1="$(snapshot)"
verdict P5-SMK-D05 "urls=[$(tr '\n' ';' <<<"$urls")] ops=$ops_ok snapshot same=$([[ $SNAP0 == "$SNAP1" ]] && echo y || echo n)" \
  '[[ "$urls" == "$want_urls" && "$ops_ok" == "dues:shop-1,login,dues:shop-1,dues:smoke-other-shop" && "$SNAP0" == "$SNAP1" ]]'

smoke API_URL=$API WEB_URL=$WEB EXPECT_GEMINI=fake
verdict P5-SMK-D02 "rc=$RC" '[[ $RC == 0 && $(grep -c "^PASS" <<<"$OUT") == 5 ]] && grep -qx "SKIP  login and read (SMOKE_PASSWORD not set)" <<<"$OUT"'
smoke API_URL=$API EXPECT_GEMINI=fake SMOKE_PASSWORD=demo1234
verdict P5-SMK-D03 "rc=$RC" '[[ $RC == 0 ]] && grep -qx "SKIP  web (WEB_URL not set)" <<<"$OUT"'
smoke API_URL=$API/ EXPECT_GEMINI=any SMOKE_PASSWORD=demo1234
verdict P5-SMK-D04 "rc=$RC" '[[ $RC == 0 ]] && ! grep -qE "//(healthz|graphql)" "$S/argv.log"'
smoke API_URL=$API WEB_URL=$WEB SMOKE_PASSWORD=demo1234
verdict P5-SMK-N04 "rc=$RC" '[[ $RC == 1 ]] && grep -qx "FAIL  api gemini mode is '"'"'fake'"'"', expected '"'"'google'"'"'" <<<"$OUT"'
smoke API_URL=$API EXPECT_GEMINI=fake SMOKE_PASSWORD="$PWNEEDLE"
verdict P5-SMK-N08 "rc=$RC out=$(grep FAIL <<<"$OUT")" '[[ $RC == 1 ]] && grep -qx "FAIL  login as owner@mondal.store (HTTP 200, UNAUTHENTICATED)" <<<"$OUT" && ! grep -q customerDues <<<"$OUT" &&
  ! grep -qF "$PWNEEDLE" <<<"$OUT$ERR" && ! grep -qF "$PWNEEDLE" "$S/argv.log" && grep -qF "$PWNEEDLE" "$S/files.log"'
smoke API_URL=$API EXPECT_GEMINI=fake SMOKE_PASSWORD=
res P5-SMK-N16 RECORD "SMOKE_PASSWORD empty: rc=$RC, $(grep SKIP <<<"$OUT" | tr '\n' ' ')(cloud side: MK-N14 / D-103)"

echo "== usage errors"
bad=""
nu() { smoke "$@"; [[ $RC == 2 && $(grep -c . <<<"$ERR") == 1 && "$ERR" == smoke:* ]] && nocurl || bad+="[$* rc=$RC err=$ERR] "; }
nu
nu API_URL=localhost:8080
nu API_URL=ftp://x
nu API_URL=http://x/graphql
nu "API_URL=http://x?a=1"
nu API_URL=http://u:p@x
nu API_URL=$API WEB_URL=ftp://x
nu API_URL=$API EXPECT_GEMINI=mock
nu API_URL=$API SMOKE_SHOP=../x
nu API_URL=$API "SMOKE_SHOP=a b"
nu API_URL=$API SMOKE_SHOP="$(printf 'a%.0s' {1..65})"
for t in 0 abc 1000 -1 1.5; do nu API_URL=$API SMOKE_TIMEOUT=$t; done
mkdir -p "$S/nocurl" "$S/nopy"
ln -sf "$S/shim/python3" "$S/nocurl/python3"
ln -sf "$S/shim/curl" "$S/nopy/curl"
for d in nocurl nopy; do
  : >"$S/argv.log"
  env -i PATH="$S/$d" TMPDIR="$S/tmp" API_URL=$API /bin/bash "$SMOKE" >/dev/null 2>"$S/err"
  rc=$?
  [[ $rc == 2 ]] && grep -qE "smoke: (curl|python3) is required" "$S/err" && nocurl || bad+="[$d rc=$rc] "
done
verdict P5-SMK-N01 "$bad" '[[ -z "$bad" ]]'
bad=""
for u in http://localhost:99999 http://localhost:0; do smoke API_URL=$u; [[ $RC == 2 ]] || bad+="[$u rc=$RC] "; done
verdict P5-SMK-N02 "[D-104] port out of range not a usage error: $bad" '[[ -z "$bad" ]]'
smoke API_URL=http://127.0.0.1:9 SMOKE_TIMEOUT=2 EXPECT_GEMINI=any
verdict P5-SMK-N03 "[D-102] rc=$RC secs=$SECS line='$(grep 'api /healthz' <<<"$OUT")'" '[[ $RC == 1 && $SECS -lt 30 ]] && grep -qx "FAIL  api /healthz (HTTP 000)" <<<"$OUT"'

echo "== stub"
U="$(stub mock)"; smoke API_URL="$U" EXPECT_GEMINI=any
verdict P5-SMK-N05 "rc=$RC" '[[ $RC == 1 ]] && grep -qx "FAIL  api runs the offline mock (ADR-036: never in a deployment)" <<<"$OUT"'
bad=""
for sc in nonjson h500; do
  U="$(stub $sc)"; smoke API_URL="$U"
  [[ $RC == 1 ]] && grep -qE "^FAIL  api /healthz \(HTTP (200|500)\)" <<<"$OUT" && grep -q "FAIL  api gemini mode is 'unknown'" <<<"$OUT" && ! grep -q Traceback <<<"$OUT$ERR" || bad+="[$sc rc=$RC] "
done
verdict P5-SMK-N06 "$bad" '[[ -z "$bad" ]]'
U="$(stub notoken_data)"; smoke API_URL="$U"
verdict P5-SMK-N07 "rc=$RC" '[[ $RC == 1 ]] && grep -q "^FAIL  graphql without a token was not refused" <<<"$OUT"'
U="$(stub other_data)"; smoke API_URL="$U" SMOKE_PASSWORD=pw-1234
hdr="$(grep -B0 -A3 '^== -H' "$S/files.log" | grep -F "$TOKNEEDLE")"
verdict P5-SMK-N09 "rc=$RC" '[[ $RC == 1 ]] && grep -qx "FAIL  another shop was not refused (got '"''"')" <<<"$OUT" && ! grep -qF "$TOKNEEDLE" <<<"$OUT$ERR" && ! grep -qF "$TOKNEEDLE" "$S/argv.log" &&
  [[ "$(grep -F "$TOKNEEDLE" "$S/files.log" | grep -vc "^Authorization: Bearer $TOKNEEDLE$")" == 0 && -n "$hdr" ]]'
bad=""
for sc in dues_err dues_nonlist; do
  U="$(stub $sc)"; smoke API_URL="$U" SMOKE_PASSWORD=pw-1234
  [[ $RC == 1 ]] && grep -q "^FAIL  customerDues of shop-1" <<<"$OUT" || bad+="[$sc rc=$RC] "
done
verdict P5-SMK-N10 "$bad" '[[ -z "$bad" ]]'
U="$(stub slow)"; smoke API_URL="$U" WEB_URL="$U" SMOKE_PASSWORD=pw-1234 SMOKE_TIMEOUT=1
verdict P5-SMK-N11 "rc=$RC secs=$SECS pass=$(grep -c '^PASS' <<<"$OUT")" '[[ $RC == 1 && $SECS -lt 15 && $(grep -c "^PASS" <<<"$OUT") == 0 ]]'
U="$(stub ok)"; W="$(stub web_bad)"; smoke API_URL="$U" WEB_URL="$W"
verdict P5-SMK-N12 "rc=$RC" '[[ $RC == 1 ]] && grep -qx "FAIL  web / (HTTP 200)" <<<"$OUT" && grep -qx "FAIL  web /healthz (HTTP 404)" <<<"$OUT"'
U="$(stub ok)"
: >"$S/stub-ok.log"
PW='p"a\ss$(id)wörd'
smoke API_URL="$U" SMOKE_PASSWORD="$PW" 'SMOKE_EMAIL=a"b@c'
got="$(/usr/bin/python3 -c '
import json,sys
for l in open(sys.argv[1]):
    b=json.loads(json.loads(l)["body"])
    if "login(" in b["query"]: print(json.dumps(b["variables"], ensure_ascii=False))' "$S/stub-ok.log")"
want="$(/usr/bin/python3 -c 'import json,sys; print(json.dumps({"email":sys.argv[2],"password":sys.argv[1]}, ensure_ascii=False))' "$PW" 'a"b@c')"
verdict P5-SMK-N13 "got=$got" '[[ "$got" == "$want" ]] && grep -q "^PASS  login as a\"b@c" <<<"$OUT"'
U="$(stub redirect)"; smoke API_URL="$U" EXPECT_GEMINI=any
verdict P5-SMK-N14 "rc=$RC" '[[ $RC == 1 ]] && grep -qx "FAIL  api /healthz (HTTP 302)" <<<"$OUT" && ! grep -q -- "-L\|--location" "$S/argv.log"'

echo "== temp files"
D06_FAIL_EMPTY=1
tmp_empty || D06_FAIL_EMPTY=0
U="$(stub slow)"
/usr/bin/python3 - "$SMOKE" "$S" "$U" "$SPATH" <<'PY'
import os, signal, subprocess, sys, time
smoke, s, u, path = sys.argv[1:]
p = subprocess.Popen(["/bin/bash", smoke], env={"PATH": path, "TMPDIR": s + "/tmp", "API_URL": u, "SMOKE_TIMEOUT": "20"},
                     stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
time.sleep(1.5)
os.killpg(p.pid, signal.SIGINT)
try:
    rc = p.wait(timeout=15)
except subprocess.TimeoutExpired:
    p.kill(); rc = "timeout"
open(s + "/sigint.rc", "w").write(str(rc))
PY
sleep 0.5
verdict P5-SMK-N15 "rc=$(cat "$S/sigint.rc") tmp=$(ls -A "$S/tmp" | tr '\n' ' ')" '[[ "$(cat "$S/sigint.rc")" != timeout ]] && tmp_empty'
smoke API_URL=ftp://x
verdict P5-SMK-D06 "modes during run: $D01_TMPMODES; tmp empty after pass/fail runs=$D06_FAIL_EMPTY, after usage error=$(tmp_empty && echo y || echo n)" \
  '[[ "$D01_TMPMODES" == "TMPMODE 700 " && $D06_FAIL_EMPTY == 1 ]] && tmp_empty'

# ---- RUN-D04 live: the local web container answers /healthz like nginx.conf says
code="$(/usr/bin/curl -s -m 5 -o "$S/web.body" -w '%{http_code}' "$WEB/healthz")"
verdict P5-RUN-D04 "web /healthz http=$code" '[[ $code == 200 ]]'

SNAP2="$(snapshot)"
verdict P5-STK-SNAP "customerDues(shop-1) changed during the stack tests" '[[ "$SNAP0" == "$SNAP2" ]]'
echo
cut -f2 "$RES" | sort | uniq -c
grep -qP '\tFAIL\t' "$RES" && exit 1
exit 0
