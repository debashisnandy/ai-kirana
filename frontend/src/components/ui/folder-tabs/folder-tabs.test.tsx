import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { FolderTabs } from "./folder-tabs";
const items = [
  { id: "a", label: "Alpha" },
  { id: "b", label: "Beta" },
];
describe("FolderTabs", () => {
  it("selects on click and arrows move selection", () => {
    const onChange = vi.fn();
    render(
      <FolderTabs
        items={items}
        value="a"
        onChange={onChange}
        label="Sections"
      />,
    );
    fireEvent.click(screen.getByRole("tab", { name: "Beta" }));
    expect(onChange).toHaveBeenCalledWith("b");
    fireEvent.keyDown(screen.getByRole("tab", { name: "Alpha" }), {
      key: "ArrowRight",
    });
    expect(onChange).toHaveBeenCalledWith("b");
  });
});
