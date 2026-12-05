/**
 * Parity guards (guide §9.3). Responsibility: fail the build when mobile
 * drifts from the web design/i18n sources mounted read-only in Docker.
 * Must never: silently skip a missing source, or reword a web string.
 */
import * as fs from "fs";
import * as path from "path";
import { DICTS } from "../lib/i18n";
import { DECORATIVE } from "./decorative";

const ROOT = path.join(__dirname, "..", "..");
const WEB = path.join(ROOT, "..", "frontend", "src");

/** Normalises #444 to #444444 for hex comparison. */
function normHex(hex: string): string {
  const h = hex.toLowerCase();
  return h.length === 4 ? `#${h[1]}${h[1]}${h[2]}${h[2]}${h[3]}${h[3]}` : h;
}

/** Extracts "key": "value" pairs from a `const <name>: Dict = { ... };` block. */
function webDict(file: string, name: string): Record<string, string> {
  const start = file.indexOf(`const ${name}: Dict = {`);
  expect(start).toBeGreaterThanOrEqual(0);
  const end = file.indexOf("\n};", start);
  const block = file.slice(start, end);
  const out: Record<string, string> = {};
  for (const m of block.matchAll(
    /"((?:[^"\\]|\\.)+)":\s*"((?:[^"\\]|\\.)*)"/g,
  )) {
    out[JSON.parse(`"${m[1]}"`) as string] = JSON.parse(`"${m[2]}"`) as string;
  }
  return out;
}

describe("§9.3.1 token parity — every primitive hex", () => {
  // Protects: no mobile primitive hex drifts from tokens.css.
  it("mobile tokens.ts hex set equals web primitive hex set", () => {
    const css = fs.readFileSync(path.join(WEB, "design", "tokens.css"), "utf8");
    const names = [
      "red-700",
      "red-600",
      "red-100",
      "red-50",
      "haldi-400",
      "haldi-100",
      "leaf-600",
      "leaf-200",
      "leaf-100",
      "sky-200",
      "pink-200",
      "ink-900",
      "ink-600",
      "ink-500",
      "paper-0",
      "paper-50",
      "paper-total",
      "rule-200",
    ];
    const webHex = names.map((n) => {
      const m = new RegExp(`--${n}:\\s*(#[0-9a-fA-F]+);`).exec(css);
      expect(m).not.toBeNull();
      return normHex(m?.[1] ?? "");
    });
    const mobileSrc = fs.readFileSync(
      path.join(ROOT, "src", "design", "tokens.ts"),
      "utf8",
    );
    const mobileHex = [...mobileSrc.matchAll(/#[0-9a-fA-F]{3,6}\b/g)].map((m) =>
      normHex(m[0]),
    );
    expect(new Set(mobileHex)).toEqual(new Set(webHex));
    expect(webHex).toHaveLength(18);
  });
});

describe("§9.3.3 i18n parity — shared keys identical to web", () => {
  const webFile = fs.readFileSync(path.join(WEB, "lib", "i18n.tsx"), "utf8");
  const web: Record<string, Record<string, string>> = {
    "en-IN": webDict(webFile, "en"),
    "bn-IN": webDict(webFile, "bn"),
    "hi-IN": webDict(webFile, "hi"),
  };

  // Protects: every shared en/bn/hi key keeps the web's exact string.
  it.each(["en-IN", "bn-IN", "hi-IN"])(
    "%s shared keys match web verbatim",
    (lang) => {
      expect(Object.keys(web[lang] ?? {}).length).toBeGreaterThan(50);
      let shared = 0;
      for (const [key, value] of Object.entries(web[lang] ?? {})) {
        const mobile = DICTS[lang]?.[key];
        if (mobile !== undefined) {
          expect(mobile).toBe(value);
          shared += 1;
        }
      }
      expect(shared).toBeGreaterThan(50);
    },
  );
});

describe("§9.3.4 decorative parity — file-verbatim", () => {
  // Protects: DECORATIVE equals the web decorative.ts values.
  it("matches frontend/src/design/decorative.ts", () => {
    const webFile = fs.readFileSync(
      path.join(WEB, "design", "decorative.ts"),
      "utf8",
    );
    const parsed: Record<string, string> = {};
    for (const m of webFile.matchAll(/(\w+):\s*"((?:[^"\\]|\\.)*)"/g)) {
      parsed[m[1] ?? ""] = JSON.parse(`"${m[2]}"`) as string;
    }
    expect(DECORATIVE).toEqual(parsed);
  });
});
