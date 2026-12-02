import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Stamp } from "./stamp";
describe("Stamp", () => {
  it("renders paid stamp with enter marker", () => {
    render(<Stamp enter>PAID</Stamp>);
    const el = screen.getByText("PAID");
    expect(el.getAttribute("data-enter")).toBe("true");
    expect(el.getAttribute("data-tone")).toBe("paid");
  });
});
