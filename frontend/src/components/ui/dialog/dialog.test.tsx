import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Dialog } from "./dialog";
describe("Dialog", () => {
  it("renders title and children and closes on Escape (cancel)", () => {
    const onClose = vi.fn();
    render(
      <Dialog open onClose={onClose} title="Confirm payment">
        <p>Sure?</p>
      </Dialog>,
    );
    expect(screen.getByText("Confirm payment")).toBeTruthy();
    expect(screen.getByText("Sure?")).toBeTruthy();
    const el = document.querySelector("dialog") as HTMLDialogElement;
    fireEvent(el, new Event("cancel", { bubbles: true, cancelable: true }));
    expect(onClose).toHaveBeenCalled();
  });
  it("close button closes", () => {
    const onClose = vi.fn();
    render(
      <Dialog open onClose={onClose} title="T">
        x
      </Dialog>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Close dialog" }));
    expect(onClose).toHaveBeenCalledOnce();
  });
  it("names the close button in the caller's language", () => {
    render(
      <Dialog open onClose={() => {}} title="আরও" closeLabel="বন্ধ করুন">
        x
      </Dialog>,
    );
    expect(screen.getByRole("button", { name: "বন্ধ করুন" })).toBeTruthy();
  });
});
