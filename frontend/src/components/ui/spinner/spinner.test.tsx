import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Spinner } from "./spinner";
describe("Spinner", () => {
  it("has status role and label", () => {
    render(<Spinner label="Saving" />);
    expect(screen.getByRole("status", { name: "Saving" })).toBeTruthy();
  });
  it("variants: sizes set data-size, default md", () => {
    const { rerender } = render(<Spinner />);
    expect(screen.getByRole("status").getAttribute("data-size")).toBe("md");
    rerender(<Spinner size="lg" />);
    expect(screen.getByRole("status").getAttribute("data-size")).toBe("lg");
    rerender(<Spinner size="sm" />);
    expect(screen.getByRole("status").getAttribute("data-size")).toBe("sm");
  });
  it("a11y/keyboard: not focusable, ring aria-hidden", () => {
    const { container } = render(<Spinner />);
    expect(screen.getByRole("status").getAttribute("tabindex")).toBeNull();
    expect(
      container.querySelector("span span")?.getAttribute("aria-hidden"),
    ).toBe("true");
  });
});
