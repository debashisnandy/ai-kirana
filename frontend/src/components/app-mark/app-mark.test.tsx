import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { APP_MARK_BARS, APP_MARK_VIEWBOX, AppMark } from "./app-mark";

describe("AppMark", () => {
  it("renders a decorative SVG using CSS tokens, not hex values", () => {
    const { container } = render(<AppMark size={32} />);
    const svg = container.querySelector("svg");
    expect(svg).toBeTruthy();
    expect(svg?.getAttribute("viewBox")).toBe("0 0 120 120");
    expect(svg?.getAttribute("width")).toBe("32");
    expect(svg?.getAttribute("height")).toBe("32");
    expect(svg?.getAttribute("aria-hidden")).toBe("true");
    expect(svg?.outerHTML).not.toMatch(/#[0-9a-fA-F]{3,6}\b/);
  });

  it("matches mobile/src/design/AppMark.tsx viewBox and waveform bar heights", () => {
    const mobilePath = resolve("../mobile/src/design/AppMark.tsx");
    let expectedViewBox = "0 0 120 120";
    let expectedBars = [14, 30, 44, 24, 36, 18];

    if (existsSync(mobilePath)) {
      const mobileSource = readFileSync(mobilePath, "utf8");
      const vbMatch = /viewBox="([^"]+)"/.exec(mobileSource);
      expect(vbMatch, "mobile AppMark viewBox").not.toBeNull();
      expectedViewBox = vbMatch![1];

      const barsMatch = /const\s+BARS\s*=\s*\[([^\]]+)\]/.exec(mobileSource);
      expect(barsMatch, "mobile AppMark BARS").not.toBeNull();
      expectedBars = barsMatch![1].split(",").map((n) => Number(n.trim()));
    }

    expect(APP_MARK_VIEWBOX).toBe(expectedViewBox);
    expect([...APP_MARK_BARS]).toEqual(expectedBars);

    const { container } = render(<AppMark />);
    const svg = container.querySelector("svg");
    expect(svg?.getAttribute("viewBox")).toBe(expectedViewBox);
    const barHeights = [...container.querySelectorAll('rect[width="5"]')].map(
      (r) => Number(r.getAttribute("height")),
    );
    expect(barHeights).toEqual(expectedBars);
  });
});
