"""GraphQLClient: read-only guard, login and refresh, error mapping (no network)."""

import httpx
import pytest

from galla_agent.client import GallaAPIError, GraphQLClient, is_read_only
from galla_agent.queries import ALLOWED, Q_DUES
from tests.conftest import CFG

Q = Q_DUES


def test_only_allow_listed_documents_are_sent(client, backend):
    """D-60: a read-looking document that is not one of the five frozen queries is refused, as is
    a write field hidden behind the query keyword (the backend would run it)."""
    for doc in (
        "query Dues($shopId: ID!) { customerDues(shopId: $shopId) { totalDue } }",
        'query X { confirmKhataEntry(id: "k") { id } }',
        Q_DUES + " ",
    ):
        with pytest.raises(GallaAPIError) as e:
            client.query(doc)
        assert e.value.code == "READ_ONLY"
    assert backend.requests == []
    assert len(ALLOWED) == 5 and all(is_read_only(d) for d in ALLOWED)


@pytest.mark.parametrize(
    "doc",
    [
        'mutation { confirmExtraction(id: "k", kind: KHATA) { id } }',
        "  MUTATION_X: query { a }  mutation M { x }",
        "query A { a } mutation B { b }",
        "# comment\nmutation { x }",
        "subscription { jobs { id } }",
        'query { a } # "\nmutation { x }',
    ],
)
def test_write_operations_refused(doc, client, backend):
    with pytest.raises(GallaAPIError) as e:
        client.query(doc)
    assert e.value.code == "READ_ONLY"
    assert backend.requests == []  # refused before any network call, not even login


@pytest.mark.parametrize(
    "doc",
    [
        Q,
        '{ demandBoard(shopId: "shop-1", period: DAILY, date: "mutation") { id } }',
        'query { feedbackBoard(note: """a mutation here""") { id } }',
        "query { mutationCount }",
    ],
)
def test_read_queries_allowed(doc):
    assert is_read_only(doc)


def test_login_once_and_token_reused(client, backend):
    client.query(Q, {"shopId": "shop-1"})
    client.query(Q, {"shopId": "shop-1"})
    assert backend.logins == 1
    assert [r["auth"] for r in backend.queries()] == ["Bearer tok-1", "Bearer tok-1"]
    login = backend.requests[0]["body"]
    assert login["variables"] == {"email": CFG.email, "password": CFG.password}
    assert client.shop_timezone == "Asia/Kolkata"


def test_refresh_before_expiry():
    backend_now = {"t": 1_000_000.0}
    from tests.conftest import FakeBackend

    b = FakeBackend()
    b.expires_at = "1970-01-12T13:48:20Z"  # 1_000_100 s: inside the 60 s margin after 50 s
    c = GraphQLClient(CFG, transport=httpx.MockTransport(b), clock=lambda: backend_now["t"])
    c.query(Q)
    assert b.logins == 1
    backend_now["t"] += 50
    c.query(Q)
    assert b.logins == 2


def test_unauthenticated_relogin_once(client, backend):
    client.query(Q)
    backend.valid_tokens.clear()  # secret rotated: old token refused
    assert "customerDues" in client.query(Q)
    assert backend.logins == 2


def test_unauthenticated_twice_raises(client, backend):
    client.query(Q)
    backend.valid_tokens.clear()
    real = backend.__call__

    def refuse_new(req):
        resp = real(req)
        backend.valid_tokens.clear()
        return resp

    t = GraphQLClient(CFG, transport=httpx.MockTransport(refuse_new))
    with pytest.raises(GallaAPIError) as e:
        t.query(Q)
    assert e.value.code == "UNAUTHENTICATED"


def test_login_failure():
    from tests.conftest import FakeBackend

    b = FakeBackend()
    b.fail["login"] = lambda: httpx.Response(
        200, json={"errors": [{"message": "invalid credentials", "extensions": {"code": "UNAUTHENTICATED"}}]}
    )
    c = GraphQLClient(CFG, transport=httpx.MockTransport(b))
    with pytest.raises(GallaAPIError) as e:
        c.query(Q)
    assert e.value.code == "UNAUTHENTICATED"
    assert "pw-for-tests" not in str(e.value)


@pytest.mark.parametrize(
    "resp,code",
    [
        (lambda: httpx.Response(500, text="boom"), "UNAVAILABLE"),
        (lambda: httpx.Response(503), "UNAVAILABLE"),
        (lambda: httpx.Response(404), "INTERNAL"),
        (lambda: httpx.Response(401), "UNAUTHENTICATED"),
        (lambda: httpx.Response(200, text="<html>"), "INTERNAL"),
        (lambda: httpx.Response(200, json=[1, 2]), "INTERNAL"),
        (lambda: httpx.Response(200, json={"data": None}), "INTERNAL"),
        (lambda: httpx.Response(200, json={"errors": [{"message": "no", "extensions": {"code": "FORBIDDEN"}}]}), "FORBIDDEN"),
        (lambda: httpx.Response(200, json={"errors": ["weird"]}), "INTERNAL"),
    ],
)
def test_error_mapping(resp, code, client, backend):
    backend.fail["customerDues"] = resp
    with pytest.raises(GallaAPIError) as e:
        client.query(Q)
    assert e.value.code == code


def test_network_errors_do_not_leak_url():
    def down(req):
        raise httpx.ConnectError("connect to http://secret-internal:8080 failed")

    c = GraphQLClient(CFG, transport=httpx.MockTransport(down))
    with pytest.raises(GallaAPIError) as e:
        c.query(Q)
    assert e.value.code == "UNAVAILABLE" and "secret-internal" not in str(e.value)

    def slow(req):
        raise httpx.ReadTimeout("timeout")

    c = GraphQLClient(CFG, transport=httpx.MockTransport(slow))
    with pytest.raises(GallaAPIError) as e:
        c.query(Q)
    assert e.value.code == "UNAVAILABLE"


def test_invalid_expiry_means_refresh_every_call(backend):
    backend.expires_at = "not-a-date"
    c = GraphQLClient(CFG, transport=httpx.MockTransport(backend))
    c.query(Q)
    c.query(Q)
    assert backend.logins == 2
    c.close()
