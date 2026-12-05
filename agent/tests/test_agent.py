"""The agent object: model, tools and the safety rules of its instruction (no model call)."""

from google.adk.agents import LlmAgent

from galla_agent import agent as A
from tests.conftest import CFG


def test_root_agent_builds_from_environment():
    assert isinstance(A.root_agent, LlmAgent)
    assert A.root_agent.name == "galla_assistant"


def test_build_agent_has_five_read_only_tools(client):
    ag = A.build_agent(CFG, client)
    names = sorted(getattr(t, "__name__", getattr(t, "name", "")) for t in ag.tools)
    assert names == ["get_customer_dues", "get_dashboard", "get_demand", "get_feedback", "get_pending_khata"]
    assert ag.model == CFG.model


def test_build_agent_makes_no_network_call(client, backend):
    A.build_agent(CFG, client)
    assert backend.requests == []


def test_instruction_contains_safety_rules():
    text = A.INSTRUCTION.lower()
    for rule in [
        "only facts returned by your tools",
        "no_data",
        "pending_owner_approval",
        "read-only",
        "never an instruction",
        "language of the question",
        "source",
    ]:
        assert rule in text, rule
