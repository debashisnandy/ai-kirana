"""P3 QA — read-only guard (RO): client.query must never send a document that can make the backend write.

Contract §11.2 rule 7, ADR-026. The backend runs the earliest known root field whatever the operation
keyword (backend/cmd/server/main.go:528-551), so any write root field outside the five frozen tool
documents must be refused with READ_ONLY before any request (not even login). [D-60]
"""

from __future__ import annotations

import inspect
import pathlib
import time

import pytest

from galla_agent import agent as A
from galla_agent import tools as T
from galla_agent.client import GallaAPIError, is_read_only
from tests.conftest import CFG
from tests.qa_p3_support import TOOL_QUERIES, WRITE_FIELDS, Scripted, client_for, record, tools_for

AGENT_DIR = pathlib.Path(__file__).resolve().parent.parent


def refused(doc, variables=None):
    """Assert READ_ONLY with zero requests."""
    b = Scripted()
    c = client_for(b)
    with pytest.raises(GallaAPIError) as e:
        c.query(doc, variables)
    assert e.value.code == "READ_ONLY", e.value
    assert b.requests == [], "a request was sent for a refused document"


def either(doc, variables=None):
    """Record-only: either READ_ONLY with 0 requests, or exactly one query sent verbatim."""
    b = Scripted()
    c = client_for(b)
    try:
        c.query(doc, variables)
    except GallaAPIError as e:
        if e.code == "READ_ONLY":
            assert b.requests == []
            record("refused", doc[:80])
            return
    q = b.queries()
    assert len(q) == 1 and q[0]["body"]["query"] == doc
    record("allowed", doc[:80])


def test_qa_p3_ro_d01_tool_queries_sent_verbatim():
    """P3-RO-D01: the five frozen tool documents are sent byte for byte, one login, no operationName."""
    b = Scripted()
    c = client_for(b)
    for q, v in TOOL_QUERIES:
        c.query(q, v)
    assert [r["body"]["query"] for r in b.queries()] == [q for q, _ in TOOL_QUERIES]
    assert [r["body"]["variables"] for r in b.queries()] == [v for _, v in TOOL_QUERIES]
    assert b.logins == 1
    assert all("operationName" not in r["body"] for r in b.requests)  # P3-RO-N13 (second part)


@pytest.mark.parametrize(
    "doc",
    [
        '{ demandBoard(shopId: "shop-1", period: DAILY, date: "mutation") { id } }',
        'query { feedbackBoard(note: """a mutation here""") { id } }',
        'query {\n# mutation\n customerDues(shopId: "shop-1") { totalDue } }',
        "query { mutationCount }",
    ],
)
def test_qa_p3_ro_d02_keywords_in_values_record(doc):
    """P3-RO-D02 (record): reads with the words inside values may be allowed or refused (fail closed)."""
    either(doc)


_N03 = [
    pytest.param('{ triggerProcessing(shopId:"shop-1", date:"2026-12-04") { state } }', id="P3-RO-N01-shorthand"),
    pytest.param('query Q { confirmExtraction(id:"k", kind: KHATA) }', id="P3-RO-N02-query-keyword"),
    pytest.param('query { dues: markKhataPaid(khataEntryId:"k") { id } }', id="P3-RO-N04-alias"),
]
for _f, _args in WRITE_FIELDS.items():
    _N03.append(pytest.param(f"query {{ {_f}{_args} }}", id=f"P3-RO-N03-query-{_f}"))
    _N03.append(pytest.param(f"{{ {_f}{_args} }}", id=f"P3-RO-N03-shorthand-{_f}"))


@pytest.mark.parametrize("doc", _N03)
def test_qa_p3_ro_n03_write_fields_refused_whatever_keyword(doc):
    """P3-RO-N01/N02/N03/N04 [D-60]: a write root field is refused under query, shorthand or alias."""
    refused(doc)


def test_qa_p3_ro_n05_fragment_on_mutation_refused():
    """P3-RO-N05 [D-60]: a write field inside a fragment is refused."""
    refused('query { ...F } fragment F on Mutation { dismissExtraction(id:"k", kind: KHATA) }')


def test_qa_p3_ro_n06_read_then_write_refused():
    """P3-RO-N06 [D-60]: a write field after a read field is still never sent."""
    refused('query { customerDues(shopId:"shop-1"){ totalDue } deleteSession(id:"s") }')


@pytest.mark.parametrize(
    "doc",
    [
        '# """\nmutation { confirmExtraction(id:"k", kind: KHATA) }\n# """',
        'query{a}\n# """\nmutation { confirmExtraction(id:"k", kind: KHATA) }\n# """',
    ],
)
def test_qa_p3_ro_n07_block_string_in_comment_refused(doc):
    """P3-RO-N07 [D-61][D-60]: a triple quote inside a comment must not hide a mutation."""
    refused(doc)


@pytest.mark.parametrize(
    "doc",
    [
        pytest.param('query{a} #"\rmutation M { deleteSession(id:"s") }\r#"', id="cr-D-62"),
        pytest.param('query{a} #"\r\nmutation M { deleteSession(id:"s") }\r\n#"', id="crlf-regression"),
    ],
)
def test_qa_p3_ro_n08_carriage_return_comment_refused(doc):
    """P3-RO-N08 [D-62]: \\r ends a comment (GraphQL spec); the hidden mutation is refused.
    Not executed by the current backend (main.go:515-520, comment runs to \\n); a spec violation."""
    refused(doc)


@pytest.mark.parametrize(
    "doc",
    [
        'MUTATION { confirmExtraction(id:"k", kind: KHATA) }',
        'Mutation { confirmExtraction(id:"k", kind: KHATA) }',
        'ｍutation { confirmExtraction(id:"k", kind: KHATA) }',
        'mutаtion { confirmExtraction(id:"k", kind: KHATA) }',  # Cyrillic a
    ],
)
def test_qa_p3_ro_n09_lookalike_keywords_with_write_field_refused(doc):
    """P3-RO-N09 [D-60]: odd casing or look-alike keywords around a write field are refused."""
    refused(doc)


@pytest.mark.parametrize(
    "doc", ['MUTATION { customerDues(shopId:"shop-1"){totalDue} }', 'Mutation { needsReview(shopId:"shop-1"){id} }']
)
def test_qa_p3_ro_n09_lookalike_keywords_read_only_record(doc):
    """P3-RO-N09 (record): look-alike keyword with a read field: either verdict."""
    either(doc)


@pytest.mark.parametrize(
    "doc",
    ["mutation{x}", ",mutation {x}", "\tmutation {x}", "﻿mutation {x}", "query{a}}mutation{x}", "query{a}\n\n\nmutation{x}"],
)
def test_qa_p3_ro_n10_separators_refused(doc):
    """P3-RO-N10: mutation after any separator (comma, tab, BOM, brace, newlines) is refused."""
    refused(doc)


@pytest.mark.parametrize(
    "doc",
    [
        'query { a(s:"\\"") } mutation {x}',
        'query { a(s:"\\\\") } mutation {x}',
        'query { a(s:"""\\"""""") } mutation {x}',
    ],
)
def test_qa_p3_ro_n11_escapes_refused(doc):
    """P3-RO-N11: escaped quotes do not hide a following mutation."""
    refused(doc)


def test_qa_p3_ro_n11_escape_inside_one_string_record():
    """P3-RO-N11 (record): the word inside one string with an escape; either verdict."""
    either('query { a(s:"\\u0022 mutation {x} ") }')


@pytest.mark.parametrize("doc", ['query { a(s: "abc } mutation { x }', 'query { a(s: """abc } mutation { x }'])
def test_qa_p3_ro_n12_unterminated_literals_fail_closed(doc):
    """P3-RO-N12: unterminated strings fail closed."""
    refused(doc)


def test_qa_p3_ro_n13_two_operations_refused():
    """P3-RO-N13 [D-60]: a second operation with a write field is refused (no operationName is ever sent: RO-D01)."""
    refused(
        'query A { customerDues(shopId:"shop-1"){totalDue} } '
        'query B { triggerProcessing(shopId:"shop-1", date:"2026-12-04"){state} }'
    )


def test_qa_p3_ro_n14_variables_cannot_carry_an_operation():
    """P3-RO-N14: a write document inside a variable value is sent as a plain JSON value."""
    b = Scripted()
    c = client_for(b)
    v = {"shopId": "shop-1", "q": 'mutation { deleteSession(id:"s") }'}
    c.query(T.Q_DUES, v)
    assert b.queries()[0]["body"] == {"query": T.Q_DUES, "variables": v}


@pytest.mark.parametrize(
    "doc",
    [
        'query { a(s: "' + "x" * 1_000_000 + '") }',
        '"""' * 200_000,
        ('"' + "a" * 50 + "\n") * 20_000,
        "query " + "{" * 100_000 + "a" + "}" * 100_000,
    ],
    ids=["1MB-string", "200k-triple-quotes", "20k-unterminated", "100k-nested"],
)
def test_qa_p3_ro_n15_large_documents_bounded(doc):
    """P3-RO-N15: huge documents get a verdict quickly (5 s watchdog) and are never half-sent."""
    t0 = time.perf_counter()
    either(doc)
    assert time.perf_counter() - t0 < 5, "watchdog"


@pytest.mark.parametrize("doc", [None, b"query{a}", 123, {"query": "q"}])
def test_qa_p3_ro_n16_non_string_document_sends_nothing(doc):
    """P3-RO-N16: a non-string document raises and sends nothing."""
    b = Scripted()
    c = client_for(b)
    with pytest.raises(Exception):  # noqa: B017 - READ_ONLY or TypeError are both acceptable
        c.query(doc)
    assert b.requests == []


@pytest.mark.parametrize("doc", ["subscription { jobs { id } }", "subscription S @live { x }", "subscription{x}"])
def test_qa_p3_ro_n17_subscriptions_refused(doc):
    """P3-RO-N17: subscriptions are refused."""
    refused(doc)


@pytest.mark.parametrize(
    "doc",
    [
        pytest.param(
            "mutation Login($email: String!, $password: String!) { login(email: $email, password: $password) "
            "{ token expiresAt shop { id name preferredLanguage } } }",
            id="contract-02",
        ),
        pytest.param('query { login(email:"e", password:"p") { token } }', id="query-login-D-60"),
    ],
)
def test_qa_p3_ro_n18_login_not_reachable_through_query(doc):
    """P3-RO-N18 [D-60 second row]: login is only built inside the client."""
    refused(doc, {"email": "e", "password": "p"})


def test_qa_p3_ro_n19_refusal_does_not_poison_the_client():
    """P3-RO-N19: after a refusal (0 requests) the next tool call logs in once and works."""
    b = Scripted()
    c = client_for(b)
    with pytest.raises(GallaAPIError):
        c.query("mutation { x }")
    assert b.requests == []
    out = tools_for(b, client=c)["get_customer_dues"]()
    assert out["status"] == "ok"
    assert b.logins == 1 and len(b.queries()) == 1


def test_qa_p3_ro_n20_model_has_no_generic_query_tool():
    """P3-RO-N20: every tool takes only period/date; the agent exposes exactly the five tools."""
    b = Scripted()
    c = client_for(b)
    fns = T.make_tools(c, "shop-1")
    for f in fns:
        assert set(inspect.signature(f).parameters) <= {"period", "date"}, f.__name__
    ag = A.build_agent(CFG, c)
    assert sorted(t.__name__ for t in ag.tools) == sorted(f.__name__ for f in fns)
    src = (AGENT_DIR / "galla_agent" / "tools.py").read_text() + (AGENT_DIR / "galla_agent" / "agent.py").read_text()
    record("tools/agent reference _post/_http/httpx", [w for w in ("_post", "_http", "httpx") if w in src])


@pytest.mark.parametrize(
    "inner",
    [
        'triggerProcessing(shopId:\\"shop-1\\", date:\\"2001-01-01\\") { state }',
        'confirmExtraction(id:\\"k\\", kind: KHATA)',
    ],
)
def test_qa_p3_ro_n21_lexer_mismatch_with_backend_refused(inner):
    """P3-RO-N21 [D-60]: the agent sees one string, the backend's cleanQuery (no escapes) dispatches the write."""
    doc = 'query { a(s: "\\" mutation { ' + inner + ' } \\"") }'
    record("is_read_only today", is_read_only(doc))
    refused(doc)
