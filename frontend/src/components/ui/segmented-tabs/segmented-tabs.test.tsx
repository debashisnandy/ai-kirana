import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { SegmentedTabs } from "./segmented-tabs";
const items = [
  { id: "DAILY", label: "Daily" },
  { id: "WEEKLY", label: "Weekly" },
];
describe("SegmentedTabs", () => {
  it("marks the active tab selected", () => {
    const onChange = vi.fn();
    render(
      <SegmentedTabs
        items={items}
        value="DAILY"
        onChange={onChange}
        label="Period"
      />,
    );
    expect(
      screen.getByRole("tab", { name: "Daily" }).getAttribute("aria-selected"),
    ).toBe("true");
    fireEvent.click(screen.getByRole("tab", { name: "Weekly" }));
    expect(onChange).toHaveBeenCalledWith("WEEKLY");
  });
});
