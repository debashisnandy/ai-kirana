import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Waveform } from "./waveform";
describe("Waveform", () => {
  it("is static by default and active only when recording", () => {
    const { container, rerender } = render(<Waveform bars={8} />);
    expect(container.querySelectorAll("span")).toHaveLength(8);
    expect(container.firstElementChild?.hasAttribute("data-active")).toBe(
      false,
    );
    rerender(<Waveform bars={8} active />);
    expect(container.firstElementChild?.hasAttribute("data-active")).toBe(true);
  });
});
