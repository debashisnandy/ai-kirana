import { describe, expect, it } from "vitest";
import {
  dateStamp,
  formatDay,
  isoWithOffset,
  isoDateIn,
  longDate,
  shopDate,
  shopDayMonth,
  shopTime,
} from "./dates";

describe("shopDate", () => {
  // 19:00 UTC on 1 Dec is 00:30 on 2 Dec in India.
  const lateUtc = new Date("2026-12-01T19:00:00Z");

  it("uses the shop's time zone, not UTC", () => {
    expect(shopDate("Asia/Kolkata", lateUtc).iso).toBe("2026-12-02");
    expect(shopDate("UTC", lateUtc).iso).toBe("2026-12-01");
  });
  it("falls back to the device zone for an unknown zone", () => {
    expect(shopDate("Mars/Olympus", lateUtc).iso).toMatch(
      /^\d{4}-\d{2}-\d{2}$/,
    );
    expect(shopDate("", lateUtc).iso).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });
});

describe("dateStamp", () => {
  it.each([
    [{ iso: "2026-12-02", year: 2026, month: 12, day: 2 }, "02 · XII · 2026"],
    [{ iso: "2026-01-30", year: 2026, month: 1, day: 30 }, "30 · I · 2026"],
    [{ iso: "2026-04-09", year: 2026, month: 4, day: 9 }, "09 · IV · 2026"],
  ])("writes %o as %s", (d, text) => {
    expect(dateStamp(d)).toBe(text);
  });
});

describe("longDate", () => {
  const d = { iso: "2026-12-02", year: 2026, month: 12, day: 2 };
  it("writes the date out in the UI language", () => {
    expect(longDate(d, "en-IN")).toContain("December");
    expect(longDate(d, "en-IN")).toContain("2026");
    expect(longDate(d, "bn-IN")).not.toContain("December");
  });
  it("survives a language Intl does not know", () => {
    expect(longDate(d, "xx-invalid-@@")).toContain("2026");
  });
});

describe("isoDateIn / shopTime", () => {
  const ts = "2026-12-01T19:12:00Z"; // 00:42 on 2 Dec in India
  it("dates a timestamp in the shop's zone", () => {
    expect(isoDateIn(ts, "Asia/Kolkata")).toBe("2026-12-02");
    expect(isoDateIn(ts, "UTC")).toBe("2026-12-01");
    expect(isoDateIn("", "Asia/Kolkata")).toBeNull();
    expect(isoDateIn("not a date", "Asia/Kolkata")).toBeNull();
  });
  it("writes the clock time in the shop's zone", () => {
    expect(shopTime(ts, "Asia/Kolkata", "en-IN")).toBe("00:42");
    expect(shopTime("", "Asia/Kolkata", "en-IN")).toBe("");
    expect(shopTime(ts, "Asia/Kolkata", "bn-IN")).toBe("00:42");
    expect(shopTime(ts, "Mars/Olympus", "en-IN")).not.toBe("");
  });
});

describe("shopDayMonth", () => {
  it("writes the shop-zone day and month, or nothing", () => {
    expect(shopDayMonth("2026-12-01T19:12:00Z", "Asia/Kolkata")).toBe("02/12");
    expect(shopDayMonth("", "Asia/Kolkata")).toBe("");
  });
});

describe("isoWithOffset", () => {
  const at = new Date("2026-12-02T19:00:00Z"); // 00:30 on 3 Dec in India
  it("writes the shop's local time with its offset, so the backend files the right day", () => {
    expect(isoWithOffset(at, "Asia/Kolkata")).toBe("2026-12-03T00:30:00+05:30");
    expect(isoWithOffset(at, "UTC")).toBe("2026-12-02T19:00:00+00:00");
    // The same instant, whatever zone it is written in.
    expect(Date.parse(isoWithOffset(at, "Asia/Kolkata"))).toBe(at.getTime());
  });
  it("falls back to the device zone for an unknown zone", () => {
    expect(Date.parse(isoWithOffset(at, "Mars/Olympus"))).toBe(at.getTime());
  });
});

describe("formatDay", () => {
  it("writes a calendar date short, in the UI language", () => {
    expect(formatDay("2026-12-01", "en-IN")).toBe("1 Dec");
    expect(formatDay("2026-12-01", "bn-IN")).not.toBe("1 Dec");
    expect(formatDay("2026-12-01", "bn-IN")).toMatch(/^1\D/); // Latin digits
    expect(formatDay("nope", "en-IN")).toBe("nope");
  });
});
