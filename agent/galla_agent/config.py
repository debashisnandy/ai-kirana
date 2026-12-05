"""Configuration of the Galla Assistant agent.

The environment is read in one place only: ``load(env)``. Everything else receives a ``Config``
(execution-plan §2.1), so tests pass a plain dict and never touch ``os.environ``.
"""

from __future__ import annotations

import re
from dataclasses import dataclass, field
from typing import Mapping
from urllib.parse import urlsplit

#: Default reasoning model (ADR-003). Overridden by GALLA_AGENT_MODEL.
DEFAULT_MODEL = "gemini-3.5-flash"
#: Seconds to wait for one backend call. The agent answers a person in chat: fail fast.
DEFAULT_TIMEOUT = 10.0

_MODEL_RE = re.compile(r"^[a-z0-9][a-z0-9._-]{0,127}$")
_SHOP_RE = re.compile(r"^[A-Za-z0-9_-]{1,64}$")


class ConfigError(ValueError):
    """The environment is incomplete or invalid. The message lists every problem and never
    contains a secret value."""


@dataclass(frozen=True)
class Config:
    """Settings of one agent deployment (one shop for the prototype)."""

    api_url: str
    email: str
    password: str = field(repr=False)  # never printed
    shop_id: str
    model: str = DEFAULT_MODEL
    timeout: float = DEFAULT_TIMEOUT


def api_url_error(url: str, require_https: bool = False) -> str | None:
    """Why ``url`` is not a valid backend base URL (scheme://host[:port], nothing else), or None.
    Never includes the value: it may carry credentials. Shared with the deploy script (D-72)."""
    # "?", "#" and "@" never belong in a base URL, even empty (D-81).
    if any(c in url for c in "?#@") or any(c.isspace() for c in url):
        return "must be scheme://host[:port] only (no path, query or credentials)"
    try:
        parts = urlsplit(url)
        port = parts.port  # raises ValueError for a non-numeric or out-of-range port (D-71)
    except ValueError:
        return "not a valid URL (check the host and port)"
    schemes = ("https",) if require_https else ("http", "https")
    if parts.scheme.lower() not in schemes or not parts.hostname:
        return "must be an https URL with a host" if require_https else "must be an http(s) URL with a host"
    if port == 0:
        return "port must be 1-65535"
    if parts.path not in ("", "/"):
        return "must be scheme://host[:port] only (no path, query or credentials)"
    return None


def load(env: Mapping[str, str]) -> Config:
    """Build a Config from environment-like key/values.

    Required: GALLA_API_URL, GALLA_API_EMAIL, GALLA_API_PASSWORD, GALLA_SHOP_ID.
    Optional: GALLA_AGENT_MODEL, GALLA_API_TIMEOUT (seconds).
    All problems are reported together.
    """

    def get(key: str) -> str:
        v = env.get(key)
        return v.strip() if isinstance(v, str) else ""

    errors: list[str] = []
    api_url = get("GALLA_API_URL").rstrip("/")
    if err := api_url_error(api_url):
        errors.append(f"GALLA_API_URL: {err}")

    email, password, shop_id = get("GALLA_API_EMAIL"), get("GALLA_API_PASSWORD"), get("GALLA_SHOP_ID")
    if not email:
        errors.append("GALLA_API_EMAIL: required (the agent's service login)")
    if not password:
        errors.append("GALLA_API_PASSWORD: required (Secret Manager in the cloud)")
    if not _SHOP_RE.match(shop_id):
        errors.append("GALLA_SHOP_ID: required; letters, digits, '-' or '_'")

    model = get("GALLA_AGENT_MODEL") or DEFAULT_MODEL
    if not _MODEL_RE.match(model):
        errors.append("GALLA_AGENT_MODEL: not a model id")

    timeout = DEFAULT_TIMEOUT
    if raw := get("GALLA_API_TIMEOUT"):
        try:
            timeout = float(raw)
        except ValueError:
            timeout = -1.0
        if not 0 < timeout <= 60:
            errors.append("GALLA_API_TIMEOUT: seconds between 0 and 60")

    if errors:
        raise ConfigError("; ".join(errors))
    return Config(api_url=api_url, email=email, password=password, shop_id=shop_id, model=model, timeout=timeout)
