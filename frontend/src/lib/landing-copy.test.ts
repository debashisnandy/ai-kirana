import { describe, expect, it } from "vitest";
import { DICTS, UI_LANGUAGES } from "./i18n";
import { landingCopy } from "./landing-copy";

const EN = landingCopy["en-IN"];
const EN_KEYS = Object.keys(EN).sort();
const LANG_CODES = UI_LANGUAGES.map((l) => l.code);

const BANNED_TECH_WORDS = [
  "gemini",
  "google",
  "vertex",
  "cloud",
  "gke",
  "kubernetes",
  "k8s",
  "docker",
  "llm",
  "gpt",
  "openai",
  "sarvam",
  "firebase",
  "pub/sub",
  "pubsub",
  "graphql",
  "api",
  "sdk",
  "machine learning",
  "neural",
  "speech-to-text",
  "stt",
  "transcription engine",
  "model",
  "algorithm",
  "server",
  "database",
  "postgres",
  "sql",
  "powered by",
];

function placeholders(text: string): string[] {
  return [...text.matchAll(/\{[^}]+\}/g)].map((m) => m[0]).sort();
}

describe("landingCopy", () => {
  it("covers every UI language with the exact English key set and non-empty values", () => {
    expect(Object.keys(landingCopy).sort()).toEqual([...LANG_CODES].sort());
    for (const code of LANG_CODES) {
      const dict = landingCopy[code];
      expect(Object.keys(dict).sort(), code).toEqual(EN_KEYS);
      for (const key of EN_KEYS) {
        expect(dict[key].trim().length, `${code}:${key}`).toBeGreaterThan(0);
        // Also merged into DICTS for runtime lookup.
        expect(DICTS[code][key], `DICTS ${code}:${key}`).toBe(dict[key]);
      }
    }
  });

  it("preserves every placeholder in every translation", () => {
    for (const code of LANG_CODES) {
      for (const key of EN_KEYS) {
        expect(placeholders(landingCopy[code][key]), `${code}:${key}`).toEqual(
          placeholders(EN[key]),
        );
      }
    }
  });

  it("translates at least 90% of values for every non-English language", () => {
    for (const code of LANG_CODES.filter((c) => c !== "en-IN")) {
      const dict = landingCopy[code];
      const different = EN_KEYS.filter((k) => dict[k] !== EN[k]).length;
      const ratio = different / EN_KEYS.length;
      expect(ratio, `${code} translated ratio`).toBeGreaterThanOrEqual(0.9);
    }
  });

  it("contains no technology words and no standalone AI outside 'Galla AI'", () => {
    const patterns = BANNED_TECH_WORDS.map(
      (w) =>
        new RegExp(`\\b${w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\b`, "i"),
    );
    for (const code of LANG_CODES) {
      for (const [key, value] of Object.entries(landingCopy[code])) {
        for (const rx of patterns) {
          expect(rx.test(value), `${code}:${key} matched ${rx}`).toBe(false);
        }
        const withoutBrand = value.replaceAll("Galla AI", "");
        expect(
          /\bai\b/i.test(withoutBrand),
          `${code}:${key} has AI outside 'Galla AI': ${value}`,
        ).toBe(false);
      }
    }
  });

  it("contains no invented digits in English copy", () => {
    const ALLOWED_DIGIT_KEYS: Record<string, string[]> = {
      "landing.benefits.ask.body": ["500"],
      "landing.languages.body": ["12"],
      "landing.footer.rights": ["2026"],
    };
    for (const [key, value] of Object.entries(EN)) {
      const digits = value.match(/\d+/g) ?? [];
      expect(digits, key).toEqual(ALLOWED_DIGIT_KEYS[key] ?? []);
    }
  });
});
