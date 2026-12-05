"""Integration: the tools against a real Galla backend (local compose stack with fake Gemini).

Skipped unless GALLA_IT_URL is set, e.g. inside the compose network:

    docker compose up -d backend fake-gemini
    docker compose --profile test run --rm -e GALLA_IT_URL=http://backend:8080 agent-test

The stack is fresh: the demo shop exists, and this test uploads nothing, so it checks the call
path, auth, shapes and the read-only guard, not specific records.
"""

import os

import pytest

from galla_agent.client import GallaAPIError, GraphQLClient
from galla_agent.config import Config
from galla_agent.tools import make_tools

URL = os.environ.get("GALLA_IT_URL")
pytestmark = pytest.mark.skipif(not URL, reason="GALLA_IT_URL not set (needs the compose stack)")


@pytest.fixture
def live():
    cfg = Config(api_url=URL or "", email="owner@mondal.store", password="demo1234", shop_id="shop-1")
    c = GraphQLClient(cfg)
    yield c
    c.close()


def test_every_tool_answers_from_the_backend(live):
    for tool in make_tools(live, "shop-1"):
        out = tool()
        assert out["status"] in ("ok", "no_data"), (tool.__name__, out)
        assert "shop=shop-1" in out["source"]
    assert live.shop_timezone == "Asia/Kolkata"


def test_backend_rejects_other_shop(live):
    tools = {f.__name__: f for f in make_tools(live, "shop-2")}
    out = tools["get_customer_dues"]()
    assert out["status"] == "error" and out["error"]["code"] == "FORBIDDEN"


def test_mutation_never_sent(live):
    with pytest.raises(GallaAPIError) as e:
        live.query('mutation { confirmExtraction(id: "x", kind: KHATA) { id } }')
    assert e.value.code == "READ_ONLY"
