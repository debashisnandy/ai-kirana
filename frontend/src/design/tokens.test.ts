import { createHash } from "node:crypto";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import postcss from "postcss";
import { describe, expect, it } from "vitest";
import { lintStyles } from "../testing/lint-styles";
import { DECORATIVE } from "./decorative";

const SRC = fileURLToPath(new URL("..", import.meta.url));
const PUBLIC = join(SRC, "../public");
const DESIGN = join(SRC, "design");
const read = (p: string) => readFileSync(join(SRC, p), "utf8");
const tokens = postcss.parse(read("design/tokens.css"));
const PALETTE = /^--(red|haldi|leaf|sky|pink|ink|paper|rule)-/;

const values = new Map<string, string>();
tokens.walkDecls(/^--/, (d) => {
  if (!values.has(d.prop)) values.set(d.prop, d.value);
});
const known = new Set(values.keys());
const primitives = new Set([...known].filter((t) => PALETTE.test(t)));
const lint = (source: string) =>
  lintStyles(source, { known, primitives, loadPaths: [DESIGN] });

// Everything except tokens.css itself and the legacy stylesheets (gone in Phase 6).
const sheets = readdirSync(SRC, { recursive: true, encoding: "utf8" })
  .map((f) => f.replaceAll("\\", "/"))
  .filter((f) => /\.(css|scss)$/.test(f))
  .filter((f) => f !== "design/tokens.css" && !f.startsWith("styles/"));

describe("token lint", () => {
  it.each([
    [".a { color: #fff } .b { top: 0; }"],
    [".a { color: #FFFFFF80; }"],
    ["@mixin m($c: #fff) { color: $c; } .a { @include m; }"],
    ["@function f($c: #fff) { @return $c; } .a { color: f(); }"],
    [
      "@mixin m($c) { color: $c; @content; } .a { @include m(#fff) { top: 0; } }",
    ],
    ["@each $c in #fff, #000 { .a { color: $c; } }"],
    ["$w: 1px; .a { border: #fff solid #{$w}; }"],
    [".a { border: 1px solid #fff { left: 0; } }"],
    [".a { background: url(https://x/y.png) #fff; }"],
    ['.a { content: "//"; color: #fff; }'],
    ['.a { content: "/*"; color: #fff; content: "*/"; }'],
    ["@media (min-width: 1px) { .a { color: #abc; } }"],
    [".a { background: linear-gradient(red, transparent); }"],
    [".a { color: Tomato; }"],
    [".a { --x: white; }"],
    [".a { color: rgb(0 0 0); }"],
    [".a { color: oklch(0.5 0.1 20); }"],
    [".a { color: color(srgb 1 0 0); }"],
    [".a { background: url(\"data:image/svg+xml,%3Cg fill='%23fff'/%3E\"); }"],
    [".a { color: var(--red-600); }"],
    ["$n: 600; .a { color: var(--red-#{$n}); }"],
    ["$n: red; .a { color: var(--#{$n}-600); }"],
    [".a { color: var(--color-text, #fff); }"],
    [".a { color: var(--color-nope); }"],
    [".a { color: var( --color-nope ); }"],
    [".a { color: var(\n  --color-nope,\n  inherit); }"],
    ["/* --color-nope: x */ .a { color: var(--color-nope); }"],
  ])("rejects %s", (source) => {
    expect(lint(source)).not.toEqual([]);
  });
  it.each([
    ["// #fff\n/* --red-600 */ .a { color: var(--color-text); }"],
    ["$x: '.b'; .a:is(#{$x}) { top: 0; }"],
    ["#abc { color: currentcolor; background: transparent; }"],
    [".a { fill: url(#abc); background: url('x.svg#face'); }"],
    ['.a { content: "#1234"; }'],
    [".btn--red-strong, .card--paper-raised { top: 0; }"],
    [".a { --ink-shadow: 0; top: var(--ink-shadow); }"],
    [".a { animation: tan 1s; view-transition-name: snow; }"],
    [".a { width: calc(var(--space-4) + 1px); }"],
    ['@use "mixins" as *; .a { @include ink-box; @include ruled-paper; }'],
  ])("accepts %s", (source) => {
    expect(lint(source)).toEqual([]);
  });
  it.each(sheets)("%s is clean", (file) => {
    const source = read(file);
    // A partial emits nothing by itself, so its mixins are compiled through use.
    const body = file.endsWith("_mixins.scss")
      ? '@use "mixins" as *; .a { @include ink-box; @include ruled-paper; @include focus-ring; @include hoverable { top: 0; } @include motion-ok { top: 0; } @include short-landscape { top: 0; } @include from($bp-md) { top: 0; } }'
      : source;
    expect(
      lintStyles(body, {
        known,
        primitives,
        loadPaths: [DESIGN, SRC, join(SRC, file, "..")],
      }),
    ).toEqual([]);
  });
  it("defines each token once, apart from the per-language font stack", () => {
    const seen = new Set<string>();
    tokens.walkDecls(/^--/, (d) => {
      if (d.prop === "--font-indic") return;
      expect(seen, d.prop).not.toContain(d.prop);
      seen.add(d.prop);
    });
  });
  it("every token defined from another token points at one that exists", () => {
    for (const [name, value] of values)
      for (const m of value.matchAll(/var\(\s*(--[\w-]+)/g))
        expect(known, `${name} uses ${m[1]}`).toContain(m[1]);
  });
});

describe("fonts", () => {
  const faces: { family: string; file: string; range: string }[] = [];
  postcss.parse(read("design/fonts.css")).walkAtRules("font-face", (rule) => {
    const get = (prop: string) => {
      let v = "";
      rule.walkDecls(prop, (d) => void (v = d.value));
      return v;
    };
    faces.push({
      family: get("font-family").replaceAll('"', ""),
      file: /url\(\s*["']?([^"')]+)/.exec(get("src"))?.[1] ?? "",
      range: get("unicode-range"),
    });
  });
  it("every face points at a file that exists", () => {
    expect(faces.length).toBeGreaterThan(10);
    for (const { family, file } of faces)
      expect(file && existsSync(join(PUBLIC, file)), family).toBe(true);
  });

  // What tiro-bangla-decorative.woff2 was built from (public/fonts/README.md).
  // Rebuild the file, then update both values together.
  const SUBSET = {
    text: "হালখাতা খাতা জমা আজকের হিসাব আজকের খাতা",
    sha256: "217b598f7f0486be9d82bbc22e94aa02b18d2993ed60d24ed8be254d13e7af24",
  };
  const tiro = faces.find((f) => f.family === "Tiro Bangla");
  it("the decorative font is the one built from the recorded text", () => {
    const data = readFileSync(join(PUBLIC, tiro?.file ?? ""));
    expect(createHash("sha256").update(data).digest("hex")).toBe(SUBSET.sha256);
  });
  it.each(Object.values(DECORATIVE))(
    "%s is in the decorative font",
    (label) => {
      // Whole words, so conjuncts are covered as well as single letters.
      for (const word of label.split(" "))
        expect(SUBSET.text.split(" ")).toContain(word);
      const range = new Set(tiro?.range.split(",").map((s) => s.trim()));
      for (const ch of label) {
        const code = ch.codePointAt(0)?.toString(16).toUpperCase() ?? "";
        expect(range, ch).toContain(`U+${code.padStart(4, "0")}`);
      }
    },
  );
});

describe("contrast (WCAG AA)", () => {
  const resolve = (name: string): string => {
    const v = values.get(name) ?? "";
    const ref = /^var\((--[\w-]+)\)$/.exec(v);
    return ref ? resolve(ref[1]) : v;
  };
  const luminance = (hex: string) => {
    const h = hex.slice(1);
    const full = h.length === 3 ? [...h].map((c) => c + c).join("") : h;
    const [r, g, b] = [0, 2, 4].map((i) => {
      const c = parseInt(full.slice(i, i + 2), 16) / 255;
      return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  const contrast = (a: string, b: string) => {
    const [hi, lo] = [a, b]
      .map((t) => luminance(resolve(`--color-${t}`)))
      .sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
  };
  it.each([
    ...[
      "surface",
      "surface-raised",
      "highlight",
      "ok",
      "info",
      "attention",
    ].map((bg) => ["text", bg]),
    ...["danger-bg", "ok-bg", "review-bg", "total"].map((bg) => ["text", bg]),
    ...[
      "surface",
      "surface-raised",
      "ok-bg",
      "review-bg",
      "total",
      "highlight",
    ].map((bg) => ["text-muted", bg]),
    ...["surface", "surface-raised", "danger-bg", "total"].map((bg) => [
      "credit",
      bg,
    ]),
    ...["surface", "surface-raised", "ok-bg", "total"].map((bg) => [
      "payment",
      bg,
    ]),
    ["on-binding", "binding"],
    ["on-binding", "binding-tab"],
    ["on-binding-tab", "binding-tab"],
    ["on-binding", "credit"],
  ])("text: %s on %s is at least 4.5", (fg, bg) => {
    expect(contrast(fg, bg)).toBeGreaterThanOrEqual(4.5);
  });
  it.each([
    ["focus", "surface"],
    ["focus", "surface-raised"],
    ["focus-on-binding", "binding"],
    ["focus-on-binding", "binding-tab"],
    ["border", "surface"],
  ])("non-text: %s on %s is at least 3", (fg, bg) => {
    expect(contrast(fg, bg)).toBeGreaterThanOrEqual(3);
  });
});
