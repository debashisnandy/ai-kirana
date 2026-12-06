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
    "--email",
    "agent@example.test",
    "--shop-id",
    "shop-test",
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


# --- upsert: re-running the registration never creates a duplicate (QA D-101) ---

_URL = "https://discoveryengine.googleapis.com/v1alpha/projects/p/locations/global/collections/default_collection/engines/app/assistants/default_assistant/agents"
_ENGINE = "projects/galla-demo-123/locations/asia-south1/reasoningEngines/1"


def _body(engine=_ENGINE):
    return {"displayName": "Galla Assistant", "adkAgentDefinition": {"provisionedReasoningEngine": {"reasoningEngine": engine}}}


_AGENT_NAME = "projects/p/locations/global/collections/default_collection/engines/app/assistants/default_assistant/agents/7"


def _agent(engine, name=_AGENT_NAME):
    return {"name": name, **_body(engine)}


def _run_upsert(existing, pages=None):
    calls = []

    def handler(req):
        calls.append((req.method, str(req.url)))
        if req.method == "GET":
            if pages:
                token = req.url.params.get("pageToken", "")
                return httpx.Response(200, json=pages[token])
            return httpx.Response(200, json={"agents": existing})
        if req.method == "POST":
            return httpx.Response(200, json={"name": "agents/new"})
        return httpx.Response(200, json={"name": "agents/7"})

    with httpx.Client(transport=httpx.MockTransport(handler)) as h:
        return R.upsert(h, _URL, _body(), "tok", "galla-demo-123"), calls


def test_upsert_creates_when_absent():
    out, calls = _run_upsert([{"name": "agents/x", "displayName": "Other"}])
    assert out["galla_action"] == "created"
    assert [m for m, _ in calls] == ["GET", "POST"]


def test_upsert_same_engine_is_unchanged():
    out, calls = _run_upsert([_agent(_ENGINE)])
    assert out["galla_action"] == "unchanged"
    assert [m for m, _ in calls] == ["GET"]


def test_upsert_new_engine_patches_existing_agent():
    out, calls = _run_upsert([_agent("projects/galla-demo-123/locations/asia-south1/reasoningEngines/0")])
    assert out["galla_action"] == "updated"
    method, url = calls[-1]
    assert method == "PATCH"
    assert url.startswith("https://discoveryengine.googleapis.com/v1alpha/projects/p/locations/global/") and "/agents/7?" in url
    assert "updateMask=" in url


def test_upsert_reads_every_page():
    pages = {"": {"agents": [], "nextPageToken": "n2"}, "n2": {"agents": [_agent(_ENGINE)]}}
    out, calls = _run_upsert(None, pages)
    assert out["galla_action"] == "unchanged"
    assert [m for m, _ in calls] == ["GET", "GET"]


def test_upsert_list_error_hides_token():
    with httpx.Client(transport=httpx.MockTransport(lambda r: httpx.Response(500, text="Bearer secret-token boom"))) as h:
        with pytest.raises(RuntimeError) as e:
            R.upsert(h, _URL, _body(), "secret-token", "galla-demo-123")
    assert "500" in str(e.value) and "secret-token" not in str(e.value)


def test_email_and_shop_have_no_default(capsys):
    """v3 P6: there is no default account, so the agent login and shop must be passed."""
    for flag in ("--email", "--shop-id"):
        i = DEPLOY.index(flag)
        try:
            D.parse_args(DEPLOY[:i] + DEPLOY[i + 2 :])
        except SystemExit as e:
            assert e.code == 2
        else:
            raise AssertionError(f"{flag} has a default")
