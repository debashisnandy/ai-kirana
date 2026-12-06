#!/usr/bin/env bash
# Post-deploy smoke test (make cloud-up step 5; also runs against the local compose stack).
#
#   API_URL=https://galla-api-...run.app WEB_URL=https://galla-web-...run.app \
#   SMOKE_EMAIL=agent@galla.app SMOKE_SHOP=shop-... SMOKE_PASSWORD=... deploy/smoke.sh
#
# Local stack (agent account from backend/.env; there is no default account since v3):
#   API_URL=http://localhost:8080 WEB_URL=http://localhost:5173 EXPECT_GEMINI=fake \
#   SMOKE_EMAIL=... SMOKE_SHOP=... SMOKE_PASSWORD=... deploy/smoke.sh
#
# Checks (read-only: no upload, no approval, nothing written to the shop data):
#   1. API /health answers ok, with the expected Gemini mode (google in the cloud, ADR-036:
#      never the offline mock).
#   2. Web /health and / answer (skipped when WEB_URL is empty).
#   3. GraphQL without a token is refused (UNAUTHENTICATED); bad Identity Platform tokens and the
#      pre-v3 published demo login are refused (no default account).
#   4. The agent's login works, its shop's dues can be read, another shop is FORBIDDEN and a
#      mutation (triggerProcessing) is FORBIDDEN (read-only account). Skipped with a notice
#      when SMOKE_EMAIL, SMOKE_SHOP or SMOKE_PASSWORD is empty (no agent account yet).
#
# Exit 0 when every check passed, 1 when any failed, 2 on bad usage. The password and the
# token are never printed.

set -uo pipefail

API_URL="${API_URL:-}"
WEB_URL="${WEB_URL:-}"
MOBILE_URL="${SMOKE_MOBILE_URL:-}"
EXPECT_GEMINI="${EXPECT_GEMINI:-google}"
SMOKE_VERSION="${SMOKE_VERSION:-v3}"
SMOKE_EMAIL="${SMOKE_EMAIL:-}"
SMOKE_PASSWORD="${SMOKE_PASSWORD:-}"
SMOKE_SHOP="${SMOKE_SHOP:-}"
SMOKE_OWNER_TOKEN="${SMOKE_OWNER_TOKEN:-}"
TIMEOUT="${SMOKE_TIMEOUT:-15}"

usage() { echo "smoke: $*" >&2; exit 2; }

# Base URLs: http(s)://host[:port] only (a path or query would change every request); the port
# must be 1-65535 (QA D-104).
url_ok() {
  [[ "$1" =~ ^https?://[A-Za-z0-9.-]+(:([0-9]{1,5}))?/?$ ]] || return 1
  [[ -z "${BASH_REMATCH[2]}" ]] || ((10#${BASH_REMATCH[2]} >= 1 && 10#${BASH_REMATCH[2]} <= 65535))
}
[[ -n "$API_URL" ]] || usage "API_URL is required"
url_ok "$API_URL" || usage "API_URL must be http(s)://host[:port]"
[[ -z "$WEB_URL" ]] || url_ok "$WEB_URL" || usage "WEB_URL must be http(s)://host[:port]"
[[ -z "$MOBILE_URL" ]] || url_ok "$MOBILE_URL" || usage "SMOKE_MOBILE_URL must be http(s)://host[:port]"
[[ "$SMOKE_VERSION" =~ ^(v3|v4)$ ]] || usage "SMOKE_VERSION must be v3 or v4"
if [[ "$SMOKE_VERSION" == v4 ]]; then
  [[ -n "$WEB_URL" && -n "$MOBILE_URL" ]] || usage "v4 needs both browser URLs"
  [[ -n "$SMOKE_SHOP" ]] || usage "v4 needs the smoke shop id"
  if [[ -z "$SMOKE_EMAIL" || -z "$SMOKE_PASSWORD" ]]; then
    [[ -n "$SMOKE_OWNER_TOKEN" && "$API_URL" == https://api.galla-ai.in ]] ||
      usage "v4 needs agent credentials in staging or a judge session on api.galla-ai.in"
  fi
fi
[[ "$EXPECT_GEMINI" =~ ^(google|fake|any)$ ]] || usage "EXPECT_GEMINI must be google, fake or any"
[[ -z "$SMOKE_SHOP" || "$SMOKE_SHOP" =~ ^[A-Za-z0-9_-]{1,64}$ ]] || usage "SMOKE_SHOP must be a shop id (or empty)"
[[ "$TIMEOUT" =~ ^[0-9]{1,3}$ && "$TIMEOUT" -ge 1 ]] || usage "SMOKE_TIMEOUT must be whole seconds (1-999)"
command -v curl >/dev/null || usage "curl is required"
command -v python3 >/dev/null || usage "python3 is required"
API_URL="${API_URL%/}"
WEB_URL="${WEB_URL%/}"

failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1"; failures=$((failures + 1)); }
skip() { echo "SKIP  $1"; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# http GET|POST URL [JSON body file] -> prints the status code, or 000 when there was no answer
# (curl itself prints 000 then, so nothing is added: QA D-102); body in $TMP/body.
# No auth header is ever passed on the command line (it would show in `ps`): headers come
# from a file.
http() {
  local method="$1" url="$2" data="${3:-}"
  local args=(-sS -o "$TMP/body" -w '%{http_code}' --max-time "$TIMEOUT" -X "$method" -H @"$TMP/headers")
  [[ -n "$data" ]] && args+=(--data-binary @"$data")
  : >"$TMP/body"
  local code
  code="$(curl "${args[@]}" "$url" 2>/dev/null)" || true
  [[ "$code" =~ ^[0-9]{3}$ ]] || code="000"
  echo "$code"
}

# json EXPR: evaluates a Python expression on the parsed body (variable b); prints the result,
# or nothing when the body is not JSON or the expression fails.
json() {
  python3 - "$1" "$TMP/body" <<'PY' 2>/dev/null
import json, sys
expr, path = sys.argv[1], sys.argv[2]
try:
    b = json.load(open(path, encoding="utf-8"))
    v = eval(expr, {"__builtins__": {}}, {"b": b, "isinstance": isinstance, "dict": dict, "list": list, "len": len})
except Exception:
    sys.exit(0)
print(v if not isinstance(v, bool) else str(v).lower())
PY
}

# gql QUERY_JSON_FILE [TOKEN] -> status code; body in $TMP/body.
gql() {
  printf 'Content-Type: application/json\n' >"$TMP/headers"
  [[ -n "${2:-}" ]] && printf 'Authorization: Bearer %s\n' "$2" >>"$TMP/headers"
  http POST "$API_URL/graphql" "$1"
}

# First error code of a GraphQL answer, or empty.
err_code() { json '(b.get("errors") or [{}])[0].get("extensions", {}).get("code", "") if isinstance(b, dict) else ""'; }

# --- 1. API health ---
: >"$TMP/headers"
code="$(http GET "$API_URL/health")"
status="$(json 'b.get("status")')"
gemini="$(json 'b.get("gemini")')"
mock="$(json 'b.get("mock")')"
if [[ "$code" == 200 && "$status" == ok ]]; then
  pass "api /health ok"
else
  fail "api /health (HTTP $code)"
fi
if [[ "$mock" == true ]]; then
  fail "api runs the offline mock (ADR-036: never in a deployment)"
elif [[ "$EXPECT_GEMINI" == any || "$gemini" == "$EXPECT_GEMINI" ]]; then
  pass "api gemini mode: ${gemini:-unknown}"
else
  fail "api gemini mode is '${gemini:-unknown}', expected '$EXPECT_GEMINI'"
fi
if [[ "$SMOKE_VERSION" == v4 ]]; then
  if [[ "$(json 'b.get("db")')" == ok && "$(json 'b.get("pubsub")')" == ok &&
        "$(json 'b.get("decisions") in ("fallback", "decisions")')" == true && "$mock" == false ]]; then
    pass "api v4 health components are ready"
  else
    fail "api v4 health components"
  fi
fi

# --- 2. Web ---
if [[ -n "$WEB_URL" ]]; then
  : >"$TMP/headers"
  code="$(http GET "$WEB_URL/health")"
  if [[ "$code" == 200 ]]; then pass "web /health ok"; else fail "web /health (HTTP $code)"; fi
  code="$(http GET "$WEB_URL/")"
  if [[ "$code" == 200 ]] && grep -qi '<html' "$TMP/body"; then
    pass "web / serves the dashboard"
  else
    fail "web / (HTTP $code)"
  fi
else
  skip "web (WEB_URL not set)"
fi
if [[ -n "$MOBILE_URL" ]]; then
  : >"$TMP/headers"
  code="$(http GET "${MOBILE_URL%/}/healthz")"
  if [[ "$code" == 200 ]]; then pass "mobile web /healthz ok"; else fail "mobile web /healthz (HTTP $code)"; fi
  code="$(http GET "${MOBILE_URL%/}/")"
  if [[ "$code" == 200 ]] && grep -qi '<html' "$TMP/body"; then
    pass "mobile web / serves Expo"
  else
    fail "mobile web / (HTTP $code)"
  fi
fi

# --- 3. Auth is enforced ---
# shellcheck disable=SC2016  # $shopId is a GraphQL variable, not a shell one
printf '{"query":"query Dues($shopId: ID!) { customerDues(shopId: $shopId) { totalDue } }","variables":{"shopId":"%s"}}' "${SMOKE_SHOP:-smoke-shop}" >"$TMP/dues.json"
code="$(gql "$TMP/dues.json")"
if [[ "$(err_code)" == UNAUTHENTICATED ]]; then
  pass "graphql without a token is refused"
else
  fail "graphql without a token was not refused (HTTP $code)"
fi

# A Google ID token that is not one is refused (the owner sign-in path, v3 §3.3).
# shellcheck disable=SC2016  # $idToken is a GraphQL variable
printf '{"query":"mutation S($idToken: String!) { signInWithGoogle(idToken: $idToken) { status } }","variables":{"idToken":"bad"}}' >"$TMP/google.json"
code="$(gql "$TMP/google.json")"
if [[ "$(err_code)" == UNAUTHENTICATED ]]; then
  pass "signInWithGoogle with a bad ID token is refused"
else
  fail "signInWithGoogle with a bad ID token was not refused (HTTP $code, '$(err_code)')"
fi

# shellcheck disable=SC2016  # $idToken is a GraphQL variable
printf '{"query":"mutation S($idToken: String!) { signInWithPassword(idToken: $idToken) { token } }","variables":{"idToken":"bad"}}' >"$TMP/password.json"
code="$(gql "$TMP/password.json")"
if [[ "$(err_code)" == UNAUTHENTICATED ]]; then
  pass "signInWithPassword with a bad ID token is refused"
else
  fail "signInWithPassword with a bad ID token was not refused (HTTP $code, '$(err_code)')"
fi

# The pre-v3 demo login was published, so it must never work again (no default account).
# shellcheck disable=SC2016  # GraphQL variables
printf '{"query":"mutation L($email: String!, $password: String!) { login(email: $email, password: $password) { token } }","variables":{"email":"%s","password":"%s"}}' \
  "owner@mondal.store" "demo1234" >"$TMP/old.json" # legacy-login-check
code="$(gql "$TMP/old.json")"
if [[ "$(err_code)" == UNAUTHENTICATED && -z "$(json 'b["data"]["login"]["token"]')" ]]; then
  pass "the old demo login is refused"
else
  fail "the old demo login was not refused (HTTP $code, '$(err_code)')"
fi

# --- 4. Login and read ---
if [[ -n "$SMOKE_OWNER_TOKEN" && -z "$SMOKE_PASSWORD" ]]; then
  code="$(gql "$TMP/dues.json" "$SMOKE_OWNER_TOKEN")"
  if [[ "$code" == 200 && -z "$(err_code)" && "$(json 'isinstance(b["data"]["customerDues"], list)')" == true ]]; then
    pass "judge reads the imported shop"
  else
    fail "judge could not read the imported shop (HTTP $code, $(err_code))"
  fi
  sed 's/"shopId":"[^"]*"/"shopId":"smoke-other-shop"/' "$TMP/dues.json" >"$TMP/other.json"
  gql "$TMP/other.json" "$SMOKE_OWNER_TOKEN" >/dev/null
  if [[ "$(err_code)" == FORBIDDEN ]]; then
    pass "another shop is FORBIDDEN"
  else
    fail "another shop was not refused (got '$(err_code)')"
  fi
elif [[ -z "$SMOKE_PASSWORD" || -z "$SMOKE_EMAIL" || -z "$SMOKE_SHOP" ]]; then
  skip "agent login and read (SMOKE_EMAIL, SMOKE_SHOP or SMOKE_PASSWORD not set: no agent account yet)"
else
  SMOKE_EMAIL="$SMOKE_EMAIL" SMOKE_PASSWORD="$SMOKE_PASSWORD" python3 - "$TMP/login.json" <<'PY'
import json, os, sys
q = "mutation Login($email: String!, $password: String!) { login(email: $email, password: $password) { token } }"
json.dump({"query": q, "variables": {"email": os.environ["SMOKE_EMAIL"], "password": os.environ["SMOKE_PASSWORD"]}}, open(sys.argv[1], "w"))
PY
  code="$(gql "$TMP/login.json")"
  token="$(json 'b["data"]["login"]["token"]')"
  rm -f "$TMP/login.json"
  if [[ -z "$token" ]]; then
    fail "login as $SMOKE_EMAIL (HTTP $code, $(err_code))"
  else
    pass "login as $SMOKE_EMAIL"
    code="$(gql "$TMP/dues.json" "$token")"
    if [[ "$code" == 200 && -z "$(err_code)" && "$(json 'isinstance(b["data"]["customerDues"], list)')" == true ]]; then
      pass "customerDues of $SMOKE_SHOP readable"
    else
      fail "customerDues of $SMOKE_SHOP (HTTP $code, $(err_code))"
    fi
    # shellcheck disable=SC2016  # GraphQL variable
    printf '{"query":"query Dues($shopId: ID!) { customerDues(shopId: $shopId) { totalDue } }","variables":{"shopId":"smoke-other-shop"}}' >"$TMP/other.json"
    gql "$TMP/other.json" "$token" >/dev/null
    if [[ "$(err_code)" == FORBIDDEN ]]; then
      pass "another shop is FORBIDDEN"
    else
      fail "another shop was not refused (got '$(err_code)')"
    fi
    # The agent account is read-only: a mutation is refused before it runs (an old date, so
    # even a wrong answer would not touch today's data).
    # shellcheck disable=SC2016  # GraphQL variables
    printf '{"query":"mutation T($shopId: ID!, $date: Date!) { triggerProcessing(shopId: $shopId, date: $date) { state } }","variables":{"shopId":"%s","date":"2000-01-01"}}' "$SMOKE_SHOP" >"$TMP/mutation.json"
    gql "$TMP/mutation.json" "$token" >/dev/null
    if [[ "$(err_code)" == FORBIDDEN ]]; then
      pass "the agent account cannot mutate (FORBIDDEN)"
    else
      fail "a mutation by the agent account was not refused (got '$(err_code)')"
    fi
  fi
  rm -f "$TMP/headers"
fi

if [[ "${SMOKE_STAGING_PIPELINE:-0}" == 1 && "$failures" == 0 ]]; then
  if [[ "$SMOKE_VERSION" != v4 || ! "$API_URL" =~ ^https://api-staging\.[0-9.]+\.sslip\.io$ ]]; then
    usage "the pipeline smoke needs a v4 staging gateway"
  fi
  if GALLA_API_URL="$API_URL" GALLA_SHOP_ID="$SMOKE_SHOP" \
      python3 "$(dirname "$0")/../scripts/api_samples.py" smoke; then
    pass "staging signed uploads, silence, and real audio"
  else
    fail "staging pipeline"
  fi
fi

echo "---"
if ((failures > 0)); then
  echo "smoke: $failures check(s) failed"
  exit 1
fi
echo "smoke: all checks passed"
