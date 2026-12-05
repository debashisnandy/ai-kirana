"""P3 QA — integration (IT) against the local compose stack (backend + fake-gemini). Skipped unless
GALLA_IT_URL is set (qa/p3/harness_test.sh, group G3). Setup calls (upload, trigger, confirm, dismiss,
health) use a separate plain httpx client logged in as the owner, never the agent's client. Every write
uses dates picked per run, so repeated runs on a kept volume do not mix."""

from __future__ import annotations

import hashlib
import json
import os
import random
from datetime import date, timedelta

import httpx
import pytest

from galla_agent import tools as T
from galla_agent.client import GallaAPIError, GraphQLClient
from galla_agent.config import Config
from tests.qa_p3_support import record

URL = os.environ.get("GALLA_IT_URL")
pytestmark = pytest.mark.skipif(not URL, reason="GALLA_IT_URL not set (needs the compose stack)")
PW = "demo1234"
WRONG_PW = "Wrong-Pw-QA-P3-7f3a"
RUN = random.Random(os.urandom(8)).randrange(1, 30_000)
DAY0 = date(2001, 1, 1) + timedelta(days=RUN)
D_RAMESH, D_SURESH, D_TRIGGER = (str(DAY0 + timedelta(days=i)) for i in range(3))


def cfg(**kw):
    base = {"api_url": URL or "", "email": "owner@mondal.store", "password": PW, "shop_id": "shop-1"}
    base.update(kw)
    return Config(**base)


class Setup:
    def __init__(self):
        self.h = httpx.Client(base_url=URL or "", timeout=60)
        tok = self.gql(
            "mutation Login($email: String!, $password: String!) { login(email: $email, password: $password) { token } }",
            {"email": "owner@mondal.store", "password": PW},
            auth=False,
        )["login"]["token"]
        self.h.headers["Authorization"] = f"Bearer {tok}"

    def gql(self, q, v=None, auth=True):
        r = self.h.post("/graphql", json={"query": q, "variables": v or {}})
        body = r.json()
        assert not body.get("errors"), body
        return body["data"]

    def upload_and_process(self, fixture, day, device):
        data = f"FIXTURE:{fixture}".encode()
        form = {
            "checksum": hashlib.sha256(data).hexdigest(),
            "chunkSeq": "0",
            "clientChunkId": f"{device}-0",
            "codec": "audio/webm",
            "deviceId": device,
            "durationSec": "30",
            "sampleRate": "16000",
            "shopId": "shop-1",
            "startedAt": f"{day}T10:00:00+05:30",
        }
        r = self.h.post("/api/upload/chunk", data=form, files={"file": ("c.webm", data, "audio/webm")})
        assert r.status_code in (200, 201), r.text
        job = self.gql(
            "mutation Trigger($shopId: ID!, $date: Date!) { triggerProcessing(shopId: $shopId, date: $date) { id state } }",
            {"shopId": "shop-1", "date": day},
        )["triggerProcessing"]
        assert job["state"] == "DONE", job

    def act(self, mutation, kid):
        q = f"mutation A($id: ID!, $kind: ExtractionKind!) {{ {mutation}(id: $id, kind: $kind) }}"
        return self.gql(q, {"id": kid, "kind": "KHATA"})


def pending(tools):
    return {r["id"]: r for r in tools["get_pending_khata"]()["data"] or []}


def dues(tools):
    return {r["customer"]: r["due_rupees"] for r in tools["get_customer_dues"]()["data"] or []}


class Counting(httpx.BaseTransport):
    def __init__(self, forge_first=False):
        self.inner = httpx.HTTPTransport()
        self.logins = 0
        self.queries = 0
        self.forge_first = forge_first

    def handle_request(self, request):
        q = json.loads(request.content)["query"]
        if q.lstrip().startswith("mutation Login"):
            self.logins += 1
        else:
            self.queries += 1
            if self.forge_first and self.queries == 1:
                request.headers["Authorization"] = "Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ4In0.forged"
        return self.inner.handle_request(request)


def agent_tools(shop="shop-1", **kw):
    c = GraphQLClient(cfg(**kw))
    return {f.__name__: f for f in T.make_tools(c, shop)}, c


@pytest.fixture(scope="module")
def flow():
    """Shared setup (IT-D01, IT-N07, IT-N08): Ramesh pending → approved; Suresh pending → dismissed."""
    s = Setup()
    tools, _ = agent_tools()
    base_pending, base_dues = pending(tools), dues(tools)
    s.upload_and_process("bn-credit-ramesh", D_RAMESH, f"qa-p3-{RUN}-a")
    p1 = pending(tools)
    new_r = {k: v for k, v in p1.items() if k not in base_pending}
    d_mid = dues(tools)
    for kid in new_r:
        s.act("confirmExtraction", kid)
    p2, d2 = pending(tools), dues(tools)
    s.upload_and_process("hi-credit-suresh", D_SURESH, f"qa-p3-{RUN}-b")
    p3 = pending(tools)
    new_s = {k: v for k, v in p3.items() if k not in p2}
    for kid in new_s:
        s.act("dismissExtraction", kid)
    return {
        "setup": s,
        "tools": tools,
        "base_dues": base_dues,
        "new_r": new_r,
        "d_mid": d_mid,
        "p2": p2,
        "d2": d2,
        "new_s": new_s,
        "p4": pending(tools),
        "d4": dues(tools),
    }


def test_qa_p3_it_d01_pending_then_approved(flow):
    """P3-IT-D01: a new khata is pending (not a due) until the owner approves it (ADR-018 end to end)."""
    new = flow["new_r"]
    assert len(new) == 1, new
    ((kid, r),) = new.items()
    assert (
        r["customer"] == "Ramesh"
        and r["amount_rupees"] == 450
        and r["status"] == "PENDING_OWNER_APPROVAL"
        and "৪৫০" in r["evidence"]
    )
    assert flow["d_mid"].get("Ramesh") == flow["base_dues"].get("Ramesh")
    assert kid not in flow["p2"]
    assert flow["d2"]["Ramesh"] == (flow["base_dues"].get("Ramesh") or 0) + 450


def test_qa_p3_it_d02_default_date_is_backend_today():
    """P3-IT-D02: the agent's default date equals the backend's shop-local today."""
    tools, _ = agent_tools()
    s = Setup()
    for _ in range(2):
        backend = s.gql('query { dashboard(shopId: "shop-1") { date } }')["dashboard"]["date"]
        mine = tools["get_dashboard"]()["data"]["date"]
        if mine == backend:
            break
    assert mine == backend


def test_qa_p3_it_d03_one_login_for_many_calls():
    """P3-IT-D03: ten tool calls, one login."""
    tr = Counting()
    c = GraphQLClient(cfg(), transport=tr)
    tools = T.make_tools(c, "shop-1")
    outs = [f()["status"] for f in tools * 2]
    assert set(outs) <= {"ok", "no_data"} and tr.logins == 1 and tr.queries == 10


def test_qa_p3_it_n01_write_via_query_keyword_never_reaches_backend():
    """P3-IT-N01 [D-60]: a write field sent with the query keyword is refused and no job is created."""
    tools, c = agent_tools()
    outcome = None
    try:
        outcome = c.query(f'{{ triggerProcessing(shopId: "shop-1", date: "{D_TRIGGER}") {{ state }} }}')
    except GallaAPIError as e:
        outcome = e.code
    status = Setup().gql(f'query {{ processingStatus(shopId: "shop-1", date: "{D_TRIGGER}") {{ state }} }}')["processingStatus"]
    record("query() outcome / processingStatus after the attempt", (outcome, status))
    assert outcome == "READ_ONLY", f"the write was sent; backend answered {outcome}"
    assert status is None, f"the backend created a job: {status}"


def test_qa_p3_it_n02_forged_token_relogin_once():
    """P3-IT-N02: a refused token gives one re-login and the call succeeds (2 logins, 2 queries)."""
    tr = Counting(forge_first=True)
    out = T.make_tools(GraphQLClient(cfg(), transport=tr), "shop-1")[0]()
    assert out["status"] in ("ok", "no_data") and (tr.logins, tr.queries) == (2, 2)


def test_qa_p3_it_n03_wrong_password():
    """P3-IT-N03 [D-68]: wrong password → UNAUTHENTICATED, no data, no password, one login request."""
    tr = Counting()
    out = T.make_tools(GraphQLClient(cfg(password=WRONG_PW), transport=tr), "shop-1")[0]()
    assert out["status"] == "error" and out["error"]["code"] == "UNAUTHENTICATED" and out["data"] is None
    assert WRONG_PW not in json.dumps(out)
    assert tr.logins == 1, f"login requests: {tr.logins}"


def test_qa_p3_it_n04_other_shop_forbidden():
    """P3-IT-N04: tools bound to another shop all get FORBIDDEN (rule 8)."""
    tools, _ = agent_tools(shop="shop-2")
    for name, f in tools.items():
        out = f()
        assert out["status"] == "error" and out["error"]["code"] == "FORBIDDEN", (name, out)


def test_qa_p3_it_n05_unreachable_backend():
    """P3-IT-N05: an unreachable backend → UNAVAILABLE, no address in the message."""
    c = GraphQLClient(Config(api_url="http://127.0.0.1:9", email="e", password="p", shop_id="shop-1", timeout=2))
    out = T.make_tools(c, "shop-1")[0]()
    assert out["status"] == "error" and out["error"]["code"] == "UNAVAILABLE"
    assert "127.0.0.1" not in json.dumps(out) and ":9" not in json.dumps(out)


def test_qa_p3_it_n06_fake_data_is_labelled():
    """P3-IT-N06 [D-77]: with /healthz gemini=fake (or mock=true) the agent output marks the data mode."""
    h = httpx.get(f"{URL}/healthz", timeout=10).json()
    record("healthz", h)
    tools, _ = agent_tools()
    outs = [f() for f in tools.values()]
    if h.get("gemini") == "google" and not h.get("mock"):
        pytest.skip("live backend: nothing to label")
    labelled = [
        o
        for o in outs
        if o.get("data_mode") in ("fake", "mock") or "fake" in o.get("source", "") or "mock" in o.get("source", "")
    ]
    assert len(labelled) == len(outs), "agent output does not say the data is from a fake/mock backend"


def test_qa_p3_it_n07_board_filters_record(flow):
    """P3-IT-N07 (record only, D-80 deferred to P6): boards and dashboard top lists for a day with no audio."""
    t = flow["tools"]
    dem = t["get_demand"](date="2001-01-02")
    dash = t["get_dashboard"](date="2001-01-02")
    record("demand for 2001-01-02", (dem["status"], [r["item"] for r in dem["data"] or []][:10]))
    record("dashboard top lists for 2001-01-02", (dash["data"]["top_demand"][:5], dash["data"]["latest_feedback"][:2]))


def test_qa_p3_it_n08_dismissed_record_never_shown(flow):
    """P3-IT-N08: a dismissed pending record is not pending and not a due (contract §8, ADR-018)."""
    assert len(flow["new_s"]) == 1, flow["new_s"]
    ((kid, r),) = flow["new_s"].items()
    assert r["customer"] == "Suresh" and r["amount_rupees"] == 300
    assert kid not in flow["p4"]
    assert flow["d4"].get("Suresh") == flow["d2"].get("Suresh")
