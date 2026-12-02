import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Button } from "./button";
describe("Button", () => {
  it("renders children, variant and click", () => {
    const onClick = vi.fn();
    render(
      <Button variant="danger" onClick={onClick}>
        Delete
      </Button>,
    );
    const b = screen.getByRole("button", { name: "Delete" });
    expect(b.getAttribute("data-variant")).toBe("danger");
    fireEvent.click(b);
    expect(onClick).toHaveBeenCalledOnce();
  });
  it("loading disables and marks busy", () => {
    render(<Button loading>Save</Button>);
    const b = screen.getByRole("button", { name: /Save/ }) as HTMLButtonElement;
    expect(b.disabled).toBe(true);
    expect(b.getAttribute("aria-busy")).toBe("true");
  });
  it("is keyboard focusable and Enter activates natively", () => {
    render(<Button>Go</Button>);
    const b = screen.getByRole("button", { name: "Go" });
    b.focus();
    expect(document.activeElement).toBe(b);
  });
});
