import { fireEvent, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { mockGql } from "@/testing/mock-gql";
import { renderPage } from "@/testing/render-page";
import { DashboardRoute } from "./dashboard";

beforeEach(() => {
  window.location.hash = "";
});

describe("DashboardRoute", () => {
  it("shows the shop's figures", async () => {
    mockGql({
      dashboard: {
        totalKhataGivenToday: 111,
        totalRecoveredToday: 222,
        openDuesCount: 33,
        needsReviewCount: 44,
        improvementScore: 55,
      },
    });
    renderPage(<DashboardRoute />);
    for (const text of ["₹111", "₹222", "33", "44", "55"])
      expect(await screen.findByText(text)).toBeTruthy();
  });
  it("says why loading failed, and that the figures are demo data", async () => {
    mockGql({ dashboard: new Error("boom") });
    renderPage(<DashboardRoute />);
    const error = await screen.findByText(
      /Could not load live dashboard: boom/,
    );
    expect(error.textContent).toContain("Showing demo data");
  });
  it("leaves Process Now to the app shell", () => {
    mockGql({});
    renderPage(<DashboardRoute />);
    expect(screen.queryByRole("button", { name: /Process Now/ })).toBeNull();
  });
  it.each([
    [/Khata Book/, "#/khata"],
    [/Device Simulator/, "#/device"],
    [/AI Chat/, "#/chat"],
  ])("the %s card opens its page", async (name, hash) => {
    mockGql({});
    renderPage(<DashboardRoute />);
    fireEvent.click(screen.getByRole("button", { name }));
    expect(window.location.hash).toBe(hash);
  });
  it("the View button opens the demand board", () => {
    mockGql({});
    renderPage(<DashboardRoute />);
    fireEvent.click(screen.getAllByRole("button", { name: "View" })[0]);
    expect(window.location.hash).toBe("#/demand");
  });
});
