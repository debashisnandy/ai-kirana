"""Harness smoke test (P1): the test container has the pinned agent dependencies.

The agent itself is built in P3. This test only proves that the container used by the
Lane C test suite can import the libraries the agent will use, at the pinned versions.
"""

from importlib.metadata import version


def test_pinned_dependencies_are_installed():
    # Pins live in requirements.txt; a mismatch means the image is stale.
    assert version("google-adk") == "2.16.0"
    assert version("httpx") == "0.28.1"


def test_adk_agent_class_is_importable():
    # P3 builds the agent on LlmAgent; fail early if the ADK API moved.
    from google.adk.agents import LlmAgent

    assert LlmAgent is not None
