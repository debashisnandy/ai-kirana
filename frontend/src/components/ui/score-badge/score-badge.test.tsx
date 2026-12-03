import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ScoreBadge } from "./score-badge";
describe("ScoreBadge", () => {
  it("clamps and labels the score (a11y role=img)", () => {
    render(<ScoreBadge score={140} label="Score" />);
    expect(screen.getByRole("img", { name: "Score: 100 / 100" })).toBeTruthy();
  });
  it("variants: low/negative clamp to 0, mid renders value", () => {
    const { rerender } = render(<ScoreBadge score={-5} label="S" />);
    expect(screen.getByRole("img", { name: "S: 0 / 100" })).toBeTruthy();
    rerender(<ScoreBadge score={42} label="S" />);
    expect(screen.getByRole("img", { name: "S: 42 / 100" })).toBeTruthy();
    expect(screen.getByText("42")).toBeTruthy();
  });
  it("keyboard: role=img is not focusable", () => {
    render(<ScoreBadge score={10} label="S" />);
    expect(screen.getByRole("img").getAttribute("tabindex")).toBeNull();
  });
});
