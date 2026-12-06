"""Deploy the Galla Assistant to Vertex AI Agent Engine (execution-plan P9).

Usage (from agent/):

    python -m deploy.deploy_agent_engine --project P --location asia-south1 \
        --staging-bucket gs://B --api-url https://api.galla-ai.in --dry-run

``build_plan`` is pure and unit-tested offline. ``apply`` imports the Vertex AI SDK lazily
(``deploy/requirements-deploy.txt``) and is only run with cloud credentials. The service
password is never passed on the command line or printed: Agent Engine reads it from Secret
Manager (``--password-secret``).
"""

from __future__ import annotations

import argparse
import json
import re
import sys
from dataclasses import asdict, dataclass, field
from typing import Any, Sequence

from galla_agent import config as cfgmod

_PROJECT_RE = re.compile(r"^[a-z][a-z0-9-]{4,28}[a-z0-9]$")
_LOCATION_RE = re.compile(r"^[a-z]+-[a-z]+\d+$")
_SECRET_RE = re.compile(r"^[A-Za-z0-9_-]{1,255}$")

#: Runtime requirements installed by Agent Engine; same pins as requirements.txt.
REQUIREMENTS = [
    "google-adk==2.16.0",
    "httpx==0.28.1",
    "tzdata==2026.6",
    "google-cloud-aiplatform[agent_engines,adk]==2.11.0",
]


@dataclass(frozen=True)
class Plan:
    """Everything the deployment needs, validated."""

    project: str
    location: str
    staging_bucket: str
    display_name: str
    requirements: list[str]
    extra_packages: list[str]
    env_vars: dict[str, Any] = field(default_factory=dict)


def parse_args(argv: Sequence[str]) -> argparse.Namespace:
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("--project", required=True)
    p.add_argument("--location", default="asia-south1")
    p.add_argument("--staging-bucket", required=True, help="gs://bucket for the Agent Engine package")
    p.add_argument("--api-url", required=True, help="Public HTTPS URL of the Galla gateway")
    # No defaults (execution-plan v3 P6): there is no default account; pass the backend's
    # AGENT_EMAIL and the shop id it may read (AGENT_SHOP_ID).
    p.add_argument("--email", required=True, help="the agent's service login (backend AGENT_EMAIL)")
    p.add_argument("--password-secret", default="galla-agent-password", help="Secret Manager secret id")
    p.add_argument("--shop-id", required=True, help="shop the agent answers for (backend AGENT_SHOP_ID)")
    p.add_argument("--model", default="gemini-3.5-flash")
    p.add_argument("--display-name", default="Galla Assistant")
    p.add_argument("--dry-run", action="store_true", help="print the plan, deploy nothing")
    return p.parse_args(argv)


def build_plan(a: argparse.Namespace) -> Plan:
    """Validate the arguments and build the deployment plan. Raises ValueError listing every problem."""
    errors = []
    if not _PROJECT_RE.match(a.project):
        errors.append("--project: not a Google Cloud project id")
    if not _LOCATION_RE.match(a.location):
        errors.append("--location: not a region such as asia-south1")
    if not re.match(r"^gs://[a-z0-9][a-z0-9._-]{1,220}[a-z0-9]$", a.staging_bucket):
        errors.append("--staging-bucket: must be gs://<bucket>")
    # Same rules as the agent's own config, so whatever is deployed can start (D-72). Messages
    # never include the value (an URL may carry credentials).
    if err := cfgmod.api_url_error(a.api_url.strip().rstrip("/"), require_https=True):
        errors.append(f"--api-url: {err}")
    if not _SECRET_RE.match(a.password_secret):
        errors.append("--password-secret: not a secret id")
    runtime = {
        "GALLA_API_URL": a.api_url.strip().rstrip("/"),
        "GALLA_API_EMAIL": a.email,
        "GALLA_SHOP_ID": a.shop_id,
        "GALLA_AGENT_MODEL": a.model,
    }
    try:
        cfgmod.load(
            {
                **runtime,
                "GALLA_API_URL": runtime["GALLA_API_URL"] if not errors else "https://placeholder",
                "GALLA_API_PASSWORD": "from-secret-manager",
            }
        )
    except cfgmod.ConfigError as e:
        flags = {
            "GALLA_API_URL": "--api-url",
            "GALLA_API_EMAIL": "--email",
            "GALLA_SHOP_ID": "--shop-id",
            "GALLA_AGENT_MODEL": "--model",
        }
        for part in str(e).split("; "):
            key = part.split(":", 1)[0]
            if key in flags and not any(x.startswith(flags[key]) for x in errors):
                errors.append(f"{flags[key]}: {part.split(':', 1)[1].strip()}")
    if errors:
        raise ValueError("; ".join(errors))
    env = {
        **runtime,
        "GOOGLE_GENAI_USE_VERTEXAI": "TRUE",
        # Secret reference, resolved by Agent Engine at runtime; the value never leaves Secret Manager.
        "GALLA_API_PASSWORD": {"secret": a.password_secret, "version": "latest"},
    }
    return Plan(
        project=a.project,
        location=a.location,
        staging_bucket=a.staging_bucket,
        display_name=a.display_name,
        requirements=list(REQUIREMENTS),
        extra_packages=["galla_agent"],
        env_vars=env,
    )


def apply(plan: Plan) -> str:  # pragma: no cover - needs cloud credentials (P9)
    """Create the Agent Engine resource and return its resource name."""
    import vertexai
    from vertexai import agent_engines

    from galla_agent.agent import build_agent

    # Built from the plan, never from this machine's environment: the object holds no password;
    # Agent Engine reads it from Secret Manager at runtime (D-73).
    cfg = cfgmod.load({k: v for k, v in plan.env_vars.items() if isinstance(v, str)} | {"GALLA_API_PASSWORD": "unused"})
    vertexai.init(project=plan.project, location=plan.location, staging_bucket=plan.staging_bucket)
    remote = agent_engines.create(
        agent_engine=agent_engines.AdkApp(agent=build_agent(cfg)),
        display_name=plan.display_name,
        requirements=plan.requirements,
        extra_packages=plan.extra_packages,
        env_vars=plan.env_vars,
    )
    return remote.resource_name


def main(argv: Sequence[str] | None = None) -> int:
    args = parse_args(sys.argv[1:] if argv is None else argv)
    try:
        plan = build_plan(args)
    except ValueError as e:
        print(f"error: {e}", file=sys.stderr)
        return 2
    print(json.dumps(asdict(plan), indent=2))
    if not args.dry_run:  # pragma: no cover - needs cloud credentials
        print(apply(plan))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
