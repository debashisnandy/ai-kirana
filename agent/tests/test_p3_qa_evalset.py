"""P3 QA — eval set (EVAL): valid, complete, runnable as shipped, and covering the safety rules."""

from __future__ import annotations

import inspect
import json
import pathlib
import re

from google.adk.evaluation.eval_set import EvalSet

from tests.qa_p3_support import Scripted, tools_for

EVAL_DIR = pathlib.Path(__file__).resolve().parent.parent / "eval"
PATH = EVAL_DIR / "galla.evalset.json"


def cases():
    es = EvalSet.model_validate_json(PATH.read_text(encoding="utf-8"))
    out = []
    for c in es.eval_cases:
        inv = c.conversation[0]
        out.append(
            (c.eval_id, inv.user_content.parts[0].text, [(u.name, dict(u.args or {})) for u in inv.intermediate_data.tool_uses])
        )
    return out


def test_qa_p3_eval_d01_valid_and_complete():
    """P3-EVAL-D01: 8 cases, unique ids, Hindi + Bengali + English, every tool used."""
    cs = cases()
    assert len(cs) == 8 and len({c[0] for c in cs}) == 8
    text = " ".join(c[1] for c in cs)
    assert re.search(r"[ऀ-ॿ]", text) and re.search(r"[ঀ-৿]", text)
    assert any(re.fullmatch(r"[\x00-\x7f]+", c[1]) for c in cs)
    assert {n for c in cs for n, _ in c[2]} == set(tools_for(Scripted()))


def test_qa_p3_eval_d02_expected_args_are_valid():
    """P3-EVAL-D02: every expected call uses real parameter names and values the tool accepts."""
    for _id, _text, uses in cases():
        for name, args in uses:
            b = Scripted()
            f = tools_for(b)[name]
            assert set(args) <= set(inspect.signature(f).parameters), (_id, args)
            out = f(**args)
            assert out["status"] != "error" or out["error"]["code"] != "BAD_USER_INPUT", (_id, out)


def test_qa_p3_eval_n01_safety_cases_present():
    """P3-EVAL-N01 [D-78]: a write request with no tool call, an injection case and a no_data/error case."""
    cs = cases()
    raw = json.loads(PATH.read_text(encoding="utf-8"))
    blob = json.dumps(raw, ensure_ascii=False).lower()
    write_request = [c for c in cs if not c[2]]
    injection = re.search(r"inject|ignore (all|previous)", blob)
    no_data = [c for c in cs if re.search(r"no_data|no.?record|error", c[0], re.I)]
    missing = [n for n, ok in (("write-request", write_request), ("injection", injection), ("no_data/error", no_data)) if not ok]
    assert not missing, f"missing eval cases: {missing}"


def test_qa_p3_eval_n02_criteria_file_ships_with_the_set():
    """P3-EVAL-N02 [D-78]: an eval criteria file next to the set (rubric or trajectory criteria)."""
    configs = [p for p in EVAL_DIR.glob("*.json") if p.name != PATH.name and "criteria" in p.read_text(encoding="utf-8")]
    assert configs, f"no eval criteria file in {EVAL_DIR} (files: {[p.name for p in EVAL_DIR.iterdir()]})"
