import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Field } from "./field";
import { Input } from "../input/input";
describe("Field", () => {
  it("labels the control and shows errors", () => {
    render(
      <Field label="Shop name" htmlFor="n" error="Required">
        <Input id="n" />
      </Field>,
    );
    expect(screen.getByLabelText("Shop name")).toBeTruthy();
    expect(screen.getByRole("alert").textContent).toContain("Required");
  });
  it("links the hint, and then the error, to its control", () => {
    const { rerender } = render(
      <Field label="Zone" htmlFor="z" hint="Like Asia/Kolkata">
        <Input id="z" />
      </Field>,
    );
    const input = screen.getByLabelText("Zone");
    expect(
      document.getElementById(input.getAttribute("aria-describedby") ?? "")
        ?.textContent,
    ).toBe("Like Asia/Kolkata");
    rerender(
      <Field
        label="Zone"
        htmlFor="z"
        hint="Like Asia/Kolkata"
        error="Unknown zone"
      >
        <Input id="z" invalid />
      </Field>,
    );
    const errorId = input.getAttribute("aria-errormessage") ?? "";
    expect(document.getElementById(errorId)?.textContent).toBe("Unknown zone");
    expect(input.getAttribute("aria-describedby")).toBe(errorId);
  });
});
