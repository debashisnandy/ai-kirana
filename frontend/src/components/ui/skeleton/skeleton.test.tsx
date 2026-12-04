import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Skeleton } from "./skeleton";
describe("Skeleton", () => {
  it("announces loading via role=status", () => {
    render(<Skeleton rows={2} />);
    expect(screen.getByRole("status", { name: "Loading" })).toBeTruthy();
  });
  it("variants: rows count and custom label", () => {
    const { container, rerender } = render(
      <Skeleton rows={2} label="Loading entries" />,
    );
    expect(
      screen.getByRole("status", { name: "Loading entries" }),
    ).toBeTruthy();
    expect(container.querySelectorAll("span")).toHaveLength(2);
    rerender(<Skeleton rows={4} />);
    expect(container.querySelectorAll("span")).toHaveLength(4);
  });
  it("a11y/keyboard: aria-busy, bars aria-hidden, not focusable", () => {
    const { container } = render(<Skeleton rows={1} />);
    const el = screen.getByRole("status");
    expect(el.getAttribute("aria-busy")).toBe("true");
    expect(container.querySelector("span")?.getAttribute("aria-hidden")).toBe(
      "true",
    );
    expect(el.getAttribute("tabindex")).toBeNull();
  });
});
