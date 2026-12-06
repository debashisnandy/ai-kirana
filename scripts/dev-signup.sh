#!/usr/bin/env bash
# Sign up (or sign in) a LOCAL shop owner through the Firebase Auth emulator and print the shop
# id (execution-plan v3 §3.6). Local stack only: the backend accepts emulator tokens only when
# IDENTITY_EMULATOR_HOST is set, which is refused on Cloud Run.
#
# Usage:
#   scripts/dev-signup.sh <email> "<shop name>" [owner name] [hi-IN|bn-IN|en-IN]
# Environment (optional):
#   GALLA_API_URL      backend URL          (default http://localhost:8080)
#   IDENTITY_EMULATOR  emulator URL         (default http://localhost:9099)
# Output (stdout): the shop id, e.g. shop-1a2b3c4d5e6f. Set it as AGENT_SHOP_ID in backend/.env
# (and GALLA_SHOP_ID in agent/.env), then restart the backend, to give the agent a shop to read.
#
# The same email always maps to the same emulator account, so running it twice signs in to the
# existing shop instead of creating a second one.
set -euo pipefail

if [[ $# -lt 2 ]]; then
  sed -n '2,15p' "$0" >&2
  exit 2
fi

exec python3 -I - "$@" <<'PY'
import json, os, sys, urllib.parse, urllib.request, urllib.error

email, shop_name = sys.argv[1], sys.argv[2]
owner = sys.argv[3] if len(sys.argv) > 3 else email.split("@")[0]
lang = sys.argv[4] if len(sys.argv) > 4 else "bn-IN"
api = os.environ.get("GALLA_API_URL", "http://localhost:8080").rstrip("/")
emu = os.environ.get("IDENTITY_EMULATOR", "http://localhost:9099").rstrip("/")

for u in (api, emu):
    host = urllib.parse.urlparse(u).hostname or ""
    if host not in ("localhost", "127.0.0.1", "::1") and not host.endswith(".localhost"):
        sys.exit(f"refusing non-local URL host {host!r}: this script is for the local stack only")


def post(url, body):
    req = urllib.request.Request(url, data=json.dumps(body).encode(), method="POST",
                                 headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=15) as r:
            return json.load(r)
    except urllib.error.HTTPError as e:
        sys.exit(f"{url}: HTTP {e.code}: {e.read().decode()[:300]}")
    except urllib.error.URLError as e:
        sys.exit(f"{url}: not reachable ({e.reason}); is `docker compose up` running?")


# A stable fake Google subject per email, so repeat runs reach the same account.
sub = "dev-" + "".join(c if c.isalnum() else "-" for c in email.lower())[:60]
fake_google_token = json.dumps({"sub": sub, "email": email, "email_verified": True, "name": owner})
idp = post(f"{emu}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=local-fake-key", {
    "postBody": "id_token=" + urllib.parse.quote(fake_google_token) + "&providerId=google.com",
    "requestUri": "http://localhost", "returnSecureToken": True, "returnIdpCredential": True,
})
id_token = idp.get("idToken")
if not id_token:
    sys.exit("emulator returned no idToken")


def gql(query, variables):
    out = post(f"{api}/graphql", {"query": query, "variables": variables})
    if out.get("errors"):
        e = out["errors"][0]
        sys.exit(f"backend: {e.get('extensions', {}).get('code')}: {e.get('message')}")
    return out["data"]


signin = gql("mutation S($t: String!) { signInWithGoogle(idToken: $t) { status auth { shop { id name } } } }",
             {"t": id_token})["signInWithGoogle"]
if signin["status"] == "SIGNED_IN":
    shop = signin["auth"]["shop"]
    print(f"signed in to existing shop {shop['name']!r}", file=sys.stderr)
else:
    shop = gql("mutation R($t: String!, $i: RegisterShopInput!) { registerShop(idToken: $t, input: $i) { shop { id name } } }",
               {"t": id_token, "i": {"shopName": shop_name, "ownerName": owner, "preferredLanguage": lang}})["registerShop"]["shop"]
    print(f"registered shop {shop['name']!r}", file=sys.stderr)
print(shop["id"])
PY
