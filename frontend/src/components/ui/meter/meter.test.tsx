import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Meter } from "./meter";

describe("Meter", () => {
  it("is a labelled meter clamped to 0..max", () => {
    const { rerender } = render(<Meter value={64.4} label="Recovery" />);
    const m = screen.getByRole("meter", { name: "Recovery" });
    expect(m.getAttribute("aria-valuenow")).toBe("64");
    rerender(<Meter value={140} label="Recovery" />);
    expect(m.getAttribute("aria-valuenow")).toBe("100");
    expect(m.getAttribute("aria-valuetext")).toBe("140");
    rerender(<Meter value={Number.NaN} label="Recovery" />);
    expect(m.getAttribute("aria-valuenow")).toBe("0");
  });
});
