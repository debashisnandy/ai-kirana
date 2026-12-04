import { useRef } from "react";
import { render } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useFitLabels } from "./use-fit-labels";

/** jsdom has no layout: each label reports the widths it is given, at full size. */
function Bar({
  widths,
  text = "",
}: {
  widths: [number, number][];
  text?: string;
}) {
  const bar = useRef<HTMLElement>(null);
  useFitLabels(bar, ".label", text);
  return (
    <nav ref={bar}>
      {widths.map(([need, room], i) => (
        <span
          key={i}
          className="label"
          // The label's full size: the 10px floor is a share of it.
          style={{ fontSize: "16px" }}
          ref={(el) => {
            if (!el) return;
            // The text's width follows the shrink factor set on the bar.
            Object.defineProperty(el, "scrollWidth", {
              get: () =>
                need *
                Number(
                  el.parentElement?.style.getPropertyValue("--label-fit") || 1,
                ),
              configurable: true,
            });
            Object.defineProperty(el, "clientWidth", {
              value: room,
              configurable: true,
            });
          }}
        />
      ))}
    </nav>
  );
}
const fit = (c: HTMLElement) =>
  c.querySelector("nav")!.style.getPropertyValue("--label-fit");

describe("useFitLabels", () => {
  it("leaves labels at full size when they all fit", () => {
    const { container } = render(
      <Bar
        widths={[
          [40, 48],
          [48, 48],
        ]}
      />,
    );
    expect(fit(container)).toBe("");
  });
  it("shrinks every label by the factor the tightest one needs", () => {
    // 60px of text in a 48px slot needs 0.8; 3 % is kept spare for rounding.
    const { container } = render(
      <Bar
        widths={[
          [30, 48],
          [60, 48],
          [50, 48],
        ]}
      />,
    );
    expect(fit(container)).toBe("0.77");
  });
  it("never shrinks below 10px (the ellipsis takes over there)", () => {
    // Labels are 16px at full size: the floor is 10 / 16.
    const { container } = render(<Bar widths={[[200, 48]]} />);
    expect(fit(container)).toBe("0.625");
  });
  it("shrinks again when the first shrink still leaves a label clipped", () => {
    // Shaped scripts don't scale linearly: this label still needs 2px more.
    let pass = 0;
    function Stubborn() {
      const bar = useRef<HTMLElement>(null);
      useFitLabels(bar, ".label", "");
      return (
        <nav ref={bar}>
          <span
            className="label"
            ref={(el) => {
              if (!el) return;
              Object.defineProperty(el, "clientWidth", { value: 48 });
              Object.defineProperty(el, "scrollWidth", {
                get: () => {
                  const f = Number(
                    el.parentElement?.style.getPropertyValue("--label-fit") ||
                      1,
                  );
                  pass++;
                  return f === 1 ? 60 : Math.ceil(60 * f) + 2;
                },
              });
            }}
          />
        </nav>
      );
    }
    const { container } = render(<Stubborn />);
    expect(Number(fit(container))).toBeLessThan(0.77);
    expect(pass).toBeGreaterThan(1);
  });
  it("measures again at full size when the text changes", () => {
    const { container, rerender } = render(
      <Bar widths={[[60, 48]]} text="en" />,
    );
    expect(fit(container)).toBe("0.77");
    rerender(<Bar widths={[[40, 48]]} text="bn" />);
    expect(fit(container)).toBe("");
  });
  it("catches a label that overflows by a fraction of a pixel", () => {
    // 64px of text in a 63.6px slot: whole-pixel widths call this a fit, but
    // the browser draws an ellipsis.
    const range = vi.spyOn(document, "createRange").mockImplementation(
      () =>
        ({
          selectNodeContents() {},
          getBoundingClientRect: () => ({ width: 64 }) as DOMRect,
        }) as unknown as Range,
    );
    function Slot() {
      const bar = useRef<HTMLElement>(null);
      useFitLabels(bar, ".label", "");
      return (
        <nav ref={bar}>
          <a
            ref={(el) => {
              if (el)
                el.getBoundingClientRect = () => ({ width: 63.6 }) as DOMRect;
            }}
          >
            <span className="label">Demand</span>
          </a>
        </nav>
      );
    }
    const { container } = render(<Slot />);
    expect(Number(fit(container))).toBeLessThan(1);
    range.mockRestore();
  });
});
