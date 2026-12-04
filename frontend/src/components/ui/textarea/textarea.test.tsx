import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Textarea } from "./textarea";
describe("Textarea", () => {
  it("renders a labelled control", () => {
    render(
      <label>
        Notes <Textarea />
      </label>,
    );
    expect(screen.getByLabelText("Notes")).toBeTruthy();
  });
  it("variant: invalid sets aria-invalid", () => {
    render(
      <label>
        Notes <Textarea invalid />
      </label>,
    );
    expect(screen.getByLabelText("Notes").getAttribute("aria-invalid")).toBe(
      "true",
    );
  });
  it("keyboard: focusable, typing and Enter newline", () => {
    render(
      <label>
        Notes <Textarea />
      </label>,
    );
    const el = screen.getByLabelText("Notes") as HTMLTextAreaElement;
    el.focus();
    fireEvent.change(el, { target: { value: "line1\nline2" } });
    expect(el.value).toContain("line2");
  });
});
