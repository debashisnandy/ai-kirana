import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { TestProvider } from "@/testing/test-provider";
import { UiGalleryRoute } from "./ui-gallery";

describe("UiGalleryRoute", () => {
  it("shows every component family and replays a toast", () => {
    render(<UiGalleryRoute />, { wrapper: TestProvider });
    for (const text of [
      "Button / IconButton / press motion",
      "Icons",
      "Card / Notice / EmptyState / Skeleton / Spinner",
      "Fields",
      "Tabs",
      "Ledger / Waveform",
      "Toast (replay)",
      "Dialog (replay)",
    ])
      expect(screen.getByText(text)).toBeTruthy();
    fireEvent.click(
      screen.getByRole("button", { name: "Replay success toast" }),
    );
    expect(
      screen.getByRole("region", { name: "Notifications" }).textContent,
    ).toContain("Marked ₹640 paid");
    fireEvent.click(screen.getByRole("button", { name: "Replay dialog" }));
    expect(screen.getByText("Mark paid?")).toBeTruthy();
  });
});
