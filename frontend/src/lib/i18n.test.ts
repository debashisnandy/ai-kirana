import { describe, expect, it } from "vitest";
import { DEFAULT_LANGUAGE, DICTS } from "./i18n";

describe("i18n dictionaries", () => {
  it("defaults to English", () => {
    expect(DEFAULT_LANGUAGE).toBe("en-IN");
    expect(DICTS["en-IN"]["nav.dashboard"]).toBe("Dashboard");
    expect(DICTS["en-IN"]["login.google"]).toBe("Continue with Google");
  });
  it("translates whole-page chrome to Bengali when selected", () => {
    expect(DICTS["bn-IN"]["nav.dashboard"]).toBe("ড্যাশবোর্ড");
    expect(DICTS["bn-IN"]["dash.title"]).toBe("ড্যাশবোর্ড");
    expect(DICTS["bn-IN"]["settings.save"]).not.toBe(
      DICTS["en-IN"]["settings.save"],
    );
  });
  it("translates to Hindi and Tamil when selected", () => {
    expect(DICTS["hi-IN"]["nav.khata"]).toBe("खाता");
    expect(DICTS["ta-IN"]["nav.khata"]).toBe("கணக்கு");
  });
  it("has no Bengali in the English dictionary", () => {
    const bengali = /[\u0980-\u09FF]/;
    for (const v of Object.values(DICTS["en-IN"]))
      expect(bengali.test(v)).toBe(false);
  });
  it("every language has nav + login keys", () => {
    for (const [code, d] of Object.entries(DICTS)) {
      expect(d["nav.dashboard"], code).toBeTruthy();
      expect(d["login.google"], code).toBeTruthy();
    }
  });
  it("has labeled email sign-in in every language", () => {
    for (const [code, d] of Object.entries(DICTS))
      for (const key of ["login.email", "login.password", "login.emailSignIn"])
        expect(d[key], code).toBeTruthy();
  });
  it("translates every sign-in and set-up string to Bengali and Hindi", () => {
    const keys = Object.keys(DICTS["en-IN"]).filter(
      (k) =>
        /^(login|register)\./.test(k) || /^settings\.(shopId|copy)/.test(k),
    );
    expect(keys.length).toBeGreaterThan(15);
    for (const code of ["bn-IN", "hi-IN"])
      for (const k of keys.filter((k) => k !== "login.noToken"))
        expect(DICTS[code][k], `${code} ${k}`).toBeTruthy();
  });
});
