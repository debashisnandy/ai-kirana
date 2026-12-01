import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { LanguageProvider, useLanguage } from "./i18n";

describe("LanguageProvider", () => {
  it("changes language, the document and storage", () => {
    const { result } = renderHook(useLanguage, { wrapper: LanguageProvider });
    act(() => result.current.setLang("bn-IN"));
    expect(result.current.t("nav.khata")).toBe("খাতা");
    expect(document.documentElement.lang).toBe("bn");
    expect(localStorage.getItem("vbk_lang")).toBe("bn-IN");
  });
  it("gives consumers the same value until the language changes", () => {
    const { result, rerender } = renderHook(useLanguage, {
      wrapper: LanguageProvider,
    });
    const before = result.current;
    rerender();
    expect(result.current).toBe(before);
    act(() => result.current.setLang("bn-IN"));
    expect(result.current).not.toBe(before);
    expect(result.current.setLang).toBe(before.setLang);
  });
  it("fills in variables and falls back to English, then to the key", () => {
    localStorage.setItem("vbk_lang", "unknown");
    const { result } = renderHook(useLanguage, { wrapper: LanguageProvider });
    expect(result.current.t("device.chunksEvery", { sec: 45 })).toContain(
      "45s",
    );
    expect(result.current.t("no.such.key")).toBe("no.such.key");
  });
});
