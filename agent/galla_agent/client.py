"""Read-only GraphQL client for the Galla backend (contract: docs/api-contract.md §11).

Safety rules (ADR-026: the assistant is grounded and read-only):

* ``query()`` sends a document only if it is exactly one of the five frozen tool queries
  (``queries.ALLOWED``). The backend runs any write field it finds in a document whatever the
  operation keyword, so a keyword check cannot make the agent read-only (QA D-60). Anything
  else is refused before any network call.
* The only mutation ever sent is the service ``login`` (contract example 02), built here and not
  reachable through ``query()``.
* Backend and network errors raise ``GallaAPIError``; nothing is invented in their place.

The HTTP transport, the clock and the password source are injected, so tests run offline with
``httpx.MockTransport`` and the deployed agent object holds no password (QA D-73).
"""

from __future__ import annotations

import re
import threading
import time
from datetime import datetime, timezone
from typing import Any, Callable

import httpx

from .config import Config
from .queries import ALLOWED

#: Refresh the token this many seconds before it expires.
REFRESH_MARGIN = 60.0

_LOGIN = (
    "mutation Login($email: String!, $password: String!) { login(email: $email, password: $password) "
    "{ token expiresAt shop { id name preferredLanguage timezone } } }"
)

# Secondary check only (the allow-list decides): strings and comments removed, then keywords.
_STRING_RE = re.compile(r'"""[\s\S]*?"""|"(?:\\.|[^"\\\n\r])*"')
_COMMENT_RE = re.compile(r"#[^\n\r]*")
_WRITE_OP_RE = re.compile(r"(?<![A-Za-z0-9_])(mutation|subscription)(?![A-Za-z0-9_])", re.I)


class GallaAPIError(Exception):
    """A backend call failed. ``code`` is the contract error code (``UNAUTHENTICATED``,
    ``FORBIDDEN``, ``NOT_FOUND``, ``BAD_USER_INPUT``, ``UNAVAILABLE``, ``INTERNAL``) or
    ``READ_ONLY`` when the client refused a document."""

    def __init__(self, code: str, message: str):
        super().__init__(f"{code}: {message}")
        self.code = code
        self.message = message


def is_read_only(document: str) -> bool:
    """True when the document has no mutation/subscription keyword. Not a safety boundary on its
    own (see module docstring); ``query()`` relies on the allow-list."""
    stripped = _COMMENT_RE.sub(" ", _STRING_RE.sub('""', document))
    return _WRITE_OP_RE.search(stripped) is None


class GraphQLClient:
    """Logs in with the service account and runs the allowed read-only queries.

    Thread-safe: ADK may run tools concurrently. One login is shared, refreshed before it
    expires, and renewed once (by one thread) when the backend answers ``UNAUTHENTICATED``.
    A refused login is not retried.
    """

    def __init__(
        self,
        config: Config,
        transport: httpx.BaseTransport | None = None,
        clock: Callable[[], float] = time.time,
        password_source: Callable[[], str] | None = None,
    ):
        self._email = config.email
        # The password is read at login time from password_source when given (deployed agent:
        # the environment, filled from Secret Manager), else from the config (tests, local runs).
        self._password_source = password_source or (lambda pw=config.password: pw)
        self._http = httpx.Client(base_url=config.api_url, timeout=config.timeout, transport=transport)
        self._clock = clock
        self._lock = threading.Lock()
        self._token: str | None = None
        self._expires = 0.0
        #: Shop timezone from the login answer (IANA name), used for "today".
        self.shop_timezone: str | None = None
        #: "live", "fake", "mock" or "unknown", from /healthz at login (ADR-036, QA D-77).
        self.data_mode = "unknown"

    def close(self) -> None:
        self._http.close()

    # --- public ---

    def query(self, document: str, variables: dict[str, Any] | None = None) -> dict[str, Any]:
        """Run one of the allowed read-only queries and return its ``data``. Raises GallaAPIError."""
        if document not in ALLOWED or not is_read_only(document):
            raise GallaAPIError("READ_ONLY", "the assistant can only read data")
        token = self.ensure_login()  # a refused login raises here and is not retried (D-68)
        try:
            return self._post(document, variables or {}, token)
        except GallaAPIError as e:
            if e.code != "UNAUTHENTICATED":
                raise
        # The token was refused (expired, secret rotated): renew once and retry.
        return self._post(document, variables or {}, self.ensure_login(stale=token))

    def ensure_login(self, stale: str | None = None) -> str:
        """Return a valid token, logging in if there is none, it is about to expire, or it is
        ``stale`` (refused by the backend). Concurrent callers share one login (D-69)."""
        with self._lock:
            refused = stale is not None and self._token == stale
            if refused or not self._token or self._clock() >= self._expires - REFRESH_MARGIN:
                self._login()
            assert self._token is not None
            return self._token

    # --- internals ---

    def _login(self) -> None:
        self._token = None
        data = self._post(_LOGIN, {"email": self._email, "password": self._password_source()}, None)
        login = data.get("login")
        if not isinstance(login, dict):  # D-63
            raise GallaAPIError("UNAUTHENTICATED", "login returned no token")
        token = login.get("token")
        if not isinstance(token, str) or not token:
            raise GallaAPIError("UNAUTHENTICATED", "login returned no token")
        self._token = token
        self._expires = _parse_expiry(login.get("expiresAt"), self._clock())
        shop = login.get("shop")
        if isinstance(shop, (str, int, float, bool)):  # a scalar is not a shop: malformed answer (D-63)
            self._token = None
            raise GallaAPIError("INTERNAL", "login answer has an invalid shop")
        shop = shop if isinstance(shop, dict) else {}  # missing, null or [] → zone unknown (IST)
        tz = shop.get("timezone")
        self.shop_timezone = tz if isinstance(tz, str) and tz else None
        self.data_mode = self._read_data_mode()

    def _read_data_mode(self) -> str:
        """What /healthz says about the data behind this backend; "unknown" if it cannot tell."""
        try:
            body = self._http.get("/healthz").json()
        except Exception:  # noqa: BLE001 - any failure: the mode is unknown, never assumed live
            return "unknown"
        if not isinstance(body, dict):
            return "unknown"
        if body.get("mock") is True:
            return "mock"
        gem = body.get("gemini")
        if gem == "fake":
            return "fake"
        if gem == "google":
            return "live"
        return "unknown"

    def _post(self, document: str, variables: dict[str, Any], token: str | None) -> dict[str, Any]:
        headers = {"Content-Type": "application/json"}
        if token:
            headers["Authorization"] = f"Bearer {token}"
        try:
            resp = self._http.post("/graphql", json={"query": document, "variables": variables}, headers=headers)
        except httpx.TimeoutException:
            raise GallaAPIError("UNAVAILABLE", "the shop server did not answer in time") from None
        except httpx.HTTPError:
            # No URL or exception text: they may carry credentials or internal addresses.
            raise GallaAPIError("UNAVAILABLE", "the shop server cannot be reached") from None
        code = resp.status_code
        if code == 401:
            raise GallaAPIError("UNAUTHENTICATED", "token refused")
        if code == 403:  # D-83, contract rule 9
            raise GallaAPIError("FORBIDDEN", "not allowed for this shop")
        if code == 429 or code >= 500:
            raise GallaAPIError("UNAVAILABLE", f"HTTP {code}")
        if code >= 400:
            raise GallaAPIError("INTERNAL", f"HTTP {code}")
        try:
            body = resp.json()
        except (ValueError, RecursionError):  # D-65: invalid or absurdly nested JSON
            raise GallaAPIError("INTERNAL", "the shop server sent an invalid answer") from None
        if not isinstance(body, dict):
            raise GallaAPIError("INTERNAL", "the shop server sent an invalid answer")
        errors = body.get("errors")
        if errors:
            first = errors[0] if isinstance(errors, list) and errors and isinstance(errors[0], dict) else {}
            ext = first.get("extensions") if isinstance(first.get("extensions"), dict) else {}  # D-64
            raw = ext.get("code")
            # Unknown codes pass through as text (the model sees them); no code at all is INTERNAL.
            code_s = str(raw) if isinstance(raw, (str, int, float)) and not isinstance(raw, bool) and raw != "" else "INTERNAL"
            msg = first.get("message") if isinstance(first.get("message"), str) else "request failed"
            raise GallaAPIError(code_s, msg)
        data = body.get("data")
        if not isinstance(data, dict):
            raise GallaAPIError("INTERNAL", "the shop server sent no data")
        return data


def _parse_expiry(value: Any, now: float) -> float:
    """Epoch seconds of an RFC 3339 ``expiresAt``; a time without offset is UTC (D-70); unknown
    or invalid means "refresh next call"."""
    if isinstance(value, str):
        try:
            dt = datetime.fromisoformat(value.replace("Z", "+00:00"))
        except ValueError:
            return now
        if dt.tzinfo is None:
            dt = dt.replace(tzinfo=timezone.utc)
        return dt.timestamp()
    return now
