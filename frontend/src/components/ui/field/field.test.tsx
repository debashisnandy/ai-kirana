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
});
