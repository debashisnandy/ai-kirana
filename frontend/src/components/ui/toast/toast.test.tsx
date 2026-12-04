import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ToastProvider } from "./toast-provider";
import { useToast } from "./toast-context";

function Probe() {
  const toast = useToast();
  return (
    <>
      <button onClick={() => toast.success("Saved ok")}>ok</button>
      <button onClick={() => toast.error("It failed")}>bad</button>
    </>
  );
}
describe("Toast", () => {
  it("holds toasts while a dialog is open, flushes on close (§6.5)", async () => {
    render(
      <ToastProvider>
        <dialog open>
          <p>Confirm</p>
        </dialog>
        <Probe />
      </ToastProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "ok" }));
    expect(screen.queryByText("Saved ok")).toBeNull();
    const dialog = document.querySelector("dialog")!;
    dialog.removeAttribute("open");
    dialog.dispatchEvent(new Event("close"));
    await waitFor(() => expect(screen.getByText("Saved ok")).toBeTruthy());
  });
  it("success is a polite status, error is an alert, dismiss works", async () => {
    // (async: the exit finishes before unmount)
    render(
      <ToastProvider>
        <Probe />
      </ToastProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "ok" }));
    expect(screen.getByRole("status").textContent).toContain("Saved ok");
    fireEvent.click(screen.getByRole("button", { name: "bad" }));
    expect(screen.getByRole("alert").textContent).toContain("It failed");
    expect(screen.getByRole("region", { name: "Notifications" })).toBeTruthy();
    fireEvent.click(screen.getAllByRole("button", { name: "Dismiss" })[0]);
    await waitFor(() => expect(screen.queryByText("Saved ok")).toBeNull());
  });
});
