import { describe, expect, it } from "vitest";
import { dateStamp, longDate, shopDate } from "./dates";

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
