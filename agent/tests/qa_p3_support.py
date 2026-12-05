"""P3 QA helpers (no test functions): a scripted Galla backend for httpx.MockTransport, tool builders,
a reachability walker for secrets, and a clean-environment subprocess runner. Offline only."""

from __future__ import annotations

import gc
import json
import os
import subprocess
import sys
import threading
import types
from datetime import datetime, timezone
from typing import Any, Callable

import httpx

from galla_agent import tools as T
from galla_agent.client import GraphQLClient
from galla_agent.config import Config
from tests.conftest import CFG, DATA

#: 2026-12-04 20:00 UTC = 2026-12-05 01:30 IST.
NOW = datetime(2026, 12, 4, 20, 0, tzinfo=timezone.utc)
FIELDS = ("customerDues", "needsReview", "demandBoard", "feedbackBoard", "dashboard")
TOOL_FIELD = {
    "get_customer_dues": "customerDues",
    "get_pending_khata": "needsReview",
    "get_demand": "demandBoard",
    "get_feedback": "feedbackBoard",
    "get_dashboard": "dashboard",
}
#: The five frozen tool documents with valid variables.
TOOL_QUERIES = [
    (T.Q_DUES, {"shopId": "shop-1"}),
    (T.Q_PENDING, {"shopId": "shop-1"}),
    (T.Q_DEMAND, {"shopId": "shop-1", "period": "DAILY", "date": "2026-12-04"}),
    (T.Q_FEEDBACK, {"shopId": "shop-1", "period": "DAILY", "date": "2026-12-04"}),
    (T.Q_DASHBOARD, {"shopId": "shop-1", "date": "2026-12-04"}),
]
#: Root fields of the backend that write (backend/cmd/server/main.go rootFields + schema Mutation).
WRITE_FIELDS = {
    "login": '(email: "e", password: "p") { token }',
    "registerDevice": '(shopId: "shop-1", label: "x") { id }',
    "createUploadSession": '(deviceId: "d")',
    "markKhataPaid": '(khataEntryId: "k") { id }',
    "confirmExtraction": '(id: "k", kind: KHATA)',
    "dismissExtraction": '(id: "k", kind: KHATA)',
    "updateKhataEntry": '(id: "k", amount: 1) { id }',
    "setDemandStatus": '(id: "d", status: FULFILLED) { id }',
    "triggerProcessing": '(shopId: "shop-1", date: "2026-12-04") { state }',
    "sendChatMessage": '(shopId: "shop-1", message: "hi") { id }',
    "updateShopSettings": '(shopId: "shop-1", input: {timezone: "UTC"}) { id }',
    "deleteSession": '(id: "s")',
}


class Seq(list):
    """A scripted sequence: one item per request; the last item repeats."""


def gql_error(code: str | None, message: str | None = "x") -> httpx.Response:
    err: dict[str, Any] = {"message": message, "extensions": {"code": code}}
    return httpx.Response(200, json={"errors": [err]})


class Scripted:
    """Callable for httpx.MockTransport.

    * ``login``: None (default answer), a dict (``data.login`` value), an ``httpx.Response``, an exception,
      or a callable(self, request) returning any of those. A ``Seq`` is consumed one item per request.
    * ``fields[field]``: same forms, for the root field; default answers come from ``conftest.DATA``.
    * ``gate``: optional callable(self, request) run before answering a query (barriers).
    Every request is recorded as ``{"body", "auth", "path", "headers", "timeout"}``.
    """

    def __init__(self, tz: Any = "Asia/Kolkata", expires: str = "2099-01-01T00:00:00Z", login: Any = None):
        self.tz = tz
        self.expires = expires
        self.login = login
        self.fields: dict[str, Any] = {}
        self.data = json.loads(json.dumps(DATA))
        self.requests: list[dict[str, Any]] = []
        self.logins = 0
        self.valid: set[str] | None = None  # None: every token is accepted
        self.gate: Callable[[Scripted, httpx.Request], None] | None = None
        self.lock = threading.Lock()

    # -- helpers
    @staticmethod
    def _resolve(spec: Any, self_: Scripted, req: httpx.Request) -> Any:
        if isinstance(spec, Seq):
            spec = spec.pop(0) if len(spec) > 1 else spec[0]
        if callable(spec) and not isinstance(spec, httpx.Response):
            spec = spec(self_, req)
        if isinstance(spec, BaseException):
            raise spec
        if isinstance(spec, httpx.Response):  # a fresh copy, so one scripted answer can be served many times
            spec = httpx.Response(spec.status_code, headers=spec.headers, content=spec.content)
        return spec

    def queries(self) -> list[dict[str, Any]]:
        return [r for r in self.requests if not r["body"]["query"].lstrip().startswith("mutation Login")]

    def logins_sent(self) -> list[dict[str, Any]]:
        return [r for r in self.requests if r["body"]["query"].lstrip().startswith("mutation Login")]

    def __call__(self, request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content)
        with self.lock:
            self.requests.append(
                {
                    "body": body,
                    "auth": request.headers.get("Authorization"),
                    "path": request.url.path,
                    "headers": dict(request.headers),
                    "timeout": request.extensions.get("timeout"),
                }
            )
        q = body["query"]
        if q.lstrip().startswith("mutation Login"):
            with self.lock:
                self.logins += 1
                n = self.logins
            spec = self._resolve(self.login, self, request) if self.login is not None else None
            if isinstance(spec, httpx.Response):
                return spec
            if spec is None:
                spec = {"token": f"tok-{n}", "expiresAt": self.expires, "shop": {"id": "shop-1", "timezone": self.tz}}
            if isinstance(spec, dict) and "token" in spec and self.valid is not None and isinstance(spec["token"], str):
                with self.lock:
                    self.valid.add(spec["token"])
            return httpx.Response(200, json={"data": {"login": spec}})
        if self.gate:
            self.gate(self, request)
        auth = (request.headers.get("Authorization") or "").removeprefix("Bearer ")
        if self.valid is not None and auth not in self.valid:
            return gql_error("UNAUTHENTICATED", "unauthenticated")
        for field in FIELDS:
            if f" {field}(" in q:
                if field in self.fields:
                    spec = self._resolve(self.fields[field], self, request)
                    if isinstance(spec, httpx.Response):
                        return spec
                    return httpx.Response(200, json={"data": {field: spec}})
                return httpx.Response(200, json={"data": {field: self.data[field]}})
        return gql_error("BAD_USER_INPUT", "unknown field")


def client_for(backend: Scripted, cfg: Config = CFG, clock: Callable[[], float] | None = None) -> GraphQLClient:
    kw: dict[str, Any] = {"transport": httpx.MockTransport(backend)}
    if clock is not None:
        kw["clock"] = clock
    return GraphQLClient(cfg, **kw)


def tools_for(
    backend: Scripted,
    now: Callable[[], datetime] | datetime | None = NOW,
    cfg: Config = CFG,
    shop: str = "shop-1",
    client: GraphQLClient | None = None,
) -> dict[str, Callable[..., dict]]:
    c = client or client_for(backend, cfg)
    clock = (lambda: now) if isinstance(now, datetime) else now
    return {f.__name__: f for f in T.make_tools(c, shop, now=clock)}


def reachable(obj: Any, needle: str, depth: int = 15) -> bool:
    """True if a str equal to ``needle`` is reachable from ``obj`` through gc referents (breadth first).
    Functions are followed through their closure and defaults only, and modules/code are not entered, so
    module globals (and string constants of test code) cannot give a false positive."""
    seen = {id(obj)}
    frontier = [obj]
    for _ in range(depth):
        nxt = []
        for o in frontier:
            if isinstance(o, str):
                if o == needle:
                    return True
                continue
            if isinstance(o, (type, types.ModuleType, types.CodeType)):
                continue
            if isinstance(o, types.FunctionType):  # its own state only, not the module globals
                refs = [*(c.cell_contents for c in (o.__closure__ or ()) if c.cell_contents is not None)]
                refs += [o.__defaults__, o.__kwdefaults__]
            else:
                refs = gc.get_referents(o)
            for r in refs:
                if id(r) not in seen:
                    seen.add(id(r))
                    nxt.append(r)
        frontier = nxt
    return any(isinstance(o, str) and o == needle for o in frontier)


def run_py(code: str, env: dict[str, str] | None = None) -> subprocess.CompletedProcess:
    """Run Python in a clean environment (only PATH, PYTHONPATH and ``env``); offline."""
    agent_dir = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    full = {"PATH": os.environ.get("PATH", "/usr/bin:/bin"), "PYTHONPATH": agent_dir, "PYTHONDONTWRITEBYTECODE": "1"}
    full.update(env or {})
    return subprocess.run([sys.executable, "-c", code], env=full, capture_output=True, text=True, timeout=120)


def record(label: str, value: Any) -> None:
    """Record-only output (shown with ``pytest -rP`` / ``-s``); never fails."""
    print(f"[record] {label}: {value!r}"[:2000])
