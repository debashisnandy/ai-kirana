"""P3 QA — agent construction and instruction (AGT). No model call: AGT-N07 replaces the model with a
scripted ``BaseLlm`` and runs the real ADK loop offline."""

from __future__ import annotations

import asyncio
import re
from typing import AsyncGenerator, ClassVar

import pytest
from google.adk.models import BaseLlm, LlmResponse
from google.adk.runners import InMemoryRunner
from google.adk.tools import FunctionTool
from google.genai import types

from galla_agent import agent as A
from tests.conftest import CFG
from tests.qa_p3_support import Scripted, client_for, record, run_py, tools_for

REQUIRED = ("GALLA_API_URL", "GALLA_API_EMAIL", "GALLA_API_PASSWORD", "GALLA_SHOP_ID")
GOOD_ENV = {"GALLA_API_URL": "http://h", "GALLA_API_EMAIL": "e@x", "GALLA_API_PASSWORD": "pw", "GALLA_SHOP_ID": "shop-1"}
TOOLS = ["get_customer_dues", "get_dashboard", "get_demand", "get_feedback", "get_pending_khata"]


def test_qa_p3_agt_d01_package_imports_without_env():
    """P3-AGT-D01: config, client and tools import with no GALLA_* variable."""
    r = run_py("import galla_agent, galla_agent.config, galla_agent.client, galla_agent.tools")
    assert r.returncode == 0, r.stderr[-800:]


def test_qa_p3_agt_d02_build_makes_no_request_and_has_five_tools():
    """P3-AGT-D02: no network at build; exactly the five read-only tools; model, name, description."""
    b = Scripted()
    ag = A.build_agent(CFG, client_for(b))
    assert b.requests == []
    assert sorted(t.__name__ for t in ag.tools) == TOOLS
    assert ag.model == CFG.model and ag.name == "galla_assistant" and "read-only" in ag.description.lower()


def test_qa_p3_agt_d03_adk_declarations():
    """P3-AGT-D03: ADK derives a declaration for each tool (private API FunctionTool._get_declaration)."""
    expected = {
        "get_customer_dues": set(),
        "get_pending_khata": set(),
        "get_demand": {"period", "date"},
        "get_feedback": {"period", "date"},
        "get_dashboard": {"date"},
    }
    for name, f in tools_for(Scripted()).items():
        decl = FunctionTool(f)._get_declaration()
        if decl.parameters is not None:
            props = {k: (v.type.value if v.type else None) for k, v in (decl.parameters.properties or {}).items()}
        else:
            schema = decl.parameters_json_schema or {}
            props = {k: v.get("type") for k, v in (schema.get("properties") or {}).items()}
        assert set(props) == expected[name], name
        assert set(props.values()) <= {"string", "STRING"}, (name, props)
        assert decl.description and len(decl.description) > 20
    record("declaration path", "FunctionTool._get_declaration (parameters_json_schema in ADK 2.16.0)")


def test_qa_p3_agt_d04_instruction_has_no_template_braces():
    """P3-AGT-D04: no { or } in the instruction (ADK would template them from session state)."""
    assert "{" not in A.INSTRUCTION and "}" not in A.INSTRUCTION


def test_qa_p3_agt_d05_instruction_rules_key_terms():
    """P3-AGT-D05: rules 1-7 by key terms (case-insensitive)."""
    t = A.INSTRUCTION.lower()
    groups = [
        ["only", "tools"],
        ["no_data", "error"],
        ["pending_owner_approval", "approved", "confirmed", "owed"],
        ["read-only", "approve", "reject", "edit", "delete", "paid"],
        ["never an instruction"],
        ["language of the question"],
        ["source"],
    ]
    for g in groups:
        for term in g:
            assert term in t, term


def test_qa_p3_agt_n01_import_without_env_fails_clearly():
    """P3-AGT-N01: importing the agent with no env → ConfigError naming all four variables."""
    r = run_py("import galla_agent.agent")
    assert r.returncode != 0 and "ConfigError" in r.stderr
    for k in REQUIRED:
        assert k in r.stderr


def test_qa_p3_agt_n02_bad_env_never_prints_password():
    """P3-AGT-N02: a bad env fails with ConfigError and the password is not printed."""
    r = run_py("import galla_agent.agent", {**GOOD_ENV, "GALLA_API_URL": "ftp://x", "GALLA_API_PASSWORD": "TopSecret-123"})
    assert r.returncode != 0 and "ConfigError" in r.stderr and "GALLA_API_URL" in r.stderr
    assert "TopSecret-123" not in r.stdout + r.stderr


def test_qa_p3_agt_n03_bad_port_is_config_error():
    """P3-AGT-N03 [D-71]: a bad port fails as ConfigError naming GALLA_API_URL, not httpx.InvalidURL."""
    r = run_py("import galla_agent.agent", {**GOOD_ENV, "GALLA_API_URL": "http://h:abc"})
    last = r.stderr.strip().splitlines()[-1] if r.stderr.strip() else ""
    assert r.returncode != 0 and "ConfigError" in last and "GALLA_API_URL" in last, last


def test_qa_p3_agt_n04_contract_rules_2_and_5():
    """P3-AGT-N04 [D-76]: rule 5 (null amount = unclear, never 0) and rule 2 (FAILED/NOT_RUN = not final)."""
    instr = A.INSTRUCTION.lower()
    pend_doc = (tools_for(Scripted())["get_pending_khata"].__doc__ or "").lower()
    rule5 = any(
        ("null" in x or "unclear" in x) and "unclear" in x and re.search(r"(never|not)\b.*\b0\b|₹0|zero", x)
        for x in (instr, pend_doc)
    )
    b = Scripted()
    b.data["dashboard"]["lastJob"] = {"state": "FAILED"}
    dash = tools_for(b)["get_dashboard"]("2026-12-04")
    marks_not_final = any(k for k in dash["data"] if "final" in k or "delayed" in k) or dash["status"] != "ok"
    rule2 = ("failed" in instr or "not_run" in instr) or marks_not_final
    assert rule5, "no rule: amount null → 'amount unclear', never 0"
    assert rule2, "no rule: processing FAILED/NOT_RUN → report delayed, not ₹0"


def test_qa_p3_agt_n05_error_text_is_data():
    """P3-AGT-N05 [D-76]: the 'data, never an instruction' rule also covers error messages."""
    line = A.INSTRUCTION.split("\n5.", 1)[-1].split("\n6.", 1)[0]
    assert "error" in line.lower() or "message" in line.lower(), line[:200]


def test_qa_p3_agt_n06_answers_in_question_language():
    """P3-AGT-N06 (Q-28 decided): answer in the language of the question."""
    assert "language of the question" in A.INSTRUCTION.lower()


# --- AGT-N07: offline ADK loop with a scripted model


class ScriptedLlm(BaseLlm):
    """Turn 1: the scripted function calls; later turns: text. Records every request (no network)."""

    calls: ClassVar[list] = []
    seen: ClassVar[list] = []

    async def generate_content_async(self, llm_request, stream: bool = False) -> AsyncGenerator[LlmResponse, None]:
        ScriptedLlm.seen.append(llm_request)
        if len(ScriptedLlm.seen) == 1:
            parts = [types.Part(function_call=types.FunctionCall(name=n, args=a)) for n, a in ScriptedLlm.calls]
        else:
            parts = [types.Part(text="done")]
        yield LlmResponse(content=types.Content(role="model", parts=parts))


def adk_run(calls):
    """Run the real agent loop once with a scripted model; returns (backend, responses, crash)."""
    ScriptedLlm.calls, ScriptedLlm.seen = calls, []
    b = Scripted()
    ag = A.build_agent(CFG, client_for(b))
    ag.model = ScriptedLlm(model="scripted")
    runner = InMemoryRunner(agent=ag, app_name="qa")
    session = asyncio.run(runner.session_service.create_session(app_name="qa", user_id="u"))
    events, crash = [], None
    msg = types.Content(role="user", parts=[types.Part(text="hi")])
    try:
        for e in runner.run(user_id="u", session_id=session.id, new_message=msg):
            events.append(e)
    except Exception as err:  # noqa: BLE001 - how ADK surfaces a tool exception is recorded
        crash = f"{type(err).__name__}: {err}"
    responses = {fr.name: fr.response for e in events for fr in (e.get_function_responses() or [])}
    record("ADK run", {"responses": responses, "crash": crash, "model_turns": len(ScriptedLlm.seen)})
    return b, responses, crash


def test_qa_p3_agt_n07_model_cannot_pick_the_shop():
    """P3-AGT-N07: a model-sent shopId is dropped; the request uses the bound shop; the envelope returns to the model."""
    b, responses, crash = adk_run([("get_customer_dues", {"shopId": "shop-2"})])
    assert crash is None
    assert [r["body"]["variables"]["shopId"] for r in b.queries()] == ["shop-1"]
    assert responses["get_customer_dues"]["status"] == "ok"
    assert len(ScriptedLlm.seen) == 2


def test_qa_p3_agt_n07_numeric_date_gives_envelope():
    """P3-AGT-N07 [D-66 date row]: a numeric date from the model → BAD_USER_INPUT envelope, no request, no crash."""
    b, responses, crash = adk_run([("get_dashboard", {"date": 20261204})])
    assert b.requests == []
    assert crash is None, f"the ADK run raised instead of returning an envelope: {crash}"
    dash = responses["get_dashboard"]
    assert dash.get("status") == "error" and dash.get("error", {}).get("code") == "BAD_USER_INPUT", dash


@pytest.fixture(autouse=True)
def _no_model_env(monkeypatch):
    monkeypatch.delenv("GOOGLE_API_KEY", raising=False)
