import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { Link } from "./link";

beforeEach(() => {
  window.history.replaceState(null, "", "/");
});

describe("Link", () => {
  it("renders a real anchor with href set to the path", () => {
    render(
      <Link to="/dashboard/khata" className="x">
        Khata
      </Link>,
    );
    const link = screen.getByRole("link", { name: "Khata" });
    expect(link.getAttribute("href")).toBe("/dashboard/khata");
    expect(link.className).toBe("x");
  });

  it("intercepts a plain left-click and navigates without reload", () => {
    render(<Link to="/dashboard/khata">Khata</Link>);
    const link = screen.getByRole("link", { name: "Khata" });
    const event = new MouseEvent("click", {
      bubbles: true,
      cancelable: true,
      button: 0,
    });
    const notCancelled = link.dispatchEvent(event);
    expect(notCancelled).toBe(false);
    expect(event.defaultPrevented).toBe(true);
    expect(window.location.pathname).toBe("/dashboard/khata");
  });

  it.each([
    ["Ctrl click", { ctrlKey: true, button: 0 }],
    ["Meta click", { metaKey: true, button: 0 }],
    ["Shift click", { shiftKey: true, button: 0 }],
    ["Alt click", { altKey: true, button: 0 }],
    ["middle click", { button: 1 }],
  ])("does not intercept %s", (_, init) => {
    render(<Link to="/dashboard/khata">Khata</Link>);
    const link = screen.getByRole("link", { name: "Khata" });
    const event = new MouseEvent("click", {
      bubbles: true,
      cancelable: true,
      ...init,
    });
    link.dispatchEvent(event);
    expect(event.defaultPrevented).toBe(false);
    expect(window.location.pathname).toBe("/");
  });

  it("does not intercept links with a target attribute", () => {
    render(
      <Link to="/dashboard/khata" target="_blank">
        Khata
      </Link>,
    );
    const link = screen.getByRole("link", { name: "Khata" });
    const ok = fireEvent.click(link);
    expect(ok).toBe(true);
    expect(window.location.pathname).toBe("/");
  });
});
