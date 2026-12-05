"""The live eval set (run in P9) is valid ADK EvalSet JSON and covers the plan's languages and tools."""

import pathlib
import re

from google.adk.evaluation.eval_set import EvalSet

from galla_agent.tools import make_tools

PATH = pathlib.Path(__file__).parent.parent / "eval" / "galla.evalset.json"


def test_evalset_is_valid_and_complete(client):
    es = EvalSet.model_validate_json(PATH.read_text(encoding="utf-8"))
    assert len(es.eval_cases) == 8
    tool_names = {f.__name__ for f in make_tools(client, "shop-1")}
    used, scripts = set(), set()
    for case in es.eval_cases:
        inv = case.conversation[0]
        text = inv.user_content.parts[0].text
        scripts |= {"hi"} if re.search(r"[ऀ-ॿ]", text) else set()
        scripts |= {"bn"} if re.search(r"[ঀ-৿]", text) else set()
        scripts |= {"en"} if re.fullmatch(r"[\x00-\x7F]+", text) else set()
        for use in inv.intermediate_data.tool_uses:
            assert use.name in tool_names
            used.add(use.name)
    assert scripts == {"hi", "bn", "en"}
    assert used == tool_names
