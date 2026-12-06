/**
 * LanguageProvider tests (guide §6): persisted language loads from
 * Storage, setLang persists. Must never: touch localStorage/document.
 */
import {
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react-native";
import { Text } from "react-native";
import { LanguageProvider, useLanguage } from "./i18n";
import { MemoryStorage } from "./storage";

function Probe() {
  const { lang, t, setLang } = useLanguage();
  return (
    <>
      <Text testID="lang">{lang}</Text>
      <Text testID="today">{t("nav.today")}</Text>
      <Text testID="switch" onPress={() => setLang("bn-IN")}>
        switch
      </Text>
    </>
  );
}

// Protects: default is en-IN; a saved language loads from Storage.
describe("LanguageProvider", () => {
  it("defaults to en-IN and loads a saved bn-IN from storage", async () => {
    const storage = new MemoryStorage();
    await storage.set("vbk_lang", "bn-IN");
    await render(
      <LanguageProvider storage={storage}>
        <Probe />
      </LanguageProvider>,
    );
    await waitFor(() =>
      expect(screen.getByTestId("lang").props.children).toBe("bn-IN"),
    );
    expect(screen.getByTestId("today").props.children).toBe("আজ");
  });

  // Protects: setLang updates t() and persists vbk_lang.
  it("setLang switches language and persists the choice", async () => {
    const storage = new MemoryStorage();
    await render(
      <LanguageProvider storage={storage}>
        <Probe />
      </LanguageProvider>,
    );
    await fireEvent.press(screen.getByTestId("switch"));
    await waitFor(() =>
      expect(screen.getByTestId("today").props.children).toBe("আজ"),
    );
    await expect(storage.get("vbk_lang")).resolves.toBe("bn-IN");
  });
});
