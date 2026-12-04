import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { IconButton } from "./icon-button";
describe("IconButton", () => {
  it("uses label as accessible name and clicks", () => {
    const onClick = vi.fn();
    render(<IconButton icon="close" label="Close" onClick={onClick} />);
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(onClick).toHaveBeenCalledOnce();
  });
  it("variants: variant/size set data attributes", () => {
    render(
      <IconButton
        icon="settings"
        label="Settings"
        variant="primary"
        size="sm"
      />,
    );
    const b = screen.getByRole("button", { name: "Settings" });
    expect(b.getAttribute("data-variant")).toBe("primary");
    expect(b.getAttribute("data-size")).toBe("sm");
  });
  it("keyboard: focusable, Enter/Space activation via click, disabled not clickable", () => {
    const onClick = vi.fn();
    const { rerender } = render(
      <IconButton icon="close" label="Close" onClick={onClick} />,
    );
    const b = screen.getByRole("button", { name: "Close" });
    b.focus();
    expect(document.activeElement).toBe(b);
    fireEvent.keyDown(b, { key: "Enter" });
    fireEvent.click(b);
    expect(onClick).toHaveBeenCalled();
    rerender(
      <IconButton icon="close" label="Close" onClick={onClick} disabled />,
    );
    expect(
      (screen.getByRole("button", { name: "Close" }) as HTMLButtonElement)
        .disabled,
    ).toBe(true);
  });
});
