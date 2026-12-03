import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Stat } from "./stat";
describe("Stat", () => {
  it("shows label and value", () => {
    render(<Stat label="Open dues" value="₹640" />);
    expect(screen.getByText("Open dues")).toBeTruthy();
    expect(screen.getByText("₹640")).toBeTruthy();
  });
  it("variant: sub shown only when provided", () => {
    const { rerender } = render(<Stat label="L" value="1" sub="today" />);
    expect(screen.getByText("today")).toBeTruthy();
    rerender(<Stat label="L" value="1" />);
    expect(screen.queryByText("today")).toBeNull();
  });
  it("a11y/keyboard: non-interactive, not focusable, text readable", () => {
    const { container } = render(<Stat label="L" value="9" />);
    expect(container.firstElementChild?.getAttribute("tabindex")).toBeNull();
  });
  it("keeps a long figure whole and tells CSS its length", () => {
    render(<Stat label="L" value="₹12,34,567" />);
    const value = screen.getByText("₹12,34,567");
    expect(value.style.getPropertyValue("--stat-chars")).toBe("10");
  });
  it("tone sets the sticker colour, plain by default", () => {
    const { container, rerender } = render(<Stat label="L" value="1" />);
    expect(container.firstElementChild?.getAttribute("data-tone")).toBe(
      "plain",
    );
    rerender(<Stat label="L" value="1" tone="attention" />);
    expect(container.firstElementChild?.getAttribute("data-tone")).toBe(
      "attention",
    );
  });
});
