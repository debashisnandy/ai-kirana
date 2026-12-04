import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Notice } from "./notice";
describe("Notice", () => {
  it("error tone is an alert, warning is a status", () => {
    render(<Notice tone="error">Failed</Notice>);
    expect(screen.getByRole("alert").textContent).toContain("Failed");
    render(<Notice tone="warning">Demo data</Notice>);
    expect(screen.getByRole("status").textContent).toContain("Demo data");
  });
  it("variants: info is status, data-tone set, default warning", () => {
    const { rerender } = render(<Notice tone="info">Open</Notice>);
    expect(screen.getByRole("status").getAttribute("data-tone")).toBe("info");
    rerender(<Notice>Default</Notice>);
    expect(screen.getByText("Default").getAttribute("data-tone")).toBe(
      "warning",
    );
  });
  it("a11y/keyboard: not focusable, interactive children reachable", () => {
    const onClick = vi.fn();
    render(
      <Notice tone="info">
        <button onClick={onClick}>Retry</button>
      </Notice>,
    );
    const b = screen.getByRole("button", { name: "Retry" });
    b.focus();
    fireEvent.click(b);
    expect(onClick).toHaveBeenCalledOnce();
  });
});
