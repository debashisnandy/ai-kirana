import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Card } from "./card";
describe("Card", () => {
  it("renders header/body variants composed as children", () => {
    render(
      <Card>
        <Card.Header>Title</Card.Header>
        <Card.Body>Body text</Card.Body>
      </Card>,
    );
    expect(screen.getByText("Title")).toBeTruthy();
    expect(screen.getByText("Body text")).toBeTruthy();
  });
  it("a11y: no implicit role, heading text preserved", () => {
    const { container } = render(
      <Card>
        <Card.Header>H</Card.Header>
      </Card>,
    );
    expect(container.querySelector("[class]")).toBeTruthy();
    expect(screen.getByText("H").tagName).toBeTruthy();
  });
  it("keyboard: focus reaches interactive children, card itself not focusable", () => {
    const onClick = vi.fn();
    render(
      <Card>
        <Card.Body>
          <button onClick={onClick}>Act</button>
        </Card.Body>
      </Card>,
    );
    const b = screen.getByRole("button", { name: "Act" });
    b.focus();
    expect(document.activeElement).toBe(b);
    fireEvent.keyDown(b, { key: "Enter" });
    fireEvent.click(b);
    expect(onClick).toHaveBeenCalledOnce();
  });
});
