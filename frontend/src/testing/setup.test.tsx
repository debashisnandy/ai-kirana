import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

describe("component test environment", () => {
  it("renders into jsdom", () => {
    render(<button type="button">Process now</button>);
    vi.spyOn(Math, "random").mockReturnValue(5);
    vi.useFakeTimers();
    expect(screen.getByRole("button", { name: "Process now" })).toBeTruthy();
    expect(Math.random()).toBe(5);
  });
  it("cleans the document, spies and timers between tests", () => {
    expect(screen.queryByRole("button")).toBeNull();
    expect(Math.random()).toBeLessThan(1);
    expect(vi.isFakeTimers()).toBe(false);
  });
});
