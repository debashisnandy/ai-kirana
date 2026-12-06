/**
 * QA B4 guards (guide §9.3.1 scales, §9.4, §10/§11). Responsibility: close
 * the scale-parity gap in parity.test.ts (hexes only) and pin the release
 * gate. Must never: skip a missing web source or accept a faked screenshot.
 */
import * as fs from "fs";
import * as path from "path";
import { border, fs as fsScale, motion, radius, space } from "./tokens";

const ROOT = path.join(__dirname, "..", "..");
const WEB_CSS = path.join(
  ROOT,
  "..",
  "frontend",
  "src",
  "design",
  "tokens.css",
);

function cssVar(css: string, name: string): string {
  const m = new RegExp(`--${name}:\\s*([^;]+);`).exec(css);
  expect(m).not.toBeNull();
  return (m?.[1] ?? "").trim();
}
function px(css: string, name: string): number {
  return parseFloat(cssVar(css, name).replace("px", ""));
}

describe("B4 §9.3.1 scale parity vs tokens.css (parity.test.ts covers hexes only)", () => {
  const css = fs.readFileSync(WEB_CSS, "utf8");
  // Protects: spacing scale cannot drift from web --space-*.
  it("space equals --space-*", () => {
    for (const [k, v] of Object.entries(space))
      expect(px(css, `space-${k}`)).toBe(v);
    expect(Object.keys(space)).toHaveLength(7);
  });
  // Protects: radii cannot drift from web --radius-*.
  it("radius equals --radius-*", () => {
    for (const [k, v] of Object.entries(radius))
      expect(px(css, `radius-${k}`)).toBe(v);
  });
  // Protects: border widths keep the unrounded 2.5 (guide §3.1).
  it("border equals --border-w / --border-w-thin", () => {
    expect(px(css, "border-w")).toBe(border.w);
    expect(px(css, "border-w-thin")).toBe(border.thin);
  });
  // Protects: font sizes equal --fs-* rem x 16.
  it("fs equals --fs-* rem x 16", () => {
    for (const [k, v] of Object.entries(fsScale))
      expect(parseFloat(cssVar(css, `fs-${k}`)) * 16).toBe(v);
  });
  // Protects: motion durations equal --motion-* (s -> ms).
  it("motion durations equal --motion-*", () => {
    const names: Record<string, string> = {
      press: "motion-press",
      state: "motion-state",
      enter: "motion-enter",
      modal: "motion-modal",
      toast: "motion-toast",
      loopPulse: "motion-loop-pulse",
      loopWave: "motion-loop-wave",
    };
    for (const [k, cssName] of Object.entries(names)) {
      const raw = cssVar(css, cssName);
      const ms = raw.endsWith("ms") ? parseFloat(raw) : parseFloat(raw) * 1000;
      expect(motion[k as keyof typeof motion]).toBe(ms);
    }
  });
});

describe("B4 release-gate guards (§9.4, §10, §11)", () => {
  // Protects: §9.4 gate stays enforced, not reverted to 0.
  it("jest coverage threshold on src/lib is 80", () => {
    // eslint-disable-next-line @typescript-eslint/no-require-imports
    const cfg = require(path.join(ROOT, "jest.config.js")) as {
      coverageThreshold: { global: { lines: number } };
      collectCoverageFrom: string[];
    };
    expect(cfg.coverageThreshold.global.lines).toBe(80);
    expect(cfg.collectCoverageFrom.join(" ")).toContain("src/lib");
  });
  // Protects: parity guard fails loudly (B4-N1), never silently skips.
  it("parity.test.ts has no skip/exists-guard around its sources", () => {
    const src = fs.readFileSync(path.join(__dirname, "parity.test.ts"), "utf8");
    expect(src).not.toMatch(/\.skip|existsSync|xtest|xit\(/);
    expect(src).toContain("readFileSync");
  });
  // Protects: BUG-B4-1 fix stays pinned to the SDK 58 line (58.x).
  it("expo-asset pin stays on SDK 58 (58.x)", () => {
    const pkg = JSON.parse(
      fs.readFileSync(path.join(ROOT, "package.json"), "utf8"),
    ) as { dependencies: Record<string, string> };
    expect(pkg.dependencies["expo-asset"]).toMatch(/^~?58\./);
    expect(pkg.dependencies["expo"]).toMatch(/^~?58\./);
  });
  // Protects: §10 honesty — mobile README records the emulator block, no
  // faked screenshot claim (docs/ tree is not mounted in Docker; the
  // no-image check on docs/mobile/p4 is host-verified in qa/p4/report.md).
  it("mobile README records §10 as blocked, not faked", () => {
    const readme = fs.readFileSync(path.join(ROOT, "README.md"), "utf8");
    expect(readme).toContain("No Android emulator was available");
    expect(readme).not.toMatch(/screenshots? (taken|committed|pass)/i);
  });
});
