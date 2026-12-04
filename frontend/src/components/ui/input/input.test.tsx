import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Input } from "./input";
describe("Input", () => {
  it("renders a labelled control", () => {
    render(
      <label>
        Name <Input />
      </label>,
    );
    expect(screen.getByLabelText("Name")).toBeTruthy();
  });
  it("variant: invalid sets aria-invalid + data-invalid", () => {
    render(
      <label>
        Name <Input invalid />
      </label>,
    );
    const el = screen.getByLabelText("Name");
    expect(el.getAttribute("aria-invalid")).toBe("true");
    expect(el.getAttribute("data-invalid")).toBe("true");
  });
  it("keyboard: focusable and typing updates value", () => {
    render(
      <label>
        Name <Input />
      </label>,
    );
    const el = screen.getByLabelText("Name") as HTMLInputElement;
    el.focus();
    expect(document.activeElement).toBe(el);
    fireEvent.change(el, { target: { value: "Rina" } });
    expect(el.value).toBe("Rina");
  });
});
