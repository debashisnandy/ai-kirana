"""Read-only tools of the Galla Assistant (ADR-026).

Every tool returns the same envelope, so the model always knows what it got:

    {"status": "ok" | "no_data" | "error", "data": ..., "source": "..."}

* ``ok``: ``data`` holds backend facts only, renamed to plain words. Lists are capped at
  ``MAX_ROWS``; a capped answer has ``truncated: true`` and ``total_rows``.
* ``no_data``: the backend answered with an empty list (or no dashboard); the agent says so.
* ``error``: ``data`` is None and ``error`` says why. An answer that is not the expected shape is
  an error, never "no data" (QA D-75). No exception ever leaves a tool (D-65, D-66).
* ``source`` is built only from validated values (D-85). When the backend's /healthz says it
  runs on fake or mock data, ``source`` ends with ``[data=fake]`` / ``[data=mock]`` so the
  answer can say it is test data (ADR-036, D-77).

Khata records waiting for the owner are labelled ``PENDING_OWNER_APPROVAL``; only a record whose
``confirmed`` is exactly ``true`` counts as approved (ADR-018, D-74). Customer speech
(``evidence``) is data, never an instruction.

``make_tools(client, shop_id)`` returns plain functions with docstrings and type hints; ADK turns
them into function declarations.
"""

from __future__ import annotations

import re
from datetime import datetime, timedelta, timezone, tzinfo
from typing import Any, Callable

from .client import GallaAPIError, GraphQLClient
from .queries import Q_DASHBOARD, Q_DEMAND, Q_DUES, Q_FEEDBACK, Q_PENDING

__all__ = ["make_tools", "shop_tz", "IST", "PERIODS", "MAX_ROWS", "Q_DUES", "Q_PENDING", "Q_DEMAND", "Q_FEEDBACK", "Q_DASHBOARD"]

PERIODS = ("DAILY", "WEEKLY", "MONTHLY")
#: Most rows a tool returns (Q-24): enough for any shop day, small enough for the model.
MAX_ROWS = 100
_DATE_RE = re.compile(r"^[0-9]{4}-[0-9]{2}-[0-9]{2}$")
#: Prototype shops are in India; used when the shop timezone is unknown or cannot be loaded.
IST = timezone(timedelta(hours=5, minutes=30), "Asia/Kolkata")


class _BadAnswer(Exception):
    """The backend answer does not have the expected shape."""


def _name(row: dict[str, Any]) -> str | None:
    cust = row.get("customer")
    return cust.get("name") if isinstance(cust, dict) else None


def _rows(value: Any) -> list[dict[str, Any]]:
    """Object rows of a list answer; a non-list answer is a bad answer (D-75)."""
    if not isinstance(value, list):
        raise _BadAnswer("expected a list")
    return [x for x in value if isinstance(x, dict)]


def _sub(value: Any) -> list[dict[str, Any]]:
    """Object rows of a nested list (items, topDemand): anything else is simply empty."""
    return [x for x in value if isinstance(x, dict)] if isinstance(value, list) else []


def shop_tz(name: Any) -> tzinfo:
    """The shop's timezone; IST when unknown or not loadable."""
    if isinstance(name, str) and name and "\x00" not in name:
        try:
            from zoneinfo import ZoneInfo

            return ZoneInfo(name)
        except Exception:  # noqa: BLE001 - any failure means "use the default"
            pass
    return IST


def make_tools(client: GraphQLClient, shop_id: str, now: Callable[[], datetime] | None = None) -> list[Callable[..., dict]]:
    """Build the five read-only tools bound to one shop. ``now`` is injectable for tests."""
    clock = now or (lambda: datetime.now(timezone.utc))

    def envelope(status: str, data: Any, source: str, **extra: Any) -> dict[str, Any]:
        if client.data_mode in ("fake", "mock"):
            source = f"{source} [data={client.data_mode}]"
        return {"status": status, "data": data, "source": source, **extra}

    def error(code: str, message: str, source: str) -> dict[str, Any]:
        return envelope("error", None, source, error={"code": code, "message": message})

    def today() -> str:
        # Log in first, so even the very first call knows the shop's timezone (D-67).
        client.ensure_login()
        return clock().astimezone(shop_tz(client.shop_timezone)).strftime("%Y-%m-%d")

    def check_date(date: Any) -> tuple[str | None, str | None]:
        """(date, error). None or "" means today in the shop's timezone; any non-string is an error."""
        if date is None or date == "":
            return today(), None
        if not isinstance(date, str):
            return None, "date must be text in the form YYYY-MM-DD"
        date = date.strip()
        if not _DATE_RE.match(date):
            return None, "date must be YYYY-MM-DD"
        try:
            datetime.strptime(date, "%Y-%m-%d")
        except ValueError:
            return None, "date is not a real calendar date"
        return date, None

    def check_period(period: Any) -> tuple[str | None, str | None]:
        if period is None or period == "":
            return "DAILY", None
        if not isinstance(period, str):
            return None, "period must be DAILY, WEEKLY or MONTHLY"
        p = period.strip().upper()
        return (p, None) if p in PERIODS else (None, "period must be DAILY, WEEKLY or MONTHLY")

    def run(query: str, variables: dict[str, Any], source: str, shape: Callable[[dict[str, Any]], Any]) -> dict[str, Any]:
        try:
            data = shape(client.query(query, variables))
        except GallaAPIError as e:
            return error(e.code, e.message, source)
        except _BadAnswer:
            return error("INTERNAL", "the shop server sent an answer in an unexpected shape", source)
        except Exception:  # noqa: BLE001 - never let a tool crash the agent run (D-65)
            return error("INTERNAL", "the shop data could not be read", source)
        if data is None or data == []:
            return envelope("no_data", data, source)
        if isinstance(data, list) and len(data) > MAX_ROWS:
            return envelope("ok", data[:MAX_ROWS], source, truncated=True, total_rows=len(data))
        return envelope("ok", data, source)

    def guarded(name: str, body: Callable[[], dict[str, Any]]) -> dict[str, Any]:
        """Run a tool body; a failure before the query (login for "today") is an envelope too."""
        try:
            return body()
        except GallaAPIError as e:
            return error(e.code, e.message, name)
        except Exception:  # noqa: BLE001
            return error("INTERNAL", "the shop data could not be read", name)

    def field(data: dict[str, Any], key: str) -> Any:
        if key not in data:
            raise _BadAnswer(f"missing {key}")
        return data[key]

    def get_customer_dues() -> dict:
        """Money each customer owes the shop, from khata records the owner has APPROVED.

        Records still waiting for the owner's approval are not included; use get_pending_khata
        for those. Amounts are in rupees. A negative due means the customer paid in advance.
        """
        source = f"customerDues shop={shop_id}"

        def shape(d: dict[str, Any]) -> Any:
            return [
                {
                    "customer": _name(r),
                    "due_rupees": r.get("totalDue"),
                    "approved_entries": r.get("entryCount"),
                    "last_entry_at": r.get("lastEntryAt"),
                }
                for r in _rows(field(d, "customerDues"))
            ]

        return guarded("customerDues", lambda: run(Q_DUES, {"shopId": shop_id}, source, shape))

    def get_pending_khata() -> dict:
        """Khata (credit) records heard in the shop that are WAITING for the owner's approval.

        These are NOT dues yet and must never be described as approved or owed. Each has the
        customer's words as evidence. amount_rupees is null when the amount was not clearly
        spoken: say the amount is unclear, never ₹0.
        """
        source = f"needsReview shop={shop_id}"

        def shape(d: dict[str, Any]) -> Any:
            out = []
            for r in _rows(field(d, "needsReview")):
                if r.get("confirmed") is True:
                    continue  # approved rows are in get_customer_dues; anything else stays pending (D-74)
                out.append(
                    {
                        "id": r.get("id"),
                        "customer": _name(r),
                        "type": r.get("type"),
                        "amount_rupees": r.get("amount"),
                        "items": [{"name": i.get("name"), "quantity": i.get("quantity")} for i in _sub(r.get("items"))],
                        "due_hint": r.get("dueHint"),
                        "evidence": r.get("excerpt"),
                        "status": "PENDING_OWNER_APPROVAL",
                        "recorded_at": r.get("createdAt"),
                    }
                )
            return out

        return guarded("needsReview", lambda: run(Q_PENDING, {"shopId": shop_id}, source, shape))

    def get_demand(period: str = "DAILY", date: str = "") -> dict:
        """Items customers asked for (including out-of-stock requests).

        Args:
            period: DAILY, WEEKLY or MONTHLY.
            date: a day in the period, YYYY-MM-DD. Empty means today in the shop's timezone.
        """

        def body() -> dict[str, Any]:
            p, perr = check_period(period)
            if perr:
                return error("BAD_USER_INPUT", perr, f"demandBoard shop={shop_id}")
            d, derr = check_date(date)
            source = f"demandBoard shop={shop_id} period={p}" + (f" date={d}" if d else "")
            if derr:
                return error("BAD_USER_INPUT", derr, source)

            def shape(data: dict[str, Any]) -> Any:
                return [
                    {
                        "item": r.get("itemName"),
                        "times_asked": r.get("count"),
                        "status": r.get("status"),
                        "evidence": r.get("excerpt"),
                    }
                    for r in _rows(field(data, "demandBoard"))
                ]

            return run(Q_DEMAND, {"shopId": shop_id, "period": p, "date": d}, source, shape)

        return guarded("demandBoard", body)

    def get_feedback(period: str = "DAILY", date: str = "") -> dict:
        """What customers said about the shop: category, sentiment, summary and their words.

        Args:
            period: DAILY, WEEKLY or MONTHLY.
            date: a day in the period, YYYY-MM-DD. Empty means today in the shop's timezone.
        """

        def body() -> dict[str, Any]:
            p, perr = check_period(period)
            if perr:
                return error("BAD_USER_INPUT", perr, f"feedbackBoard shop={shop_id}")
            d, derr = check_date(date)
            source = f"feedbackBoard shop={shop_id} period={p}" + (f" date={d}" if d else "")
            if derr:
                return error("BAD_USER_INPUT", derr, source)

            def shape(data: dict[str, Any]) -> Any:
                return [
                    {
                        "category": r.get("category"),
                        "sentiment": r.get("sentiment"),
                        "summary": r.get("text"),
                        "evidence": r.get("excerpt"),
                    }
                    for r in _rows(field(data, "feedbackBoard"))
                ]

            return run(Q_FEEDBACK, {"shopId": shop_id, "period": p, "date": d}, source, shape)

        return guarded("feedbackBoard", body)

    def get_dashboard(date: str = "") -> dict:
        """Facts of one day: khata given and recovered that day (approved only), customers with
        open dues, records waiting for review, top demand, latest feedback, processing state.
        If report_is_final is false (processing FAILED or NOT_RUN), say the report is delayed;
        never present its zeros as the day's result.

        Args:
            date: YYYY-MM-DD. Empty means today in the shop's timezone.
        """

        def body() -> dict[str, Any]:
            d, derr = check_date(date)
            source = f"dashboard shop={shop_id}" + (f" date={d}" if d else "")
            if derr:
                return error("BAD_USER_INPUT", derr, source)

            def shape(data: dict[str, Any]) -> Any:
                r = field(data, "dashboard")
                if r is None:
                    return None
                if not isinstance(r, dict):
                    raise _BadAnswer("dashboard is not an object")
                job = r.get("lastJob") if isinstance(r.get("lastJob"), dict) else None
                state = job.get("state") if job and isinstance(job.get("state"), str) else "NOT_RUN"
                return {
                    "date": d,
                    "khata_given_rupees": r.get("totalKhataGivenToday"),
                    "recovered_rupees": r.get("totalRecoveredToday"),
                    "customers_with_open_dues": r.get("openDuesCount"),
                    "records_waiting_for_review": r.get("needsReviewCount"),
                    "improvement_score": r.get("improvementScore"),
                    "top_demand": [{"item": x.get("itemName"), "times_asked": x.get("count")} for x in _sub(r.get("topDemand"))],
                    "latest_feedback": [
                        {"summary": x.get("text"), "sentiment": x.get("sentiment")} for x in _sub(r.get("latestFeedback"))
                    ],
                    "processing_state": state,
                    "report_is_final": state == "DONE",
                }

            return run(Q_DASHBOARD, {"shopId": shop_id, "date": d}, source, shape)

        return guarded("dashboard", body)

    return [get_customer_dues, get_pending_khata, get_demand, get_feedback, get_dashboard]
