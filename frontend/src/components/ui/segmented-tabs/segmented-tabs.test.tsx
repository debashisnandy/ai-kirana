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
  it("Home and End jump to the ends; panelId wires the tabs to their panel", () => {
    const onChange = vi.fn();
    const three = [...items, { id: "MONTHLY", label: "Monthly" }];
    render(
      <SegmentedTabs
        items={three}
        value="WEEKLY"
        onChange={onChange}
        label="Period"
        panelId="p"
      />,
    );
    const weekly = screen.getByRole("tab", { name: "Weekly" });
    fireEvent.keyDown(weekly, { key: "End" });
    expect(onChange).toHaveBeenLastCalledWith("MONTHLY");
    fireEvent.keyDown(weekly, { key: "Home" });
    expect(onChange).toHaveBeenLastCalledWith("DAILY");
    expect(weekly.getAttribute("aria-controls")).toBe("p");
    expect(weekly.id).toBe("p-tab-WEEKLY");
  });
});
