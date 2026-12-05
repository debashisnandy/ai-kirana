"""P3 QA — config.load (CFG): required values, URL/port rules, timeout bounds, all problems together,
no value echoed, password hidden (execution-plan §2.1)."""

from __future__ import annotations

import logging

import pytest

from galla_agent.client import GraphQLClient
from galla_agent.config import DEFAULT_MODEL, DEFAULT_TIMEOUT, Config, ConfigError, load
from tests.qa_p3_support import record

GOOD = {
    "GALLA_API_URL": "https://galla-api.example.run.app",
    "GALLA_API_EMAIL": "agent@shop",
    "GALLA_API_PASSWORD": "pw",
    "GALLA_SHOP_ID": "shop-1",
}


def test_qa_p3_cfg_d01_defaults_and_trimming():
    """P3-CFG-D01: values trimmed, trailing slash removed, default model and timeout."""
    c = load({k: f"  {v}  " for k, v in GOOD.items()} | {"GALLA_API_URL": " https://galla-api.example.run.app/ "})
    assert c.api_url == "https://galla-api.example.run.app" and c.email == "agent@shop" and c.shop_id == "shop-1"
    assert c.model == DEFAULT_MODEL == "gemini-3.5-flash" and c.timeout == DEFAULT_TIMEOUT == 10.0


@pytest.mark.parametrize("url", ["http://h:abc", "http://h:99999", "http://h:0", "http://h:-1", "http://[::1"])
def test_qa_p3_cfg_n01_bad_port_reported_with_other_problems(url):
    """P3-CFG-N01 [D-71]: a bad port is a ConfigError, reported together with every other problem."""
    env = {**GOOD, "GALLA_API_URL": url}
    del env["GALLA_API_EMAIL"]
    with pytest.raises(ConfigError) as e:
        load(env)
    assert "GALLA_API_URL" in str(e.value) and "GALLA_API_EMAIL" in str(e.value)


def test_qa_p3_cfg_n01_ipv6_with_port_accepted():
    """P3-CFG-N01: a bracketed IPv6 host with a port is valid."""
    assert load({**GOOD, "GALLA_API_URL": "http://[::1]:8080"}).api_url == "http://[::1]:8080"


@pytest.mark.parametrize(
    "url",
    [
        pytest.param("http://h?", id="empty-query-D-81"),
        pytest.param("http://h#", id="empty-fragment-D-81"),
        pytest.param("http://h/#", id="slash-fragment-D-81"),
        pytest.param("http://@h", id="empty-userinfo-D-81"),
        "//h",
        "h:8080",
        "http:///x",
        "http://u@h",
    ],
)
def test_qa_p3_cfg_n02_url_forms_rejected(url):
    """P3-CFG-N02 [D-81 for ?, #, /#, @]: only scheme://host[:port] is accepted."""
    with pytest.raises(ConfigError):
        load({**GOOD, "GALLA_API_URL": url})


def test_qa_p3_cfg_n02_upper_case_scheme_record():
    """P3-CFG-N02 (record): HTTP://H is accepted; the stored value is recorded."""
    record("HTTP://H", load({**GOOD, "GALLA_API_URL": "HTTP://H"}).api_url)


@pytest.mark.parametrize("raw", ["nan", "inf", "-1", "0", "60.0001"])
def test_qa_p3_cfg_n03_bad_timeouts(raw):
    """P3-CFG-N03: timeout must be finite and 0 < t <= 60."""
    with pytest.raises(ConfigError):
        load({**GOOD, "GALLA_API_TIMEOUT": raw})


@pytest.mark.parametrize("raw,value", [("60", 60.0), ("1e1", 10.0), ("0.001", 0.001), (" 5 ", 5.0)])
def test_qa_p3_cfg_n03_good_timeouts(raw, value):
    """P3-CFG-N03: valid timeouts are accepted as floats."""
    assert load({**GOOD, "GALLA_API_TIMEOUT": raw}).timeout == value


def test_qa_p3_cfg_n04_no_value_echoed():
    """P3-CFG-N04: the error message names variables, never values (password, URL credentials, email, model)."""
    env = {
        "GALLA_API_URL": "http://agent:S3cr3tPw@h",
        "GALLA_API_EMAIL": "owner@x",
        "GALLA_API_PASSWORD": "TopSecret-123",
        "GALLA_SHOP_ID": "bad shop",
        "GALLA_AGENT_MODEL": "Bad Model",
    }
    with pytest.raises(ConfigError) as e:
        load(env)
    for needle in ("TopSecret-123", "S3cr3tPw", "owner@x", "Bad Model", "bad shop"):
        assert needle not in str(e.value)


def test_qa_p3_cfg_n05_password_hidden(caplog):
    """P3-CFG-N05: repr/str/format/logging of Config and repr of the client never show the password."""
    c = Config(api_url="http://h", email="e", password="TopSecret-123", shop_id="shop-1")
    caplog.set_level(logging.INFO)
    logging.getLogger("qa").info("%s %r", c, c)
    blob = repr(c) + str(c) + f"{c}" + caplog.text + repr(GraphQLClient(c))
    assert "TopSecret-123" not in blob


@pytest.mark.parametrize("value", [5, None])
def test_qa_p3_cfg_n06_non_string_env_record(value):
    """P3-CFG-N06 (record): a non-string mapping value is off-contract; the outcome is recorded."""
    try:
        record("non-str env", load({**GOOD, "GALLA_API_TIMEOUT": value}).timeout)
    except Exception as e:  # noqa: BLE001 - record only
        record("non-str env", type(e).__name__)


@pytest.mark.parametrize(
    "key,value",
    [
        ("GALLA_AGENT_MODEL", "Gemini"),
        ("GALLA_AGENT_MODEL", "projects/p/models/m"),
        ("GALLA_AGENT_MODEL", "m" * 129),
        ("GALLA_SHOP_ID", "s" * 65),
        ("GALLA_SHOP_ID", "shop 1"),
        ("GALLA_SHOP_ID", ""),
    ],
)
def test_qa_p3_cfg_n07_model_and_shop_ids(key, value):
    """P3-CFG-N07: bad model ids and shop ids are rejected."""
    with pytest.raises(ConfigError) as e:
        load({**GOOD, key: value})
    assert key in str(e.value)


def test_qa_p3_cfg_n07_empty_model_is_default():
    """P3-CFG-N07: an empty model falls back to the default."""
    assert load({**GOOD, "GALLA_AGENT_MODEL": ""}).model == DEFAULT_MODEL
