"""Tools: right query and variables, envelope, pending labelling, input checks, no invented data."""

from datetime import datetime, timezone

import httpx
import pytest

from galla_agent import tools as T
from galla_agent.tools import make_tools

# 2026-12-04 20:00 UTC is 2026-12-05 01:30 in India.
NOW = datetime(2026, 12, 4, 20, 0, tzinfo=timezone.utc)


@pytest.fixture
def tools(client):
    return {f.__name__: f for f in make_tools(client, "shop-1", now=lambda: NOW)}


def last(backend):
    return backend.queries()[-1]["body"]


def test_five_tools_with_docs(tools):
    assert sorted(tools) == ["get_customer_dues", "get_dashboard", "get_demand", "get_feedback", "get_pending_khata"]
    for f in tools.values():
        assert f.__doc__ and len(f.__doc__) > 40


def test_queries_are_contract_queries(tools, backend):
    cases = [
        ("get_customer_dues", {}, T.Q_DUES, {"shopId": "shop-1"}),
        ("get_pending_khata", {}, T.Q_PENDING, {"shopId": "shop-1"}),
        (
            "get_demand",
            {"period": "weekly", "date": "2026-12-01"},
            T.Q_DEMAND,
            {"shopId": "shop-1", "period": "WEEKLY", "date": "2026-12-01"},
        ),
        ("get_feedback", {}, T.Q_FEEDBACK, {"shopId": "shop-1", "period": "DAILY", "date": "2026-12-05"}),
        ("get_dashboard", {"date": " 2026-12-04 "}, T.Q_DASHBOARD, {"shopId": "shop-1", "date": "2026-12-04"}),
    ]
    for name, kwargs, query, variables in cases:
        out = tools[name](**kwargs)
        assert out["status"] == "ok", (name, out)
        assert last(backend) == {"query": query, "variables": variables}
        assert "shop=shop-1" in out["source"]


def test_default_date_is_shop_today(tools, backend):
    assert tools["get_dashboard"]()["data"]["date"] == "2026-12-05"
    backend.timezone = "UTC"
    # the client learned the timezone at login; a new client sees UTC
    from galla_agent.client import GraphQLClient
    from tests.conftest import CFG

    c = GraphQLClient(CFG, transport=httpx.MockTransport(backend))
    c.query(T.Q_DUES, {"shopId": "shop-1"})
    utc_tools = {f.__name__: f for f in make_tools(c, "shop-1", now=lambda: NOW)}
    assert utc_tools["get_dashboard"]()["data"]["date"] == "2026-12-04"


def test_unknown_timezone_falls_back_to_ist():
    assert T.shop_tz("Mars/Base") is T.IST and T.shop_tz(None) is T.IST


def test_pending_records_are_labelled_and_approved_excluded(tools, backend):
    approved = dict(backend.data["needsReview"][0], id="k-approved", confirmed=True)
    backend.data["needsReview"].append(approved)
    out = tools["get_pending_khata"]()
    assert [r["id"] for r in out["data"]] == ["khata-sess-2-a"]
    r = out["data"][0]
    assert r["status"] == "PENDING_OWNER_APPROVAL" and r["amount_rupees"] == 300 and r["customer"] == "Suresh"
    assert r["evidence"].startswith("सुरेश")


def test_dues_shape(tools):
    out = tools["get_customer_dues"]()
    assert out["data"] == [
        {"customer": "Ramesh", "due_rupees": 450, "approved_entries": 1, "last_entry_at": "2026-12-04T16:18:23Z"}
    ]


def test_empty_answers_are_no_data(tools, backend):
    backend.data["customerDues"] = []
    backend.data["needsReview"] = []
    backend.data["dashboard"] = None
    for name in ("get_customer_dues", "get_pending_khata", "get_dashboard"):
        out = tools[name]()
        assert out["status"] == "no_data" and not out["data"], name


@pytest.mark.parametrize(
    "name,kwargs",
    [
        ("get_demand", {"period": "YEARLY"}),
        ("get_demand", {"date": "04-12-2026"}),
        ("get_feedback", {"date": "2026-02-30"}),
        ("get_feedback", {"period": "DAILY; mutation"}),
        ("get_dashboard", {"date": "yesterday"}),
        ("get_dashboard", {"date": "2026-12-04T00:00"}),
    ],
)
def test_bad_input_rejected_without_backend_call(name, kwargs, tools, backend):
    out = tools[name](**kwargs)
    assert out["status"] == "error" and out["data"] is None and out["error"]["code"] == "BAD_USER_INPUT"
    assert backend.requests == []


@pytest.mark.parametrize("name", ["get_customer_dues", "get_pending_khata", "get_demand", "get_feedback", "get_dashboard"])
def test_backend_error_gives_error_not_data(name, tools, backend):
    field = {
        "get_customer_dues": "customerDues",
        "get_pending_khata": "needsReview",
        "get_demand": "demandBoard",
        "get_feedback": "feedbackBoard",
        "get_dashboard": "dashboard",
    }[name]
    backend.fail[field] = lambda: httpx.Response(503)
    out = tools[name]()
    assert out == {
        "status": "error",
        "data": None,
        "error": {"code": "UNAVAILABLE", "message": "HTTP 503"},
        "source": out["source"],
    }


def test_malformed_rows_are_skipped_not_invented(tools, backend):
    backend.data["demandBoard"] = [None, "x", {"itemName": "Maggi", "count": 1}]
    out = tools["get_demand"]()
    assert out["data"] == [{"item": "Maggi", "times_asked": 1, "status": None, "evidence": None}]
    backend.data["dashboard"] = {"lastJob": None}
    assert tools["get_dashboard"]()["data"]["processing_state"] == "NOT_RUN"
