"""P3 QA — contract parity (CT) with backend/internal/contract/examples.

Needs the examples folder mounted, e.g. ``-v "$PWD/backend/internal/contract/examples:/contract:ro"
-e QA_CONTRACT_DIR=/contract`` (qa/p3/harness_test.sh, group G2). Skipped otherwise."""

from __future__ import annotations

import json
import os
import pathlib

import httpx
import pytest

from galla_agent import client as C
from galla_agent import tools as T
from tests.qa_p3_support import Scripted, tools_for

DIR = os.environ.get("QA_CONTRACT_DIR")
pytestmark = pytest.mark.skipif(not DIR, reason="QA_CONTRACT_DIR not set (mount backend/internal/contract/examples)")


def ex(n: str) -> dict:
    return json.loads(next(pathlib.Path(DIR or ".").glob(f"{n}-*.json")).read_text(encoding="utf-8"))


def test_qa_p3_ct_d01_tool_queries_equal_contract():
    """P3-CT-D01: the five tool documents equal the frozen examples byte for byte."""
    for n, q in (("05", T.Q_PENDING), ("08", T.Q_DUES), ("10", T.Q_DEMAND), ("11", T.Q_FEEDBACK), ("12", T.Q_DASHBOARD)):
        assert ex(n)["request"]["query"] == q, n


def test_qa_p3_ct_d02_login_only_adds_timezone():
    """P3-CT-D02: the login document is contract 02 plus 'timezone' in the shop selection."""
    assert C._LOGIN == ex("02")["request"]["query"].replace("preferredLanguage }", "preferredLanguage timezone }")


def test_qa_p3_ct_d03_agent_calls_are_read_only_consumers():
    """P3-CT-D03: every example the agent sends is readOnly and lists the agent; 02 is the only write."""
    for n in ("05", "08", "10", "11", "12"):
        e = ex(n)
        assert e["readOnly"] is True and "agent" in e["consumers"], n
    assert ex("02")["readOnly"] is False and "agent" in ex("02")["consumers"]


def test_qa_p3_ct_d04_example_responses_through_tools():
    """P3-CT-D04: example responses come out of the tools with their values."""
    b = Scripted()
    for n, field in (
        ("05", "needsReview"),
        ("08", "customerDues"),
        ("10", "demandBoard"),
        ("11", "feedbackBoard"),
        ("12", "dashboard"),
    ):
        b.fields[field] = httpx.Response(200, json=ex(n)["response"])
    t = tools_for(b)
    p = t["get_pending_khata"]()["data"][0]
    assert (p["customer"], p["amount_rupees"], p["status"], p["due_hint"]) == (
        "Ramesh",
        450,
        "PENDING_OWNER_APPROVAL",
        "month end",
    )
    assert p["evidence"].startswith("রমেশদা")
    assert t["get_customer_dues"]()["data"] == [
        {"customer": "Ramesh", "due_rupees": 450, "approved_entries": 1, "last_entry_at": "2026-12-04T16:18:23Z"}
    ]
    d = t["get_demand"]()["data"][0]
    assert (d["item"], d["times_asked"], d["status"]) == ("Horlicks", 1, "OPEN")
    f = t["get_feedback"]()["data"][0]
    assert (f["category"], f["sentiment"]) == ("QUALITY", "NEGATIVE")
    s = t["get_dashboard"]("2026-12-04")["data"]
    assert (
        s["khata_given_rupees"],
        s["recovered_rupees"],
        s["customers_with_open_dues"],
        s["records_waiting_for_review"],
        s["improvement_score"],
        s["processing_state"],
    ) == (450, 0, 1, 0, 22.25, "DONE")


def test_qa_p3_ct_n01_no_khata_ledger_tool_in_p3():
    """P3-CT-N01 (Q-23 decided): contract 09 allows the agent, but P3 ships no khataLedger tool."""
    assert "agent" in ex("09")["consumers"]
    b = Scripted()
    for f in tools_for(b).values():
        f()
    assert not [r for r in b.queries() if "khataLedger" in r["body"]["query"]]
