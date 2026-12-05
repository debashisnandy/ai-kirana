"""Shared fixtures: an in-memory fake of the Galla GraphQL backend (no network).

``FakeBackend`` answers login and the five read-only queries from canned data, records every
request, and can be told to fail. Tests build a real ``GraphQLClient`` on top of it through
``httpx.MockTransport``.
"""

from __future__ import annotations

import json
import os
from typing import Any, Callable

import httpx
import pytest

from galla_agent.client import GraphQLClient
from galla_agent.config import Config

# galla_agent.agent builds root_agent from the environment at import (as `adk web` does).
for _k, _v in {
    "GALLA_API_URL": "http://galla.test",
    "GALLA_API_EMAIL": "owner@mondal.store",
    "GALLA_API_PASSWORD": "pw-for-tests",
    "GALLA_SHOP_ID": "shop-1",
}.items():
    os.environ.setdefault(_k, _v)

CFG = Config(api_url="http://galla.test", email="owner@mondal.store", password="pw-for-tests", shop_id="shop-1")

DATA: dict[str, Any] = {
    "customerDues": [
        {"customer": {"id": "cust-4", "name": "Ramesh"}, "totalDue": 450, "entryCount": 1, "lastEntryAt": "2026-12-04T16:18:23Z"}
    ],
    "needsReview": [
        {
            "id": "khata-sess-2-a",
            "customer": {"id": "cust-5", "name": "Suresh"},
            "type": "CREDIT",
            "amount": 300,
            "items": [{"name": "atta", "quantity": "5 kg"}],
            "dueHint": None,
            "excerpt": "सुरेश भाई, 300 रुपये खाते में लिख दिए।",
            "confidence": 0.9,
            "needsReview": True,
            "confirmed": False,
            "sessionId": "sess-2",
            "createdAt": "2026-12-04T10:00:00Z",
        }
    ],
    "demandBoard": [
        {"id": "d1", "itemName": "Horlicks", "count": 2, "status": "OPEN", "excerpt": "Horlicks স্টক শেষ", "confidence": 0.9}
    ],
    "feedbackBoard": [
        {
            "id": "f1",
            "category": "QUALITY",
            "sentiment": "NEGATIVE",
            "text": "Sugar not good",
            "excerpt": "এবারের চিনিটা ভালো না।",
            "confidence": 0.85,
        }
    ],
    "dashboard": {
        "totalKhataGivenToday": 450,
        "totalRecoveredToday": 0,
        "openDuesCount": 1,
        "needsReviewCount": 1,
        "improvementScore": 22.25,
        "topDemand": [{"itemName": "Horlicks", "count": 2}],
        "latestFeedback": [{"text": "Sugar not good", "sentiment": "NEGATIVE"}],
        "lastJob": {"state": "DONE"},
    },
}


class FakeBackend:
    """Callable for httpx.MockTransport. ``fail`` maps a root field to a response factory."""

    def __init__(self) -> None:
        self.requests: list[dict[str, Any]] = []
        self.logins = 0
        self.token_n = 0
        self.valid_tokens: set[str] = set()
        self.expires_at = "2099-01-01T00:00:00Z"
        self.data = json.loads(json.dumps(DATA))
        self.fail: dict[str, Callable[[], httpx.Response]] = {}
        self.timezone = "Asia/Kolkata"

    def __call__(self, request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content)
        self.requests.append({"body": body, "auth": request.headers.get("Authorization"), "path": request.url.path})
        q = body["query"]
        if q.lstrip().startswith("mutation Login"):
            if "login" in self.fail:
                return self.fail["login"]()
            self.logins += 1
            self.token_n += 1
            tok = f"tok-{self.token_n}"
            self.valid_tokens.add(tok)
            shop = {"id": "shop-1", "name": "Mondal Store", "preferredLanguage": "bn-IN", "timezone": self.timezone}
            return httpx.Response(200, json={"data": {"login": {"token": tok, "expiresAt": self.expires_at, "shop": shop}}})
        auth = request.headers.get("Authorization", "")
        if auth.removeprefix("Bearer ") not in self.valid_tokens:
            return httpx.Response(
                200, json={"errors": [{"message": "unauthenticated", "extensions": {"code": "UNAUTHENTICATED"}}]}
            )
        for field in self.data:
            if f" {field}(" in q:
                if field in self.fail:
                    return self.fail[field]()
                return httpx.Response(200, json={"data": {field: self.data[field]}})
        return httpx.Response(200, json={"errors": [{"message": "unknown field", "extensions": {"code": "BAD_USER_INPUT"}}]})

    def queries(self) -> list[dict[str, Any]]:
        """Recorded non-login requests."""
        return [r for r in self.requests if not r["body"]["query"].lstrip().startswith("mutation Login")]


@pytest.fixture
def backend() -> FakeBackend:
    return FakeBackend()


@pytest.fixture
def client(backend: FakeBackend) -> GraphQLClient:
    return GraphQLClient(CFG, transport=httpx.MockTransport(backend))
