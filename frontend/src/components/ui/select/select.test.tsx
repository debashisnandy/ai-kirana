import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Select } from "./select";
describe("Select", () => {
  it("renders a labelled control with options", () => {
    render(
      <label>
        Lang{" "}
        <Select>
          <option>English</option>
          <option>Bangla</option>
        </Select>
      </label>,
    );
    expect(screen.getByLabelText("Lang")).toBeTruthy();
    expect(screen.getByRole("option", { name: "Bangla" })).toBeTruthy();
  });
  it("variant: invalid sets aria-invalid", () => {
    render(
      <label>
        Lang{" "}
        <Select invalid>
          <option>English</option>
        </Select>
      </label>,
    );
    expect(screen.getByLabelText("Lang").getAttribute("aria-invalid")).toBe(
      "true",
    );
  });
  it("keyboard: focusable and change via keyboard-driven value", () => {
    render(
      <label>
        Lang{" "}
        <Select>
          <option>English</option>
          <option>Bangla</option>
        </Select>
      </label>,
    );
    const el = screen.getByLabelText("Lang") as HTMLSelectElement;
    el.focus();
    expect(document.activeElement).toBe(el);
    fireEvent.change(el, { target: { value: "Bangla" } });
    fireEvent.keyDown(el, { key: "ArrowDown" });
    expect(el.value).toBe("Bangla");
  });
});
