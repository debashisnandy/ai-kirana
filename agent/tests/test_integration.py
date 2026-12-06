"""Integration: the tools against a real Galla backend (local compose stack with fake Gemini).

Skipped unless the integration environment is set (tests/it_env.py): there is no default
account since v3, so a local owner is signed up first and the agent account is configured:

    docker compose up -d backend fake-gemini identity-emulator
    SHOP=$(scripts/dev-signup.sh owner@example.test "IT Store")   # then AGENT_SHOP_ID=$SHOP in
    # backend/.env with AGENT_EMAIL/AGENT_PASSWORD, and `docker compose up -d backend` again
    docker compose --profile test run --rm -e GALLA_IT_URL=http://backend:8080 \
      -e GALLA_IT_EMULATOR=http://identity-emulator:9099 -e GALLA_IT_OWNER_EMAIL=owner@example.test \
      -e GALLA_IT_SHOP_ID=$SHOP -e GALLA_IT_AGENT_EMAIL -e GALLA_IT_AGENT_PASSWORD agent-test

This test uploads nothing, so it checks the call path, auth, shapes and the read-only guard,
not specific records.
"""

import pytest

from galla_agent.client import GallaAPIError, GraphQLClient
from galla_agent.config import Config
from galla_agent.tools import make_tools
from tests.it_env import AGENT_EMAIL, AGENT_PASSWORD, MISSING, SHOP, SKIP_REASON, URL

pytestmark = pytest.mark.skipif(bool(MISSING), reason=SKIP_REASON)


@pytest.fixture
def live():
    cfg = Config(api_url=URL, email=AGENT_EMAIL, password=AGENT_PASSWORD, shop_id=SHOP)
    c = GraphQLClient(cfg)
    yield c
    c.close()


def test_every_tool_answers_from_the_backend(live):
    for tool in make_tools(live, SHOP):
        out = tool()
        assert out["status"] in ("ok", "no_data"), (tool.__name__, out)
        assert f"shop={SHOP}" in out["source"]
    assert live.shop_timezone == "Asia/Kolkata"


def test_backend_rejects_other_shop(live):
    tools = {f.__name__: f for f in make_tools(live, "shop-not-mine")}
    out = tools["get_customer_dues"]()
    assert out["status"] == "error" and out["error"]["code"] == "FORBIDDEN"


def test_mutation_never_sent(live):
    with pytest.raises(GallaAPIError) as e:
        live.query('mutation { confirmExtraction(id: "x", kind: KHATA) { id } }')
    assert e.value.code == "READ_ONLY"


def test_backend_refuses_agent_writes_even_past_the_client_guard(live):
    """v3 P6 (D-108b): the agent account itself is read-only on the backend."""
    import httpx

    tok = live.ensure_login()  # the agent account's own session token
    r = httpx.post(
        f"{URL}/graphql",
        json={"query": f'mutation {{ triggerProcessing(shopId: "{SHOP}", date: "2001-01-01") {{ state }} }}'},
        headers={"Authorization": f"Bearer {tok}"},
        timeout=15,
    )
    assert r.json()["errors"][0]["extensions"]["code"] == "FORBIDDEN"
