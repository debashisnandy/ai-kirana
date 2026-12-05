"""Register the deployed Agent Engine agent in a Gemini Enterprise app (execution-plan P9).

Usage (from agent/):

    python -m deploy.register_gemini_enterprise --project P --app-id galla-app \
        --reasoning-engine projects/P/locations/asia-south1/reasoningEngines/123 --dry-run

Calls the Discovery Engine API (``assistants/default_assistant/agents``) that Gemini Enterprise
uses for ADK agents. The API version and body follow the public docs at the time of writing;
verify both in P9 before the first real run (the dry run prints the exact request).

``build_request`` is pure and unit-tested offline. ``send`` and ``upsert`` take the HTTP client
and an access token from the caller, so tests never touch the network and no credential is
stored here.

Re-running is safe (QA D-101): ``upsert`` first lists the app's agents. An agent with the same
display name that already uses this reasoning engine is left alone; one that uses another
engine (the engine was replaced) is updated in place; otherwise a new agent is created.
"""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
from typing import Any, Sequence

import httpx

API_VERSION = "v1alpha"
_ENGINE_RE = re.compile(r"^projects/[a-z0-9-]+/locations/[a-z0-9-]+/reasoningEngines/\d+$")
_APP_RE = re.compile(r"^[a-z0-9][a-z0-9_-]{0,62}$")
_PROJECT_RE = re.compile(r"^[a-z][a-z0-9-]{4,28}[a-z0-9]$")

TOOL_DESCRIPTION = (
    "Use for questions about a shop's customer credit (khata) dues, credit records waiting for "
    "approval, items customers asked for, and customer feedback. Read-only."
)


def parse_args(argv: Sequence[str]) -> argparse.Namespace:
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("--project", required=True)
    p.add_argument("--location", default="global", help="Gemini Enterprise app location (global, us or eu)")
    p.add_argument("--app-id", required=True, help="Gemini Enterprise app (engine) id")
    p.add_argument("--reasoning-engine", required=True, help="resource name printed by deploy_agent_engine")
    p.add_argument("--display-name", default="Galla Assistant")
    p.add_argument("--dry-run", action="store_true", help="print the request, send nothing")
    return p.parse_args(argv)


def build_request(a: argparse.Namespace) -> tuple[str, dict[str, Any]]:
    """Return (url, json body). Raises ValueError listing every problem."""
    errors = []
    if not _PROJECT_RE.match(a.project):
        errors.append("--project: not a Google Cloud project id")
    if a.location not in ("global", "us", "eu"):
        errors.append("--location: global, us or eu")
    if not _APP_RE.match(a.app_id):
        errors.append("--app-id: not an app id")
    if not _ENGINE_RE.match(a.reasoning_engine):
        errors.append("--reasoning-engine: must be projects/<p>/locations/<l>/reasoningEngines/<id>")
    if errors:
        raise ValueError("; ".join(errors))
    host = "discoveryengine.googleapis.com" if a.location == "global" else f"{a.location}-discoveryengine.googleapis.com"
    url = (
        f"https://{host}/{API_VERSION}/projects/{a.project}/locations/{a.location}/collections/default_collection/"
        f"engines/{a.app_id}/assistants/default_assistant/agents"
    )
    body = {
        "displayName": a.display_name,
        "description": "Galla shop assistant: khata dues, pending credit, demand and feedback (read-only).",
        "adkAgentDefinition": {
            "toolSettings": {"toolDescription": TOOL_DESCRIPTION},
            "provisionedReasoningEngine": {"reasoningEngine": a.reasoning_engine},
        },
    }
    return url, body


def gcloud_token() -> str:  # pragma: no cover - needs gcloud (P9)
    return subprocess.run(["gcloud", "auth", "print-access-token"], check=True, capture_output=True, text=True).stdout.strip()


def _headers(token: str, project: str) -> dict[str, str]:
    return {"Authorization": f"Bearer {token}", "x-goog-user-project": project}


def _check(resp: httpx.Response, token: str, what: str) -> dict[str, Any]:
    """The JSON answer, or RuntimeError with the status (never the token)."""
    if resp.status_code >= 300:
        # The body may echo request headers: drop the token and any bearer value (D-82).
        text = re.sub(r"(?i)bearer\s+\S+", "Bearer [redacted]", resp.text[:300]).replace(token, "[redacted]")
        raise RuntimeError(f"{what} failed: HTTP {resp.status_code}: {text}")
    return resp.json() if resp.content else {}


def send(http: httpx.Client, url: str, body: dict[str, Any], token: str, project: str) -> dict[str, Any]:
    """POST the registration. Raises RuntimeError with the status (never the token) on failure."""
    return _check(http.post(url, json=body, headers=_headers(token, project)), token, "registration")


def _engine_of(agent: dict[str, Any]) -> str:
    return agent.get("adkAgentDefinition", {}).get("provisionedReasoningEngine", {}).get("reasoningEngine", "")


def upsert(http: httpx.Client, url: str, body: dict[str, Any], token: str, project: str) -> dict[str, Any]:
    """Create the agent, or reuse/update the one with the same display name (no duplicates).

    Returns the agent, with ``"galla_action"`` set to ``created``, ``updated`` or ``unchanged``.
    """
    agents: list[dict[str, Any]] = []
    page = ""
    for _ in range(50):  # pages of the agent list; 50 pages is far more than one app holds
        params = {"pageToken": page} if page else {}
        listing = _check(http.get(url, params=params, headers=_headers(token, project)), token, "listing agents")
        agents += listing.get("agents", [])
        page = listing.get("nextPageToken", "")
        if not page:
            break
    same = [a for a in agents if a.get("displayName") == body["displayName"]]
    if not same:
        return {**send(http, url, body, token, project), "galla_action": "created"}
    current = same[0]
    if len(same) > 1:
        print(f"warning: {len(same)} agents are named {body['displayName']!r}; updating {current.get('name')}", file=sys.stderr)
    if _engine_of(current) == _engine_of(body):
        return {**current, "galla_action": "unchanged"}
    name = current["name"]
    agent_url = url.split(f"/{API_VERSION}/", 1)[0] + f"/{API_VERSION}/{name}"
    resp = http.patch(
        agent_url,
        params={"updateMask": "displayName,description,adkAgentDefinition"},
        json=body,
        headers=_headers(token, project),
    )
    return {**_check(resp, token, "updating the agent"), "galla_action": "updated"}


def main(argv: Sequence[str] | None = None) -> int:
    args = parse_args(sys.argv[1:] if argv is None else argv)
    try:
        url, body = build_request(args)
    except ValueError as e:
        print(f"error: {e}", file=sys.stderr)
        return 2
    engine_project = args.reasoning_engine.split("/")[1]
    if engine_project != args.project:
        # Allowed (Q-27), but usually a mistake: the app's service agent needs access to that project.
        print(f"warning: the reasoning engine is in project {engine_project}, not {args.project}", file=sys.stderr)
    print(json.dumps({"url": url, "body": body}, indent=2))
    if not args.dry_run:  # pragma: no cover - needs cloud credentials
        with httpx.Client(timeout=30) as http:
            print(json.dumps(upsert(http, url, body, gcloud_token(), args.project), indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
