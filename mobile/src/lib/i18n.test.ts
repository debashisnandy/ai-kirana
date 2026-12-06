/**
 * i18n tests (guide §6/§9.3.3): shipped languages, exact web wording,
 * interpolation, fallback. Must never: pass with a reworded web string.
 */
import { DICTS, SHIPPED_LANGUAGES, translate } from "./i18n";

// Protects: only en-IN/bn-IN/hi-IN ship; DEFAULT_LANGUAGE is en-IN.
describe("shipped languages", () => {
  it("ships exactly en-IN, bn-IN, hi-IN", () => {
    expect(SHIPPED_LANGUAGES.map((l) => l.code)).toEqual([
      "en-IN",
      "bn-IN",
      "hi-IN",
    ]);
    expect(Object.keys(DICTS).sort()).toEqual(["bn-IN", "en-IN", "hi-IN"]);
  });

  // Protects: new mobile keys exist in all three shipped languages.
  it.each(["nav.review", "amount.unclear", "device.pause", "device.resume"])(
    "new key %s exists in en/bn/hi",
    (key) => {
      expect(DICTS["en-IN"]?.[key]).toBeTruthy();
      expect(DICTS["bn-IN"]?.[key]).toBeTruthy();
      expect(DICTS["hi-IN"]?.[key]).toBeTruthy();
    },
  );
  it("amount.unclear is the contract wording in English", () => {
    expect(translate("en-IN", "amount.unclear")).toBe("amount unclear");
  });
});

// Protects: copied keys keep the web's exact wording (spot parity).
describe("web wording parity (spot)", () => {
  it.each([
    ["en-IN", "nav.today", "Today"],
    ["bn-IN", "nav.today", "আজ"],
    ["hi-IN", "nav.today", "आज"],
    ["en-IN", "device.chunk.uploaded", "Stored"],
    ["bn-IN", "device.chunk.uploaded", "জমা হয়েছে"],
    ["en-IN", "device.chunk.failed", "Not stored"],
    ["en-IN", "common.confirm", "Confirm"],
    ["bn-IN", "khata.reviewTitle", "যাচাই দরকার"],
    ["en-IN", "login.google", "Continue with Google"],
  ])("translate(%s, %s) → %s", (lang, key, want) => {
    expect(translate(lang, key)).toBe(want);
  });
});

// Protects: t(key, vars) interpolates {name} like the web.
describe("translate", () => {
  it.each([
    [
      "en-IN",
      "process.result",
      { state: "DONE", message: "ok" },
      "Processing DONE: ok",
    ],
    ["en-IN", "device.chunksEvery", { sec: 30 }, "Chunks every 30s (30–60s)"],
    ["bn-IN", "dash.asked", { count: 3 }, "3 বার চেয়েছে"],
  ])("interpolates %s %s", (lang, key, vars, want) => {
    expect(translate(lang, key, vars as Record<string, string | number>)).toBe(
      want,
    );
  });

  // Protects: unknown language/key fall back (en, then the key itself).
  it("falls back to en, then to the key", () => {
    expect(translate("xx-XX", "nav.today")).toBe("Today");
    expect(translate("en-IN", "no.such.key")).toBe("no.such.key");
  });
});
