"""Deploy scripts in dry-run mode: argument validation and request shape (no cloud)."""

import json

import httpx
import pytest

from deploy import deploy_agent_engine as D
from deploy import register_gemini_enterprise as R

DEPLOY = [
    "--project",
    "galla-demo-123",
    "--staging-bucket",
    "gs://galla-staging",
    "--api-url",
    "https://api.run.app/",
    "--dry-run",
]
ENGINE = "projects/galla-demo-123/locations/asia-south1/reasoningEngines/42"
REG = ["--project", "galla-demo-123", "--app-id", "galla-app", "--reasoning-engine", ENGINE, "--dry-run"]


def test_deploy_plan_uses_secret_reference(capsys):
    assert D.main(DEPLOY) == 0
    plan = json.loads(capsys.readouterr().out)
    assert plan["env_vars"]["GALLA_API_PASSWORD"] == {"secret": "galla-agent-password", "version": "latest"}
    assert plan["env_vars"]["GALLA_API_URL"] == "https://api.run.app"
    assert "google-adk==2.16.0" in plan["requirements"] and plan["extra_packages"] == ["galla_agent"]


@pytest.mark.parametrize(
    "flag,value",
    [("--project", "Bad Project"), ("--staging-bucket", "galla-staging"), ("--api-url", "http://api"), ("--location", "mumbai")],
)
def test_deploy_rejects_bad_args(flag, value, capsys):
    args = list(DEPLOY)
    if flag in args:
        args[args.index(flag) + 1] = value
    else:
        args += [flag, value]
    assert D.main(args) == 2
    assert flag in capsys.readouterr().err


def test_register_request(capsys):
    assert R.main(REG) == 0
    out = json.loads(capsys.readouterr().out)
    assert out["url"] == (
        "https://discoveryengine.googleapis.com/v1alpha/projects/galla-demo-123/locations/global/collections/"
        "default_collection/engines/galla-app/assistants/default_assistant/agents"
    )
    assert out["body"]["adkAgentDefinition"]["provisionedReasoningEngine"]["reasoningEngine"] == ENGINE


def test_register_regional_host():
    url, _ = R.build_request(R.parse_args([*REG, "--location", "eu"]))
    assert url.startswith("https://eu-discoveryengine.googleapis.com/")


@pytest.mark.parametrize(
    "flag,value", [("--reasoning-engine", "engine-42"), ("--app-id", "Galla App"), ("--location", "asia-south1")]
)
def test_register_rejects_bad_args(flag, value, capsys):
    args = list(REG)
    if flag in args:
        args[args.index(flag) + 1] = value
    else:
        args += [flag, value]
    assert R.main(args) == 2


def test_register_send_success_and_failure():
    seen = {}

    def ok(req):
        seen["auth"] = req.headers["Authorization"]
        seen["project"] = req.headers["x-goog-user-project"]
        return httpx.Response(200, json={"name": "agents/1"})

    with httpx.Client(transport=httpx.MockTransport(ok)) as h:
        assert R.send(h, "https://x/agents", {}, "tok", "galla-demo-123") == {"name": "agents/1"}
    assert seen == {"auth": "Bearer tok", "project": "galla-demo-123"}
    with httpx.Client(transport=httpx.MockTransport(lambda r: httpx.Response(403, text="denied"))) as h:
        with pytest.raises(RuntimeError) as e:
            R.send(h, "https://x/agents", {}, "secret-token", "galla-demo-123")
    assert "403" in str(e.value) and "secret-token" not in str(e.value)
