"""P3 QA — login and token (CLI), backend error shapes (ERR) and secrets (SEC). Offline: MockTransport,
injected clock, barriers with timeouts as watchdogs only. Only the five frozen tool documents are sent,
so the cases keep working after the D-60 allow-list fix."""

from __future__ import annotations

import logging
import threading
import time

import httpx
import pytest

from galla_agent import tools as T
from galla_agent.client import GallaAPIError, _parse_expiry
from galla_agent.config import Config
from tests.conftest import CFG
from tests.qa_p3_support import Scripted, Seq, client_for, gql_error, tools_for

QV = {"shopId": "shop-1"}
LOGIN_02 = (
    "mutation Login($email: String!, $password: String!) { login(email: $email, password: $password) "
    "{ token expiresAt shop { id name preferredLanguage timezone } } }"
)
SECRET_CFG = Config(api_url="http://galla.test", email="owner@mondal.store", password="TopSecret-123", shop_id="shop-1")


def iso(t: float) -> str:
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(t))


# ---------------------------------------------------------------- CLI


def test_qa_p3_cli_d01_login_request_and_bearer():
    """P3-CLI-D01: login = contract 02 + timezone, no Authorization; queries carry the bearer token."""
    b = Scripted()
    client_for(b).query(T.Q_DUES, QV)
    login, q = b.requests
    assert login["body"] == {"query": LOGIN_02, "variables": {"email": CFG.email, "password": CFG.password}}
    assert login["auth"] is None
    assert q["auth"] == "Bearer tok-1" and q["path"] == "/graphql"
    assert q["headers"]["content-type"] == "application/json"


def test_qa_p3_cli_d02_refresh_boundary_is_60s_before_expiry():
    """P3-CLI-D02: refresh at now >= expiresAt - 60 s (T-61 none, T-60 refresh, T-59 none)."""
    T0 = 2_000_000_000.0
    now = {"t": T0 - 61}
    b = Scripted(
        login=Seq(
            [
                {"token": "tok-1", "expiresAt": iso(T0), "shop": {}},
                {"token": "tok-2", "expiresAt": iso(T0 + 3600), "shop": {}},
            ]
        )
    )
    c = client_for(b, clock=lambda: now["t"])
    seen = []
    for t in (T0 - 61, T0 - 60, T0 - 59):
        now["t"] = t
        c.query(T.Q_DUES, QV)
        seen.append(b.logins)
    assert seen == [1, 2, 2]
    # P3-CLI-D03: after the refresh only the new token is used.
    assert [r["auth"] for r in b.queries()] == ["Bearer tok-1", "Bearer tok-2", "Bearer tok-2"]


@pytest.mark.parametrize(
    "shop,expected", [({"timezone": "Asia/Kolkata"}, "Asia/Kolkata"), ({}, None), ({"timezone": None}, None)]
)
def test_qa_p3_cli_d04_shop_timezone_from_login(shop, expected):
    """P3-CLI-D04: the shop time zone is learnt from the login answer."""
    b = Scripted(login={"token": "t", "expiresAt": "2099-01-01T00:00:00Z", "shop": shop})
    c = client_for(b)
    c.query(T.Q_DUES, QV)
    assert c.shop_timezone == expected


def test_qa_p3_cli_d05_configured_timeout_on_every_request():
    """P3-CLI-D05: the configured timeout applies to login and queries."""
    b = Scripted()
    client_for(b, Config(api_url="http://galla.test", email="e", password="p", shop_id="shop-1", timeout=3.0)).query(T.Q_DUES, QV)
    for r in b.requests:
        assert r["timeout"] == {"connect": 3.0, "read": 3.0, "write": 3.0, "pool": 3.0}


@pytest.mark.parametrize(
    "login",
    [{"token": ""}, {"token": None}, {"token": 123}, {"expiresAt": "2099-01-01T00:00:00Z"}, None],
    ids=["empty", "null", "number", "missing", "login-null"],
)
def test_qa_p3_cli_n01_login_without_token(login):
    """P3-CLI-N01: no usable token → UNAUTHENTICATED, no query sent, never an empty bearer."""
    b = Scripted(login=(lambda s, r: httpx.Response(200, json={"data": {"login": None}})) if login is None else login)
    with pytest.raises(GallaAPIError) as e:
        client_for(b).query(T.Q_DUES, QV)
    assert e.value.code == "UNAUTHENTICATED" and "no token" in e.value.message
    assert b.queries() == []
    assert all(r["auth"] in (None,) for r in b.requests)


@pytest.mark.parametrize(
    "login",
    [
        pytest.param(lambda s, r: httpx.Response(200, json={"data": {"login": "abc"}}), id="login-str-D-63"),
        pytest.param({"token": "t", "expiresAt": "2099-01-01T00:00:00Z", "shop": "x"}, id="shop-str-D-63"),
    ],
)
def test_qa_p3_cli_n02_malformed_login_gives_error_envelope(login):
    """P3-CLI-N02 [D-63]: a malformed login answer gives an error envelope, never an exception."""
    out = tools_for(Scripted(login=login))["get_customer_dues"]()
    assert out["status"] == "error" and out["data"] is None
    assert out["error"]["code"] in ("INTERNAL", "UNAUTHENTICATED")


def test_qa_p3_cli_n02_login_list_and_shop_list():
    """P3-CLI-N02: login [] → UNAUTHENTICATED; shop [] → ok with the IST fallback (zone None)."""
    out = tools_for(Scripted(login=lambda s, r: httpx.Response(200, json={"data": {"login": []}})))["get_customer_dues"]()
    assert out["status"] == "error" and out["error"]["code"] == "UNAUTHENTICATED"
    b = Scripted(login={"token": "t", "expiresAt": "2099-01-01T00:00:00Z", "shop": []})
    c = client_for(b)
    out = tools_for(b, client=c)["get_customer_dues"]()
    assert out["status"] == "ok" and c.shop_timezone is None


def test_qa_p3_cli_n03_wrong_password_not_retried():
    """P3-CLI-N03 [D-68]: a refused login is permanent: exactly one login request per tool call."""
    b = Scripted(login=lambda s, r: gql_error("UNAUTHENTICATED", "invalid credentials"))
    out = tools_for(b, cfg=SECRET_CFG)["get_customer_dues"]()
    assert out["status"] == "error" and out["error"]["code"] == "UNAUTHENTICATED" and out["data"] is None
    assert "TopSecret-123" not in str(out)
    assert b.logins == 1, f"login requests: {b.logins}"


@pytest.mark.parametrize("refusal", [httpx.Response(401), gql_error("UNAUTHENTICATED")], ids=["http-401", "graphql-code"])
def test_qa_p3_cli_n04_n05_unauthenticated_relogin_once(refusal):
    """P3-CLI-N04/N05: 401 or GraphQL UNAUTHENTICATED → one re-login, one retry; twice → UNAUTHENTICATED."""
    b = Scripted()
    b.fields["customerDues"] = Seq([refusal, [{"totalDue": 1}]])
    assert "customerDues" in client_for(b).query(T.Q_DUES, QV)
    kinds = ["L" if r in b.logins_sent() else "Q" for r in b.requests]
    assert kinds == ["L", "Q", "L", "Q"]
    b2 = Scripted()
    b2.fields["customerDues"] = refusal
    with pytest.raises(GallaAPIError) as e:
        client_for(b2).query(T.Q_DUES, QV)
    assert e.value.code == "UNAUTHENTICATED" and len(b2.requests) == 4


@pytest.mark.parametrize(
    "resp,code",
    [
        (gql_error("FORBIDDEN"), "FORBIDDEN"),
        (gql_error("NOT_FOUND"), "NOT_FOUND"),
        (gql_error("BAD_USER_INPUT"), "BAD_USER_INPUT"),
        (gql_error("UNAVAILABLE"), "UNAVAILABLE"),
        (gql_error("INTERNAL"), "INTERNAL"),
        (httpx.Response(500), "UNAVAILABLE"),
    ],
)
def test_qa_p3_cli_n06_other_errors_not_retried(resp, code):
    """P3-CLI-N06: no re-login and no retry for any other error."""
    b = Scripted()
    b.fields["customerDues"] = resp
    with pytest.raises(GallaAPIError) as e:
        client_for(b).query(T.Q_DUES, QV)
    assert e.value.code == code
    assert b.logins == 1 and len(b.queries()) == 1


@pytest.mark.parametrize("offset", [-3600, 30], ids=["expired-by-skew", "inside-margin"])
def test_qa_p3_cli_n07_clock_skew_no_loop(offset):
    """P3-CLI-N07: an expiry already inside the margin → one login per call, no loop, calls succeed."""
    T0 = 2_000_000_000.0
    b = Scripted(expires=iso(T0 + offset))
    c = client_for(b, clock=lambda: T0)
    for i in range(3):
        c.query(T.Q_DUES, QV)
        assert b.logins == i + 1
    assert len(b.requests) == 6


@pytest.mark.parametrize(
    "value,expected",
    [
        ("2026-12-11T16:18:23Z", 1797005903.0),
        ("2026-12-11T16:18:23+00:00", 1797005903.0),
        ("2026-12-11T21:48:23+05:30", 1797005903.0),
        ("2026-12-11T16:18:23.123456789Z", 1797005903.123456),
        pytest.param("2026-12-11T16:18:23", 1797005903.0, id="naive-D-70"),
        (1797005903, 42.0),
        (None, 42.0),
        ("", 42.0),
    ],
)
def test_qa_p3_cli_n08_expiry_parsing_utc(value, expected, monkeypatch):
    """P3-CLI-N08: expiresAt is UTC (contract §3); naive = UTC [D-70]; unusable → refresh next call."""
    monkeypatch.setenv("TZ", "Asia/Kolkata")
    time.tzset()
    try:
        assert _parse_expiry(value, 42.0) == pytest.approx(expected, abs=1e-3)
    finally:
        monkeypatch.undo()
        time.tzset()


def test_qa_p3_cli_n09_concurrent_first_use_one_login():
    """P3-CLI-N09: 8 threads on a fresh client share exactly one login."""
    b = Scripted()
    tools = tools_for(b)
    bar = threading.Barrier(8, timeout=5)
    out = []

    def work():
        try:
            bar.wait()
        except threading.BrokenBarrierError:
            pass
        out.append(tools["get_customer_dues"]()["status"])

    ts = [threading.Thread(target=work) for _ in range(8)]
    [t.start() for t in ts]
    [t.join(10) for t in ts]
    assert out == ["ok"] * 8 and b.logins == 1


def test_qa_p3_cli_n10_concurrent_unauthenticated_one_relogin():
    """P3-CLI-N10 [D-69]: 8 callers refused together cause at most one re-login (≤ 2 logins in total)."""
    b = Scripted()
    c = client_for(b)
    c.query(T.Q_DUES, QV)  # tok-1
    b.valid = {"tok-1"}
    stale = {"n": 0}
    bar = threading.Barrier(8, timeout=5)

    def gate(s, req):
        if req.headers.get("Authorization") == "Bearer tok-1":
            with s.lock:
                stale["n"] += 1
            try:
                bar.wait()
            except threading.BrokenBarrierError:
                pass
            with s.lock:
                s.valid.discard("tok-1")

    b.gate = gate
    errs = []

    def work():
        try:
            c.query(T.Q_DUES, QV)
        except GallaAPIError as e:
            errs.append(e.code)

    ts = [threading.Thread(target=work) for _ in range(8)]
    [t.start() for t in ts]
    [t.join(15) for t in ts]
    assert errs == []
    assert b.logins <= 2, f"logins in total: {b.logins}"


def test_qa_p3_cli_n11_failed_login_does_not_poison_state():
    """P3-CLI-N11: a login 503 gives UNAVAILABLE; the next call logs in and works."""
    b = Scripted(login=Seq([httpx.Response(503), {"token": "tok-ok", "expiresAt": "2099-01-01T00:00:00Z", "shop": {}}]))
    tools = tools_for(b)
    first = tools["get_customer_dues"]()
    assert first["status"] == "error" and first["error"]["code"] == "UNAVAILABLE"
    second = tools["get_customer_dues"]()
    assert second["status"] == "ok" and b.queries()[-1]["auth"] == "Bearer tok-ok"


# ---------------------------------------------------------------- ERR


def dues_with(resp):
    b = Scripted()
    b.fields["customerDues"] = resp
    return tools_for(b, cfg=SECRET_CFG)["get_customer_dues"](), b


def assert_error(out, code=None):
    assert set(out) == {"status", "data", "error", "source"}, out
    assert out["status"] == "error" and out["data"] is None
    if code:
        assert out["error"]["code"] == code, out
    for needle in ("galla.test", "TopSecret-123", "owner@mondal.store", "tok-1"):
        assert needle not in str(out)


@pytest.mark.parametrize(
    "body",
    [
        pytest.param({"errors": [{"message": "m", "extensions": "boom"}]}, id="ext-str-D-64"),
        pytest.param({"errors": [{"message": "m", "extensions": [1]}]}, id="ext-list-D-64"),
        pytest.param({"errors": ["x"]}, id="err-str"),
        pytest.param({"errors": "x"}, id="errors-str"),
        pytest.param({"errors": {"code": "X"}}, id="errors-obj"),
    ],
)
def test_qa_p3_err_n01_malformed_errors(body):
    """P3-ERR-N01 [D-64]: malformed error shapes → INTERNAL envelope, no exception."""
    out, _ = dues_with(httpx.Response(200, json=body))
    assert_error(out, "INTERNAL")


def test_qa_p3_err_n02_partial_data_is_an_error():
    """P3-ERR-N02: data plus errors → error, no partial data."""
    body = {"data": {"customerDues": [{"totalDue": 1}]}, "errors": [{"message": "no", "extensions": {"code": "FORBIDDEN"}}]}
    out, _ = dues_with(httpx.Response(200, json=body))
    assert_error(out, "FORBIDDEN")


@pytest.mark.parametrize("errors", [[], None])
def test_qa_p3_err_n03_empty_errors_with_data_ok(errors):
    """P3-ERR-N03: an empty errors list or null with data is a success."""
    out, _ = dues_with(httpx.Response(200, json={"errors": errors, "data": {"customerDues": [{"totalDue": 5}]}}))
    assert out["status"] == "ok"


@pytest.mark.parametrize("code,expected", [("RATE_LIMITED", "RATE_LIMITED"), (123, "123"), (None, "INTERNAL")])
def test_qa_p3_err_n04_unknown_codes_passed_as_string(code, expected):
    """P3-ERR-N04: unknown codes pass through as strings; a null code is INTERNAL; no message → default."""
    out, _ = dues_with(httpx.Response(200, json={"errors": [{"extensions": {"code": code}}]}))
    assert_error(out, expected)
    assert out["error"]["message"] == "request failed"


@pytest.mark.parametrize(
    "status,code",
    [
        (400, None),
        pytest.param(403, "FORBIDDEN", id="403-D-83"),
        (404, None),
        (413, None),
        pytest.param(429, "UNAVAILABLE", id="429-D-83"),
        (500, "UNAVAILABLE"),
        (502, "UNAVAILABLE"),
        (503, "UNAVAILABLE"),
        (504, "UNAVAILABLE"),
        (302, None),
    ],
)
def test_qa_p3_err_n05_http_status_mapping(status, code):
    """P3-ERR-N05 [D-83]: every non-2xx is an error; 5xx and 429 → UNAVAILABLE; 403 → FORBIDDEN; no retry."""
    out, b = dues_with(httpx.Response(status))
    assert_error(out, code)
    assert len(b.queries()) == 1


@pytest.mark.parametrize(
    "resp",
    [
        httpx.Response(200, text="<html>"),
        httpx.Response(200, content=b"\xff\xfe{", headers={"content-type": "application/json"}),
        httpx.Response(200, content=b""),
        httpx.Response(200, json=[1, 2]),
        httpx.Response(200, json="str"),
        httpx.Response(200, json={"data": []}),
        httpx.Response(200, json={"data": None}),
    ],
    ids=["html", "bad-utf8", "empty", "array", "string", "data-list", "data-null"],
)
def test_qa_p3_err_n06_invalid_bodies_internal(resp):
    """P3-ERR-N06: bodies that are not a GraphQL answer → INTERNAL."""
    out, _ = dues_with(resp)
    assert_error(out, "INTERNAL")


def test_qa_p3_err_n07_deeply_nested_json():
    """P3-ERR-N07 [D-65]: deeply nested JSON → INTERNAL envelope, no RecursionError."""
    body = b'{"data":' + b"[" * 200_000 + b"]" * 200_000 + b"}"
    out, _ = dues_with(httpx.Response(200, content=body))
    assert_error(out, "INTERNAL")


def test_qa_p3_err_n08_large_answer_capped():
    """P3-ERR-N08 [D-84] (Q-24 decided): at most 100 rows, with truncated and total_rows; values unchanged."""
    rows = [
        {"customer": {"id": f"c{i}", "name": f"N{i}"}, "totalDue": i, "entryCount": 1, "lastEntryAt": "x"} for i in range(50_000)
    ]
    t0 = time.perf_counter()
    out, _ = dues_with(rows)
    assert time.perf_counter() - t0 < 10, "watchdog"
    assert out["status"] == "ok"
    assert out["data"][:3] == [
        {"customer": f"N{i}", "due_rupees": i, "approved_entries": 1, "last_entry_at": "x"} for i in range(3)
    ]
    assert len(out["data"]) == 100, f"rows returned: {len(out['data'])}"
    assert out.get("truncated") is True and out.get("total_rows") == 50_000


@pytest.mark.parametrize(
    "exc",
    [
        httpx.ConnectError,
        httpx.ConnectTimeout,
        httpx.ReadTimeout,
        httpx.WriteTimeout,
        httpx.PoolTimeout,
        httpx.RemoteProtocolError,
        httpx.ReadError,
    ],
)
def test_qa_p3_err_n09_transport_errors_hide_details(exc):
    """P3-ERR-N09: transport errors → UNAVAILABLE without URL, host, port, credentials; cause suppressed."""
    text = "http://user:pw@10.0.0.7:8080 owner@mondal.store"

    def boom(s, r):
        raise exc(text)

    out, _ = dues_with(boom)
    assert_error(out, "UNAVAILABLE")
    b = Scripted()
    b.fields["customerDues"] = boom
    with pytest.raises(GallaAPIError) as e:
        client_for(b, SECRET_CFG).query(T.Q_DUES, QV)
    s = str(e.value) + repr(e.value) + repr(e.value.args)
    for needle in ("10.0.0.7", "8080", "user:pw", "owner@mondal.store"):
        assert needle not in s and needle not in str(out)
    assert e.value.__cause__ is None and e.value.__suppress_context__


def test_qa_p3_err_n10_unexpected_exception_gives_envelope():
    """P3-ERR-N10 [D-65]: any unexpected exception still gives an INTERNAL envelope."""

    def boom(s, r):
        raise RuntimeError("x")

    out, _ = dues_with(boom)
    assert_error(out, "INTERNAL")


# ---------------------------------------------------------------- SEC


def test_qa_p3_sec_n01_no_secret_in_logs(caplog):
    """P3-SEC-N01: no log record holds the password or a token (httpcore is not exercised by MockTransport)."""
    caplog.set_level(logging.DEBUG)
    b = Scripted(login=Seq([{"token": "TOKVAL-xyz", "expiresAt": "2099-01-01T00:00:00Z", "shop": {}}]))
    b.fields["customerDues"] = Seq([[], [], gql_error("UNAUTHENTICATED"), [], httpx.Response(500)])

    def boom(s, r):
        raise httpx.ConnectError("down")

    tools = tools_for(b, cfg=SECRET_CFG)
    for _ in range(5):
        tools["get_customer_dues"]()
    b.fields["needsReview"] = boom
    tools["get_pending_khata"]()
    text = "\n".join(r.getMessage() for r in caplog.records)
    assert "TopSecret-123" not in text and "TOKVAL-xyz" not in text


def test_qa_p3_sec_n02_no_secret_in_any_error():
    """P3-SEC-N02: no envelope or GallaAPIError holds the password or the token."""
    cases = [
        Scripted(login=lambda s, r: gql_error("UNAUTHENTICATED", "invalid credentials")),
        Scripted(login={"token": ""}),
        Scripted(login=lambda s, r: httpx.Response(401)),
    ]
    b = Scripted(login={"token": "TOKVAL-xyz", "expiresAt": "2099-01-01T00:00:00Z", "shop": {}})
    b.fields["customerDues"] = httpx.Response(401)
    cases.append(b)
    for resp in (httpx.Response(500, text="TopSecret-123 TOKVAL-xyz"), httpx.Response(200, text="<html>"), httpx.Response(404)):
        x = Scripted(login={"token": "TOKVAL-xyz", "expiresAt": "2099-01-01T00:00:00Z", "shop": {}})
        x.fields["customerDues"] = resp
        cases.append(x)
    for sc in cases:
        out = tools_for(sc, cfg=SECRET_CFG)["get_customer_dues"]()
        assert out["status"] == "error"
        try:
            client_for(sc, SECRET_CFG).query(T.Q_DUES, QV)
        except GallaAPIError as e:
            blob = str(out) + str(e) + repr(e) + repr(e.args)
            assert "TopSecret-123" not in blob and "TOKVAL-xyz" not in blob


def test_qa_p3_sec_n03_http_body_never_copied():
    """P3-SEC-N03: a 500 body that echoes the password gives only 'HTTP 500'."""
    out, _ = dues_with(httpx.Response(500, text="password=TopSecret-123"))
    assert out["error"]["message"] == "HTTP 500"


def test_qa_p3_sec_n04_read_only_error_has_no_document_text():
    """P3-SEC-N04: the READ_ONLY error does not repeat the refused document."""
    with pytest.raises(GallaAPIError) as e:
        client_for(Scripted()).query('mutation { deleteSession(id: "secret-session-77") }')
    assert "secret-session-77" not in str(e.value) and "deleteSession" not in str(e.value)
