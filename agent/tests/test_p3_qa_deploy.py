"""P3 QA — deploy scripts in dry-run (DEP): same validation as the agent's config, no secret in the plan
output or in the deployed object, register request and errors. No cloud call."""

from __future__ import annotations

import pathlib
import re

import httpx
import pytest

from deploy import deploy_agent_engine as D
from deploy import register_gemini_enterprise as R
from galla_agent import config as cfgmod
from galla_agent.agent import build_agent
from tests.qa_p3_support import reachable, record

AGENT = pathlib.Path(__file__).resolve().parent.parent
DEPLOY = [
    "--project",
    "galla-demo-123",
    "--staging-bucket",
    "gs://galla-staging",
    "--api-url",
    "https://api.run.app",
    "--email",
    "agent@example.test",
    "--shop-id",
    "shop-test",
    "--dry-run",
]
ENGINE = "projects/galla-demo-123/locations/asia-south1/reasoningEngines/42"
REG = ["--project", "galla-demo-123", "--app-id", "galla-app", "--reasoning-engine", ENGINE, "--dry-run"]


def with_arg(base, flag, value):
    args = list(base)
    if flag in args:
        args[args.index(flag) + 1] = value
    else:
        args[-1:-1] = [flag, value]
    return args


def pins(path):
    return {ln.strip() for ln in path.read_text().splitlines() if "==" in ln and not ln.strip().startswith("#")}


def test_qa_p3_dep_d01_env_vars_and_pins():
    """P3-DEP-D01: exact env var keys, password as a Secret Manager reference, pins equal requirements files."""
    plan = D.build_plan(D.parse_args(DEPLOY))
    assert set(plan.env_vars) == {
        "GALLA_API_URL",
        "GALLA_API_EMAIL",
        "GALLA_SHOP_ID",
        "GALLA_AGENT_MODEL",
        "GOOGLE_GENAI_USE_VERTEXAI",
        "GALLA_API_PASSWORD",
    }
    assert plan.env_vars["GALLA_API_PASSWORD"] == {"secret": "galla-agent-password", "version": "latest"}
    runtime = pins(AGENT / "requirements.txt")
    deploy = pins(AGENT / "deploy" / "requirements-deploy.txt")
    assert runtime <= set(D.REQUIREMENTS)
    assert deploy <= set(D.REQUIREMENTS)


def test_qa_p3_dep_n01_no_password_in_dry_run(monkeypatch, capsys):
    """P3-DEP-N01: a password in the deploying shell never reaches the dry-run output."""
    monkeypatch.setenv("GALLA_API_PASSWORD", "TopSecret-123")
    assert D.main(DEPLOY) == 0
    out = capsys.readouterr()
    assert "TopSecret-123" not in out.out + out.err


@pytest.mark.parametrize("url", ["https://user:pw@h", "https://h/graphql", "https://h?x=1", "https://", "https://h:abc"])
def test_qa_p3_dep_n02_api_url_same_rules_as_config(url, capsys):
    """P3-DEP-N02 [D-72]: --api-url must be https://host[:port]; nothing printed on error; credentials never echoed."""
    rc = D.main(with_arg(DEPLOY, "--api-url", url))
    out = capsys.readouterr()
    assert rc == 2 and "--api-url" in out.err and out.out == "", (rc, out.out[:200])
    assert "user:pw" not in out.out + out.err


@pytest.mark.parametrize("flag,value", [("--shop-id", "../x"), ("--model", "Bad Model"), ("--email", "")])
def test_qa_p3_dep_n03_other_values_validated(flag, value, capsys):
    """P3-DEP-N03 [D-72]: shop id, model and email are validated like config.load."""
    rc = D.main(with_arg(DEPLOY, flag, value))
    assert rc == 2 and flag in capsys.readouterr().err


@pytest.mark.parametrize(
    "flag,value",
    [
        ("--api-url", "https://api.run.app"),
        ("--api-url", "https://api.run.app:8443/"),
        ("--api-url", "https://u:pw@h"),
        ("--api-url", "https://h/graphql"),
        ("--shop-id", "../x"),
        ("--model", "Bad Model"),
        ("--email", ""),
    ],
)
def test_qa_p3_dep_n04_whatever_deploy_accepts_the_agent_can_load(flag, value):
    """P3-DEP-N04 [D-72]: any plan build_plan accepts passes config.load at runtime."""
    try:
        plan = D.build_plan(D.parse_args(with_arg(DEPLOY, flag, value)))
    except ValueError:
        return  # rejected at deploy time: fine
    env = {k: v for k, v in plan.env_vars.items() if isinstance(v, str)}
    cfgmod.load({**env, "GALLA_API_PASSWORD": "x"})


def test_qa_p3_dep_n05_deployed_object_carries_no_secret():
    """P3-DEP-N05 [D-73]: the object apply() deploys (agent.py:58) holds no password of the deploying machine."""
    env = {
        "GALLA_API_URL": "https://h",
        "GALLA_API_EMAIL": "e@x",
        "GALLA_API_PASSWORD": "TopSecret-123",
        "GALLA_SHOP_ID": "shop-1",
    }
    obj = build_agent(cfgmod.load(env))
    # Controls: the walker finds a password inside a Config, and finds nothing in an agent built with another one.
    assert reachable(cfgmod.load(env), "TopSecret-123")
    assert not reachable(build_agent(cfgmod.load({**env, "GALLA_API_PASSWORD": "other"})), "TopSecret-123")
    assert not reachable(obj, "TopSecret-123"), "the local password is reachable from the deployed agent object"


def test_qa_p3_dep_n06_all_problems_listed(capsys):
    """P3-DEP-N06: four bad flags at once are all named, in both scripts."""
    args = with_arg(
        with_arg(with_arg(with_arg(DEPLOY, "--project", "Bad"), "--location", "mumbai"), "--staging-bucket", "x"),
        "--api-url",
        "http://a",
    )
    assert D.main(args) == 2
    err = capsys.readouterr().err
    for f in ("--project", "--location", "--staging-bucket", "--api-url"):
        assert f in err
    args = with_arg(
        with_arg(with_arg(with_arg(REG, "--project", "Bad"), "--location", "asia"), "--app-id", "Bad App"),
        "--reasoning-engine",
        "x",
    )
    assert R.main(args) == 2
    err = capsys.readouterr().err
    for f in ("--project", "--location", "--app-id", "--reasoning-engine"):
        assert f in err


@pytest.mark.parametrize(
    "resp",
    [
        httpx.Response(401, text="denied"),
        httpx.Response(403, text="denied"),
        pytest.param(httpx.Response(500, text="echo: Authorization: Bearer secret-token"), id="echo-D-82"),
    ],
)
def test_qa_p3_dep_n07_send_errors_hide_token(resp):
    """P3-DEP-N07 [D-82 echo row]: failures raise with the status; the token never appears."""
    with httpx.Client(transport=httpx.MockTransport(lambda r: resp)) as h:
        with pytest.raises(RuntimeError) as e:
            R.send(h, "https://x/agents", {}, "secret-token", "galla-demo-123")
    assert str(resp.status_code) in str(e.value) and "secret-token" not in str(e.value)


def test_qa_p3_dep_n07_transport_error_and_non_json():
    """P3-DEP-N07: a transport error or a non-JSON 2xx raises without the token (type recorded)."""

    def down(r):
        raise httpx.ConnectError("connect failed")

    for handler in (down, lambda r: httpx.Response(200, text="<html>")):
        with httpx.Client(transport=httpx.MockTransport(handler)) as h:
            with pytest.raises(Exception) as e:  # noqa: B017 - type recorded
                R.send(h, "https://x/agents", {}, "secret-token", "galla-demo-123")
        assert "secret-token" not in str(e.value)
        record("send exception", type(e.value).__name__)


def test_qa_p3_dep_n08_dry_run_never_gets_a_token(monkeypatch, capsys):
    """P3-DEP-N08: the register dry run never calls gcloud and prints no credential."""

    def fail():
        raise AssertionError("gcloud called in dry run")

    monkeypatch.setattr(R, "gcloud_token", fail)
    assert R.main(REG) == 0
    out = capsys.readouterr().out
    assert "Authorization" not in out and "Bearer" not in out


@pytest.mark.parametrize(
    "loc,ok",
    [("us-central1", True), ("europe-west12", True), ("northamerica-northeast1", True), ("asia-south", False), ("US", False)],
)
def test_qa_p3_dep_n09_regions(loc, ok):
    """P3-DEP-N09: Agent Engine regions."""
    args = D.parse_args(with_arg(DEPLOY, "--location", loc))
    if ok:
        D.build_plan(args)
    else:
        with pytest.raises(ValueError):
            D.build_plan(args)


def test_qa_p3_dep_n09_register_location_case():
    """P3-DEP-N09: register location must be lower-case global/us/eu."""
    with pytest.raises(ValueError):
        R.build_request(R.parse_args(with_arg(REG, "--location", "US")))


def test_qa_p3_dep_n09_cross_project_engine_warns(capsys):
    """P3-DEP-N09 [D-87] (Q-27 decided): an engine from another project is accepted with a printed warning."""
    eng = "projects/other-proj-1/locations/asia-south1/reasoningEngines/7"
    assert R.main(with_arg(REG, "--reasoning-engine", eng)) == 0
    out = capsys.readouterr()
    assert re.search(r"warn", out.err + out.out, re.I), "no warning printed for a cross-project engine"
