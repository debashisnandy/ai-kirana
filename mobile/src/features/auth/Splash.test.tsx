/**
 * Splash tests (v3 P8). Protects: the English wordmark in every language, the translated
 * "checking" label, and that a hidden splash is removed (it never blocks the app).
 */
import { render, screen, waitFor } from "@testing-library/react-native";
import fs from "fs";
import path from "path";
import React from "react";
import { APP_NAME } from "../../components/ui/AppLogo";
import { color } from "../../design/tokens";
import { LanguageProvider } from "../../lib/i18n";
import { MemoryStorage } from "../../lib/storage";
import { Splash } from "./Splash";

async function show(lang: string, visible = true) {
  const storage = new MemoryStorage();
  await storage.set("vbk_lang", lang);
  const ui = (v: boolean) => (
    <LanguageProvider storage={storage}>
      <Splash visible={v} />
    </LanguageProvider>
  );
  const view = await render(ui(visible));
  return { rerender: (v: boolean) => view.rerender(ui(v)) };
}

describe("Splash", () => {
  it("keeps the English name and translates the rest (Bengali)", async () => {
    await show("bn-IN");
    await screen.findByLabelText("আপনার সাইন-ইন দেখা হচ্ছে…");
    expect(APP_NAME).toBe("Voice Book Keeper");
    expect(screen.getByText("Voice Book Keeper")).toBeTruthy();
    expect(screen.getByText("আপনার দোকানের ভয়েস খাতা সহকারী")).toBeTruthy();
  });

  it("Hindi label", async () => {
    await show("hi-IN");
    await screen.findByLabelText("आपका साइन-इन जाँचा जा रहा है…");
  });

  it("is busy while visible, and removed once hidden", async () => {
    const s = await show("en-IN");
    expect(screen.getByTestId("splash").props.accessibilityState).toEqual({
      busy: true,
    });
    await s.rerender(false);
    await waitFor(() => expect(screen.queryByTestId("splash")).toBeNull());
  });
});

// Protects: the native start screen (before JS runs) has the in-app splash's colour.
it("native splash background is color.binding", () => {
  const cfg = fs.readFileSync(
    path.join(__dirname, "..", "..", "..", "app.config.ts"),
    "utf8",
  );
  const m =
    /"expo-splash-screen",\s*\{\s*backgroundColor:\s*"(#[0-9a-fA-F]{6})"/.exec(
      cfg,
    );
  expect(m?.[1]?.toLowerCase()).toBe(color.binding.toLowerCase());
});
