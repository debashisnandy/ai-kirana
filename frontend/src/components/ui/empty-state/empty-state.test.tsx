import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { EmptyState } from "./empty-state";
describe("EmptyState", () => {
  it("shows title and children", () => {
    render(
      <EmptyState title="No entries yet">Entries appear later.</EmptyState>,
    );
    expect(screen.getByText("No entries yet")).toBeTruthy();
    expect(screen.getByText("Entries appear later.")).toBeTruthy();
  });
  it("variant: custom icon still renders title", () => {
    render(<EmptyState title="Empty" icon="cart" />);
    expect(screen.getByText("Empty")).toBeTruthy();
  });
  it("a11y/keyboard: non-interactive, action child reachable by keyboard", () => {
    const onClick = vi.fn();
    render(
      <EmptyState title="Empty">
        <button onClick={onClick}>Add</button>
      </EmptyState>,
    );
    const b = screen.getByRole("button", { name: "Add" });
    b.focus();
    expect(document.activeElement).toBe(b);
  });
});
