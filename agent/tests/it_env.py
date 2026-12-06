"""Integration-test environment (execution-plan v3 P6): no literal logins.

Since v3 the backend has no default account. The integration tests need:

    GALLA_IT_URL             backend URL, e.g. http://backend:8080 (compose network)
    GALLA_IT_EMULATOR        Firebase Auth emulator URL, e.g. http://identity-emulator:9099
    GALLA_IT_OWNER_EMAIL     a local owner created by scripts/dev-signup.sh
    GALLA_IT_SHOP_ID         that owner's shop id (printed by dev-signup.sh)
    GALLA_IT_AGENT_EMAIL     the agent service account (backend AGENT_EMAIL)
    GALLA_IT_AGENT_PASSWORD  its password (backend AGENT_PASSWORD; AGENT_SHOP_ID = the shop above)

Tests skip, naming the missing variables, when any is unset.
"""

from __future__ import annotations

import json
import os
import urllib.parse

import httpx

URL = os.environ.get("GALLA_IT_URL", "")
EMULATOR = os.environ.get("GALLA_IT_EMULATOR", "")
OWNER_EMAIL = os.environ.get("GALLA_IT_OWNER_EMAIL", "")
SHOP = os.environ.get("GALLA_IT_SHOP_ID", "")
AGENT_EMAIL = os.environ.get("GALLA_IT_AGENT_EMAIL", "")
AGENT_PASSWORD = os.environ.get("GALLA_IT_AGENT_PASSWORD", "")

_NAMES = {
    "GALLA_IT_URL": URL,
    "GALLA_IT_EMULATOR": EMULATOR,
    "GALLA_IT_OWNER_EMAIL": OWNER_EMAIL,
    "GALLA_IT_SHOP_ID": SHOP,
    "GALLA_IT_AGENT_EMAIL": AGENT_EMAIL,
    "GALLA_IT_AGENT_PASSWORD": AGENT_PASSWORD,
}
MISSING = sorted(k for k, v in _NAMES.items() if not v)
SKIP_REASON = "integration env not set: " + ", ".join(MISSING) + " (see tests/it_env.py)"


def owner_token() -> str:
    """Owner session for setup calls: emulator Google sign-in → backend signInWithGoogle.

    Uses the same fake Google subject as scripts/dev-signup.sh, so it reaches that owner.
    """
    sub = "dev-" + "".join(c if c.isalnum() else "-" for c in OWNER_EMAIL.lower())[:60]
    fake = json.dumps({"sub": sub, "email": OWNER_EMAIL, "email_verified": True})
    r = httpx.post(
        f"{EMULATOR}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=local-fake-key",
        json={
            "postBody": "id_token=" + urllib.parse.quote(fake) + "&providerId=google.com",
            "requestUri": "http://localhost",
            "returnSecureToken": True,
        },
        timeout=15,
    )
    r.raise_for_status()
    q = "mutation S($t: String!) { signInWithGoogle(idToken: $t) { status auth { token shop { id } } } }"
    body = httpx.post(f"{URL}/graphql", json={"query": q, "variables": {"t": r.json()["idToken"]}}, timeout=15).json()
    res = body["data"]["signInWithGoogle"]
    assert res["status"] == "SIGNED_IN" and res["auth"]["shop"]["id"] == SHOP, (
        "GALLA_IT_OWNER_EMAIL is not the owner of GALLA_IT_SHOP_ID; run scripts/dev-signup.sh"
    )
    return res["auth"]["token"]
