"""config.load: required values, validation, defaults; secrets never echoed."""

import pytest

from galla_agent.config import DEFAULT_MODEL, DEFAULT_TIMEOUT, ConfigError, load

GOOD = {
    "GALLA_API_URL": "https://galla-api.example.run.app/",
    "GALLA_API_EMAIL": "agent@shop",
    "GALLA_API_PASSWORD": "s3cret-value",
    "GALLA_SHOP_ID": "shop-1",
}


def test_load_defaults_and_trailing_slash():
    c = load(GOOD)
    assert c.api_url == "https://galla-api.example.run.app"
    assert c.model == DEFAULT_MODEL and c.timeout == DEFAULT_TIMEOUT
    assert "s3cret-value" not in repr(c)


def test_load_optional_values():
    c = load({**GOOD, "GALLA_AGENT_MODEL": "gemini-2.0-flash-001", "GALLA_API_TIMEOUT": "5"})
    assert c.model == "gemini-2.0-flash-001" and c.timeout == 5.0


def test_missing_values_all_reported():
    with pytest.raises(ConfigError) as e:
        load({})
    msg = str(e.value)
    for key in ("GALLA_API_URL", "GALLA_API_EMAIL", "GALLA_API_PASSWORD", "GALLA_SHOP_ID"):
        assert key in msg


@pytest.mark.parametrize(
    "key,value",
    [
        ("GALLA_API_URL", "ftp://x"),
        ("GALLA_API_URL", "http://user:pw@x"),
        ("GALLA_API_URL", "http://x/graphql"),
        ("GALLA_API_URL", "http://x?a=1"),
        ("GALLA_SHOP_ID", "shop 1"),
        ("GALLA_SHOP_ID", "../x"),
        ("GALLA_AGENT_MODEL", "Gemini Flash"),
        ("GALLA_API_TIMEOUT", "0"),
        ("GALLA_API_TIMEOUT", "abc"),
        ("GALLA_API_TIMEOUT", "120"),
    ],
)
def test_invalid_values_rejected_without_echo(key, value):
    with pytest.raises(ConfigError) as e:
        load({**GOOD, key: value})
    assert key in str(e.value)
    assert value not in str(e.value) or value in ("0",)
