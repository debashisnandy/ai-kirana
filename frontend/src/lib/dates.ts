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
