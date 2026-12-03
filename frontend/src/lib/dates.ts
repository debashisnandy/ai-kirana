import { useEffect, useState } from "react";

export interface ShopDate {
  /** YYYY-MM-DD in the shop's time zone. */
  iso: string;
  year: number;
  /** 1-12 */
  month: number;
  day: number;
}

const ROMAN = [
  "I",
  "II",
  "III",
  "IV",
  "V",
  "VI",
  "VII",
  "VIII",
  "IX",
  "X",
  "XI",
  "XII",
];

/**
 * The calendar date at `now` in `timeZone` (an IANA name such as Asia/Kolkata).
 * An unknown or empty zone falls back to the device's own zone.
 */
export function shopDate(timeZone: string, now: Date = new Date()): ShopDate {
  let parts: Intl.DateTimeFormatPart[];
  try {
    parts = new Intl.DateTimeFormat("en-CA", {
      timeZone: timeZone || undefined,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).formatToParts(now);
  } catch {
    parts = new Intl.DateTimeFormat("en-CA", {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).formatToParts(now);
  }
  const get = (type: string) =>
    Number(parts.find((p) => p.type === type)?.value);
  const year = get("year");
  const month = get("month");
  const day = get("day");
  const pad = (n: number) => String(n).padStart(2, "0");
  return { iso: `${year}-${pad(month)}-${pad(day)}`, year, month, day };
}

/**
 * `at` as an ISO 8601 timestamp in the shop's zone, with its offset
 * ("2026-12-03T00:30:00+05:30"). The backend dates a chunk from the time as
 * written, so this files it under the shop's own day, not the UTC one.
 */
export function isoWithOffset(at: Date, timeZone: string): string {
  const opts = {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hourCycle: "h23",
    timeZoneName: "longOffset",
  } as const;
  let parts: Intl.DateTimeFormatPart[];
  try {
    parts = new Intl.DateTimeFormat("en-US", {
      ...opts,
      timeZone: timeZone || undefined,
    }).formatToParts(at);
  } catch {
    parts = new Intl.DateTimeFormat("en-US", opts).formatToParts(at);
  }
  const get = (type: string) => parts.find((p) => p.type === type)?.value ?? "";
  // "GMT+05:30" → "+05:30"; plain "GMT" is UTC.
  const zone = get("timeZoneName").replace("GMT", "") || "+00:00";
  return `${get("year")}-${get("month")}-${get("day")}T${get("hour")}:${get("minute")}:${get("second")}${zone}`;
}

/** A calendar date ("2026-12-01") as a short day in a UI language ("1 Dec"). */
export function formatDay(iso: string, lang: string): string {
  const [y, m, d] = iso.split("-").map(Number);
  if (!y || !m || !d) return iso;
  // Noon UTC is the same calendar day everywhere the shop could be.
  const at = new Date(Date.UTC(y, m - 1, d, 12));
  // Latin digits, like the figures beside it.
  const opts = {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
    numberingSystem: "latn",
  } as const;
  try {
    return new Intl.DateTimeFormat(lang, opts).format(at);
  } catch {
    return new Intl.DateTimeFormat("en-IN", opts).format(at);
  }
}

/** The ledger-style stamp: "02 · XII · 2026". */
export function dateStamp(d: ShopDate): string {
  return `${String(d.day).padStart(2, "0")} · ${ROMAN[d.month - 1]} · ${d.year}`;
}

/** The same date written out in a UI language, for screen readers. */
export function longDate(d: ShopDate, lang: string): string {
  // Noon UTC is the same calendar day in every Indian time zone.
  const at = new Date(Date.UTC(d.year, d.month - 1, d.day, 12));
  const opts = { dateStyle: "full", timeZone: "UTC" } as const;
  try {
    return new Intl.DateTimeFormat(lang, opts).format(at);
  } catch {
    return new Intl.DateTimeFormat("en-IN", opts).format(at);
  }
}

/** The shop-zone calendar date of an ISO timestamp, or null if it is not one. */
export function isoDateIn(timestamp: string, timeZone: string): string | null {
  const at = new Date(timestamp);
  return timestamp && Number.isFinite(at.getTime())
    ? shopDate(timeZone, at).iso
    : null;
}

/** Clock time (24-hour, as a ledger margin is narrow) of an ISO timestamp in the
 * shop's zone, written for `lang`. */
export function shopTime(
  timestamp: string,
  timeZone: string,
  lang: string,
): string {
  const at = new Date(timestamp);
  if (!timestamp || !Number.isFinite(at.getTime())) return "";
  // Latin digits, to match the amounts and percentages beside it.
  const opts = {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    numberingSystem: "latn",
  } as const;
  try {
    return new Intl.DateTimeFormat(lang, {
      ...opts,
      timeZone: timeZone || undefined,
    }).format(at);
  } catch {
    return new Intl.DateTimeFormat("en-IN", opts).format(at);
  }
}

/** Day and month ("30/11") of an ISO timestamp in the shop's zone, for a ledger margin. */
export function shopDayMonth(timestamp: string, timeZone: string): string {
  const day = isoDateIn(timestamp, timeZone);
  return day ? `${day.slice(8, 10)}/${day.slice(5, 7)}` : "";
}

/** Today in the shop's time zone. Re-renders when the date changes. */
export function useShopDate(timeZone: string): ShopDate {
  const [today, setToday] = useState(() => shopDate(timeZone));
  useEffect(() => {
    const check = () =>
      setToday((old) => {
        const now = shopDate(timeZone);
        return now.iso === old.iso ? old : now;
      });
    check(); // the zone itself may have changed
    const id = window.setInterval(check, 60_000);
    return () => window.clearInterval(id);
  }, [timeZone]);
  return today;
}
