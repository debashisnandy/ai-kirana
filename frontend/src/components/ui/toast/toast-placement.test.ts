import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import postcss from "postcss";
import { compileString } from "sass";
import { describe, expect, it } from "vitest";

// jsdom has no layout, so check the rule itself. The toaster is a popover, and
// the popover UA styles set `inset: 0`, which pinned it to the top of the screen
// over the header actions (QA, Phase 4).
const sheet = readFileSync(
  fileURLToPath(new URL("./toast.module.scss", import.meta.url)),
  "utf8",
);
const toaster = () => {
  const decls: [string, string][] = [];
  postcss
    .parse(compileString(sheet).css)
    .walkRules(/^\.toaster$/, (r) =>
      r.walkDecls((d) => void decls.push([d.prop, d.value])),
    );
  return decls;
};

describe("toaster placement", () => {
  it("resets every popover edge before placing itself at the bottom", () => {
    const props = toaster().map(([p]) => p);
    expect(props).toContain("inset");
    expect(toaster().find(([p]) => p === "inset")?.[1]).toBe("auto");
    expect(props.indexOf("inset")).toBeLessThan(props.indexOf("bottom"));
    expect(props).not.toContain("top");
  });
  it("stays above the phone bottom bar", () => {
    const bottom = toaster().find(([p]) => p === "bottom")?.[1] ?? "";
    expect(bottom).toContain("var(--inset-bottom-nav)");
    expect(bottom).toContain("env(safe-area-inset-bottom)");
  });
});
