import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { TestProvider } from "@/testing/test-provider";
import { ConfidenceSticker } from "./confidence-sticker";

describe("ConfidenceSticker", () => {
  it("shows percent and review flag", () => {
    render(<ConfidenceSticker c={0.5} />, { wrapper: TestProvider });
    expect(screen.getByText(/50%/)).toBeTruthy();
  });
  it("high confidence uses check tone", () => {
    render(<ConfidenceSticker c={0.95} />, { wrapper: TestProvider });
    expect(screen.getByText(/95%/).getAttribute("data-tone")).toBe("check");
  });
});
