/**
 * QA B1 executable tests (qa/p4/test-plan.md). Protects: guide §3 design-system
 * contracts and §9.3 guards 1, 2 and 4 for the B1 scope.
 * Must never: fix product code, or silently skip a missing parity source.
 */
import * as fs from "fs";
import * as path from "path";
import {
  border,
  color,
  fs as fsScale,
  ledgerMargin,
  motion,
  radius,
  shadow,
  space,
  tap,
} from "./tokens";
import { hardShadow, inkBox } from "./shadow";
import { font, scriptOf, FONT_FAMILIES } from "./fonts";
import { DECORATIVE } from "./decorative";
import { Icon, PATHS } from "../components/ui/Icon";

const MOBILE_ROOT = path.join(__dirname, "..", "..");
const TOKENS_CSS = path.join(
  MOBILE_ROOT,
  "..",
  "frontend",
  "src",
  "design",
  "tokens.css",
);

/** Normalises #444 to #444444 so web/mobile hex compare equal. */
function normHex(hex: string): string {
  const h = hex.toLowerCase();
  if (h.length === 4) return `#${h[1]}${h[1]}${h[2]}${h[2]}${h[3]}${h[3]}`;
  return h;
}

/** Parses `--name: value;` declarations from tokens.css. */
function cssVars(css: string): Map<string, string> {
  const vars = new Map<string, string>();
  for (const m of css.matchAll(/--([a-z0-9-]+):\s*([^;]+);/g)) {
    if (m[1] && m[2] && !vars.has(m[1])) vars.set(m[1], m[2].trim());
  }
  return vars;
}

describe("B1 token parity with frontend tokens.css (B1-D1, B1-N8)", () => {
  const css = fs.readFileSync(TOKENS_CSS, "utf8");
  const vars = cssVars(css);

  // Protects: every semantic colour resolves to the same web primitive hex.
  it("semantic colours equal web primitives", () => {
    const kebabToCamel = (s: string): string =>
      s.replace(/-([a-z])/g, (_, c: string) => c.toUpperCase());
    const seen: string[] = [];
    for (const [name, value] of vars) {
      if (!name.startsWith("color-")) continue;
      const ref = /^var\(--([a-z0-9-]+)\)$/.exec(value);
      expect(ref).not.toBeNull();
      const primitive = vars.get(ref?.[1] ?? "");
      expect(primitive).toBeDefined();
      const key = kebabToCamel(
        name.slice("color-".length),
      ) as keyof typeof color;
      expect(normHex(color[key])).toBe(normHex(primitive ?? ""));
      seen.push(name);
    }
    expect(seen.length).toBe(24);
    expect(Object.keys(color)).toHaveLength(24);
  });

  // Protects: numeric scales equal CSS px / rem x16 / ms values exactly.
  it("scales equal web CSS values", () => {
    const px = (name: string): number => parseFloat(vars.get(name) ?? "NaN");
    for (const [k, v] of Object.entries(space))
      expect(px(`space-${k}`)).toBe(v);
    expect(px("radius-sm")).toBe(radius.sm);
    expect(px("radius-md")).toBe(radius.md);
    expect(px("radius-lg")).toBe(radius.lg);
    expect(px("radius-pill")).toBe(radius.pill);
    expect(px("border-w")).toBe(border.w);
    expect(px("border-w-thin")).toBe(border.thin);
    for (const [k, v] of Object.entries(fsScale))
      expect(parseFloat(vars.get(`fs-${k}`) ?? "NaN") * 16).toBe(v);
    expect(px("tap-min")).toBe(tap.min);
    expect(px("tap-sm")).toBe(tap.sm);
    expect(css).toContain("--ledger-margin: max(56px");
    expect(ledgerMargin).toBe(56);
    expect(css).toContain("--shadow-hard-sm: 3px 3px 0");
    expect(css).toContain("--shadow-hard-md: 4px 4px 0");
    expect(css).toContain("--shadow-hard-lg: 8px 8px 0");
    expect(shadow).toEqual({ sm: 3, md: 4, lg: 8 });
    expect(parseFloat(vars.get("motion-press") ?? "NaN")).toBe(motion.press);
    expect(parseFloat(vars.get("motion-state") ?? "NaN")).toBe(motion.state);
    expect(parseFloat(vars.get("motion-enter") ?? "NaN")).toBe(motion.enter);
    expect(parseFloat(vars.get("motion-modal") ?? "NaN")).toBe(motion.modal);
    expect(parseFloat(vars.get("motion-toast") ?? "NaN")).toBe(motion.toast);
    expect(parseFloat(vars.get("motion-loop-pulse") ?? "NaN") * 1000).toBe(
      motion.loopPulse,
    );
    expect(parseFloat(vars.get("motion-loop-wave") ?? "NaN") * 1000).toBe(
      motion.loopWave,
    );
    expect(css).toContain("cubic-bezier(0.23, 1, 0.32, 1)");
    expect(motion.easeOut).toEqual([0.23, 1, 0.32, 1]);
  });
});

describe("B1 hard shadow and ink box (B1-D2)", () => {
  // Protects: hard shadow is a solid 0-blur ink offset at every size.
  it("hardShadow builds exact 0-blur strings", () => {
    expect(hardShadow("sm")).toEqual({
      boxShadow: "3px 3px 0px 0px #121212",
    });
    expect(hardShadow("md")).toEqual({
      boxShadow: "4px 4px 0px 0px #121212",
    });
    expect(hardShadow("lg")).toEqual({
      boxShadow: "8px 8px 0px 0px #121212",
    });
  });

  // Protects: inkBox keeps the unrounded 2.5 border and md radius.
  it("inkBox combines border, radius and shadow", () => {
    expect(inkBox()).toEqual({
      borderWidth: 2.5,
      borderColor: "#121212",
      borderRadius: 12,
      boxShadow: "4px 4px 0px 0px #121212",
    });
    expect(inkBox("sm").boxShadow).toBe("3px 3px 0px 0px #121212");
    expect(inkBox("lg").boxShadow).toBe("8px 8px 0px 0px #121212");
  });
});

describe("B1 fonts (B1-D3, B1-D4, B1-N1, B1-N2, B1-N3)", () => {
  // Protects: loaded weights resolve to registered families per role/script.
  it("font returns registered families for loaded weights", () => {
    expect(font("body", 500)).toBe("BricolageGrotesque_500Medium");
    expect(font("body", 600)).toBe("BricolageGrotesque_600SemiBold");
    expect(font("body", 700)).toBe("BricolageGrotesque_700Bold");
    expect(font("display", 800)).toBe("BricolageGrotesque_800ExtraBold");
    expect(font("mono", 600)).toBe("IBMPlexMono_600SemiBold");
    expect(font("bangla", 400)).toBe("TiroBangla_400Regular");
    expect(font("indic", 400, "bengali")).toBe("HindSiliguri_400Regular");
    expect(font("indic", 700, "bengali")).toBe("HindSiliguri_700Bold");
    expect(font("indic", 400, "devanagari")).toBe(
      "NotoSansDevanagari_400Regular",
    );
    expect(font("indic", 700, "devanagari")).toBe("NotoSansDevanagari_700Bold");
    expect(font("indic", 400, "latin")).toBe("BricolageGrotesque_500Medium");
  });

  // Protects: every family font() can return is loaded by FONT_MAP.
  // fonts-loader.ts pulls in expo-font, so its keys are read from source.
  it("FONT_MAP keys equal FONT_FAMILIES", () => {
    const loader = fs.readFileSync(
      path.join(__dirname, "fonts-loader.ts"),
      "utf8",
    );
    const block = /FONT_MAP = \{([^}]+)\}/.exec(loader)?.[1] ?? "";
    const keys = [...block.matchAll(/^\s*([A-Za-z0-9_]+),/gm)].map(
      (m) => m[1] ?? "",
    );
    expect(keys.sort()).toEqual([...FONT_FAMILIES].sort());
  });

  // Protects: unsupported weights snap to a loaded family, never invent one.
  it("font snaps unsupported weights to loaded families", () => {
    expect(font("body", 400)).toBe("BricolageGrotesque_500Medium");
    expect(font("mono", 800)).toBe("IBMPlexMono_600SemiBold");
    expect(font("bangla", 700)).toBe("TiroBangla_400Regular");
    expect(FONT_FAMILIES).toContain(font("body", 400));
    expect(FONT_FAMILIES).toContain(font("mono", 800));
  });

  // Protects: scriptOf handles empty, digit, rupee and mixed text honestly.
  it("scriptOf never throws on edge text", () => {
    expect(scriptOf("")).toBe("latin");
    expect(scriptOf("12345")).toBe("latin");
    expect(scriptOf("₹450")).toBe("latin");
    expect(scriptOf("Suresh সুরেশ")).toBe("bengali");
    expect(scriptOf("Suresh सुरेश")).toBe("devanagari");
    expect(scriptOf("😀সুরেশ")).toBe("bengali");
  });

  // Protects: Unicode block boundaries classify exactly, neighbours do not.
  it("scriptOf respects block boundaries", () => {
    expect(scriptOf(String.fromCodePoint(0x0900))).toBe("devanagari");
    expect(scriptOf(String.fromCodePoint(0x097f))).toBe("devanagari");
    expect(scriptOf(String.fromCodePoint(0x0980))).toBe("bengali");
    expect(scriptOf(String.fromCodePoint(0x09ff))).toBe("bengali");
    expect(scriptOf(String.fromCodePoint(0x08ff))).toBe("latin");
    expect(scriptOf(String.fromCodePoint(0x0a00))).toBe("latin");
  });
});

describe("B1 decorative and icon parity (B1-D5)", () => {
  // Protects: decorative Bangla stays verbatim from the web file.
  it("DECORATIVE equals the web copy", () => {
    expect(DECORATIVE).toEqual({
      haalKhata: "হালখাতা",
      khata: "খাতা",
      paid: "জমা",
      dayClosed: "আজকের হিসাব",
      todaysKhata: "আজকের খাতা",
    });
  });

  // Protects: all 20 icon paths match the web icon set path-for-path.
  it("PATHS equals the web icon set", () => {
    expect(PATHS).toEqual({
      home: ["M3 11 12 4l9 7", "M6 10v9h12v-9"],
      mic: [
        "M12 3v10",
        "M8 10a4 4 0 0 0 8 0V6a4 4 0 0 0-8 0v4Z",
        "M5 11a7 7 0 0 0 14 0",
        "M12 18v3",
      ],
      book: [
        "M5 3h13a1 1 0 0 1 1 1v16H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2Z",
        "M8 3v17",
      ],
      khata: [
        "M5 3h13a1 1 0 0 1 1 1v16H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2Z",
        "M8 3v17",
      ],
      cart: [
        "M3 4h2l2 11h10l2-7H7",
        "M9 20a1 1 0 1 0 0 .1",
        "M17 20a1 1 0 1 0 0 .1",
      ],
      demand: [
        "M3 4h2l2 11h10l2-7H7",
        "M9 20a1 1 0 1 0 0 .1",
        "M17 20a1 1 0 1 0 0 .1",
      ],
      chat: ["M4 5h16v11H9l-5 4V5Z"],
      chart: ["M4 20V10", "M10 20V4", "M16 20v-8", "M22 20H2"],
      reports: ["M4 20V10", "M10 20V4", "M16 20v-8", "M22 20H2"],
      settings: [
        "M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6Z",
        "M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M19.1 4.9 17 7M7 17l-2.1 2.1",
      ],
      logout: ["M9 21H4V3h5", "M16 17l5-5-5-5", "M21 12H9"],
      check: ["M4 12l5 5L20 6"],
      alert: ["M12 3 2 21h20L12 3Z", "M12 10v5", "M12 18.5v.1"],
      info: ["M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18Z", "M12 11v5", "M12 7.5v.1"],
      close: ["M5 5l14 14M19 5 5 19"],
      spinner: ["M12 3a9 9 0 1 0 9 9"],
      play: ["M7 5l12 7-12 7V5Z"],
      more: [
        "M4 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0",
        "M11 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0",
        "M18 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0",
      ],
      spark: ["M12 3l2 5 5 2-5 2-2 5-2-5-5-2 5-2Z"],
      copy: ["M9 9h11v11H9Z", "M5 15H4V4h11v1"],
    });
    expect(Object.keys(PATHS)).toHaveLength(20);
  });

  // Protects: Icon renders stroke-only 24-viewBox svg at token sizes.
  it("Icon element uses 24 viewBox, stroke 2 and size scale", () => {
    const el = Icon({ name: "check", size: "sm" });
    expect(el.props.width).toBe(16);
    expect(el.props.height).toBe(16);
    expect(el.props.viewBox).toBe("0 0 24 24");
    expect(el.props.fill).toBe("none");
    expect(el.props.strokeWidth).toBe(2);
    expect(el.props.strokeLinecap).toBe("round");
    expect(el.props.strokeLinejoin).toBe("round");
    expect(el.props.accessibilityElementsHidden).toBe(true);
    const labelled = Icon({ name: "mic", label: "Record", size: "lg" });
    expect(labelled.props.width).toBe(28);
    expect(labelled.props.accessibilityElementsHidden).toBe(false);
    expect(labelled.props.accessibilityLabel).toBe("Record");
    const children = labelled.props.children as { props: { d: string } }[];
    expect(children.map((c) => c.props.d)).toEqual(PATHS.mic);
  });
});

describe("B1 no-raw-values and env guards (B1-N5, B1-N9, §9.3 guard 2)", () => {
  /** Lists .ts/.tsx sources under a dir, skipping tests and node_modules. */
  function sources(dir: string): string[] {
    const out: string[] = [];
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        if (entry.name !== "node_modules") out.push(...sources(full));
      } else if (
        /\.(ts|tsx)$/.test(entry.name) &&
        !/\.test\.(ts|tsx)$/.test(entry.name)
      ) {
        out.push(full);
      }
    }
    return out;
  }

  // Protects: no raw colour or guarded numeric literal outside src/design.
  it("no raw literals outside src/design", () => {
    const files = [
      ...sources(path.join(MOBILE_ROOT, "app")),
      ...sources(path.join(MOBILE_ROOT, "src")),
    ].filter((f) => !f.includes(`${path.sep}design${path.sep}`));
    expect(files.length).toBeGreaterThan(0);
    const offenders: string[] = [];
    for (const file of files) {
      const text = fs.readFileSync(file, "utf8");
      if (/#[0-9a-fA-F]{6}\b|#[0-9a-fA-F]{3}\b|rgb\(/.test(text))
        offenders.push(`${file}: colour literal`);
      if (/\belevation\s*:/.test(text)) offenders.push(`${file}: elevation`);
      if (/\.m4a/.test(text)) offenders.push(`${file}: .m4a`);
      if (
        /(fontSize|borderRadius|borderWidth|margin[A-Za-z]*|padding[A-Za-z]*)\s*:\s*-?\d/.test(
          text,
        )
      )
        offenders.push(`${file}: numeric style literal`);
    }
    expect(offenders).toEqual([]);
  });

  // Protects: env is read once in app.config.ts, never under app/ or src/.
  it("no process.env reads under app or src", () => {
    const files = [
      ...sources(path.join(MOBILE_ROOT, "app")),
      ...sources(path.join(MOBILE_ROOT, "src")),
    ];
    const offenders = files.filter((f) =>
      /process\.env\s*(\.|\[)/.test(fs.readFileSync(f, "utf8")),
    );
    expect(offenders).toEqual([]);
  });
});
