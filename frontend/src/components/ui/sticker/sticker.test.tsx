import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Sticker } from "./sticker";
describe("Sticker", () => {
  it("renders text and default neutral variant", () => {
    render(<Sticker>Plain</Sticker>);
    expect(screen.getByText("Plain").getAttribute("data-tone")).toBe("neutral");
  });
  it("variants: every tone sets data-tone", () => {
    for (const tone of [
      "check",
      "ok",
      "review",
      "danger",
      "info",
      "neutral",
    ] as const) {
      const { unmount } = render(<Sticker tone={tone}>{tone}</Sticker>);
      expect(screen.getByText(tone).getAttribute("data-tone")).toBe(tone);
      unmount();
    }
  });
  it("a11y/keyboard: text readable, not focusable (non-interactive)", () => {
    const { container } = render(<Sticker tone="ok">Done</Sticker>);
    expect(container.firstElementChild?.getAttribute("tabindex")).toBeNull();
    expect(screen.getByText("Done")).toBeTruthy();
  });
});
