/**
 * Dates port tests (guide §9.2): the web dates.test.ts cases, kept.
 * Must never: date a chunk by UTC when the shop zone says otherwise.
 */
import {
  dateStamp,
  formatDay,
  isoDateIn,
  isoWithOffset,
  longDate,
  shopDate,
  shopDayMonth,
  shopTime,
} from "./dates";

// Protects: shopDate uses the shop zone, not UTC (19:00Z = 00:30 IST next day).
describe("shopDate", () => {
  const lateUtc = new Date("2026-12-01T19:00:00Z");

  it.each([
    ["Asia/Kolkata", "2026-12-02"],
    ["UTC", "2026-12-01"],
  ])("shopDate(%s) → %s", (tz, want) => {
    expect(shopDate(tz, lateUtc).iso).toBe(want);
  });

  // Protects: unknown/empty zone falls back to a valid device-zone date.
  it.each([["Mars/Olympus"], [""]])(
    "shopDate(%s) still returns YYYY-MM-DD",
    (tz) => {
      expect(shopDate(tz, lateUtc).iso).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    },
  );
});

// Protects: ledger stamp format DD · ROMAN · YYYY.
describe("dateStamp", () => {
  it.each([
    [{ iso: "2026-12-02", year: 2026, month: 12, day: 2 }, "02 · XII · 2026"],
    [{ iso: "2026-01-30", year: 2026, month: 1, day: 30 }, "30 · I · 2026"],
    [{ iso: "2026-04-09", year: 2026, month: 4, day: 9 }, "09 · IV · 2026"],
  ])("writes %o as %s", (d, text) => {
    expect(dateStamp(d)).toBe(text);
  });
});

// Protects: longDate writes the date out in the UI language.
describe("longDate", () => {
  const d = { iso: "2026-12-02", year: 2026, month: 12, day: 2 };

  it("writes the date out in the UI language", () => {
    expect(longDate(d, "en-IN")).toContain("December");
    expect(longDate(d, "en-IN")).toContain("2026");
    expect(longDate(d, "bn-IN")).not.toContain("December");
  });

  // Protects: an unknown language falls back instead of throwing.
  it("survives a language Intl does not know", () => {
    expect(longDate(d, "xx-invalid-@@")).toContain("2026");
  });
});

// Protects: timestamps are dated and clocked in the shop zone.
describe("isoDateIn / shopTime", () => {
  const ts = "2026-12-01T19:12:00Z"; // 00:42 on 2 Dec in India

  it.each([
    ["Asia/Kolkata", "2026-12-02"],
    ["UTC", "2026-12-01"],
  ])("isoDateIn in %s → %s", (tz, want) => {
    expect(isoDateIn(ts, tz)).toBe(want);
  });

  it.each([
    ["", null],
    ["not a date", null],
  ])("isoDateIn(%j) → null", (input, want) => {
    expect(isoDateIn(input, "Asia/Kolkata")).toBe(want);
  });

  it.each([
    ["Asia/Kolkata", "en-IN", "00:42"],
    ["Asia/Kolkata", "bn-IN", "00:42"],
  ])("shopTime in %s (%s) → %s", (tz, lang, want) => {
    expect(shopTime(ts, tz, lang)).toBe(want);
  });

  // Protects: empty timestamp renders empty, never a bogus time.
  it("writes nothing for an empty timestamp", () => {
    expect(shopTime("", "Asia/Kolkata", "en-IN")).toBe("");
    expect(shopTime(ts, "Mars/Olympus", "en-IN")).not.toBe("");
  });
});

// Protects: ledger margin day/month comes from the shop zone.
describe("shopDayMonth", () => {
  it.each([
    ["2026-12-01T19:12:00Z", "02/12"],
    ["", ""],
  ])("shopDayMonth(%j) → %s", (input, want) => {
    expect(shopDayMonth(input, "Asia/Kolkata")).toBe(want);
  });
});

// Protects: startedAt carries the shop offset so the backend files the right day.
describe("isoWithOffset", () => {
  const at = new Date("2026-12-02T19:00:00Z"); // 00:30 on 3 Dec in India

  it.each([
    ["Asia/Kolkata", "2026-12-03T00:30:00+05:30"],
    ["UTC", "2026-12-02T19:00:00+00:00"],
  ])("isoWithOffset in %s → %s", (tz, want) => {
    expect(isoWithOffset(at, tz)).toBe(want);
    expect(Date.parse(isoWithOffset(at, tz))).toBe(at.getTime());
  });

  // Protects: unknown zone falls back without changing the instant.
  it("falls back to the device zone for an unknown zone", () => {
    expect(Date.parse(isoWithOffset(at, "Mars/Olympus"))).toBe(at.getTime());
  });
});

// Protects: calendar dates render short with Latin digits.
describe("formatDay", () => {
  it("writes a calendar date short, in the UI language", () => {
    expect(formatDay("2026-12-01", "en-IN")).toBe("1 Dec");
    expect(formatDay("2026-12-01", "bn-IN")).not.toBe("1 Dec");
    expect(formatDay("2026-12-01", "bn-IN")).toMatch(/^1\D/);
    expect(formatDay("nope", "en-IN")).toBe("nope");
  });
});
