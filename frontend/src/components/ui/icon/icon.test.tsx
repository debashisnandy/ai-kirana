import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Icon } from "./icon";

describe("Icon", () => {
  it("renders decorative svg by default and labelled when label given", () => {
    const { container } = render(<Icon name="home" />);
    expect(container.querySelector("svg")?.getAttribute("aria-hidden")).toBe(
      "true",
    );
    render(<Icon name="mic" label="Microphone" />);
    expect(screen.getByRole("img", { name: "Microphone" })).toBeTruthy();
  });
  it("renders every shell icon name", () => {
    for (const n of [
      "book",
      "cart",
      "chat",
      "chart",
      "settings",
      "logout",
      "check",
      "alert",
      "info",
      "close",
      "play",
      "more",
      "spark",
    ] as const) {
      const { container, unmount } = render(<Icon name={n} />);
      expect(container.querySelectorAll("path").length).toBeGreaterThan(0);
      unmount();
    }
  });
});
