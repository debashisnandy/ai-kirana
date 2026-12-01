import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { mockGql } from "@/testing/mock-gql";
import { renderPage } from "@/testing/render-page";
import { Reload, reload } from "@/testing/reload";
import { ReportsRoute } from "./reports";

const report = (score: number) => [{ id: "r", improvementScore: score }];
const tap = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

describe("ReportsRoute", () => {
  it("loads the period that is chosen", async () => {
    const calls = mockGql({
      reports: ({ period }: Record<string, unknown>) =>
        report(period === "WEEKLY" ? 41 : 40),
    });
    renderPage(<ReportsRoute />);
    await screen.findByText("40");
    tap("Weekly");
    await screen.findByText("41");
    expect(calls.map((c) => c.variables)).toEqual([
      { shopId: "shop-9", period: "DAILY" },
      { shopId: "shop-9", period: "WEEKLY" },
    ]);
  });
  it("accepts a single report as well as a list", async () => {
    mockGql({ reports: { improvementScore: 43 } });
    renderPage(<ReportsRoute />);
    await screen.findByText("43");
  });
  it("uses live figures and factors when the API has them", async () => {
    mockGql({
      reports: [
        {
          periodStart: "2026-12-01",
          improvementScore: 44,
          scoreBreakdown: [
            { key: "k", label: "Live factor", weight: 1, value: 9 },
          ],
          payload: { totalKhataGiven: 1234 },
        },
      ],
    });
    renderPage(<ReportsRoute />);
    await screen.findByText("Live factor");
    expect(screen.getByText("₹1234")).toBeTruthy();
    // Not in the reply, so from the demo report.
    expect(screen.getByText("₹1850")).toBeTruthy();
    expect(screen.queryByText(/Feedback sentiment/)).toBeNull();
  });
  it("tapping the current period tries again after a failure", async () => {
    const replies: Record<string, unknown> = { reports: new Error("boom") };
    mockGql(replies);
    renderPage(<ReportsRoute />);
    const error = await screen.findByText(/Could not load DAILY report: boom/);
    expect(error.textContent).toContain("Showing demo data");
    replies.reports = report(45);
    tap("Daily");
    await screen.findByText("45");
    expect(screen.queryByText(/Could not load/)).toBeNull();
  });
  it.each([
    ["no data", { "*": null }],
    ["null", { reports: null }],
    ["none", { reports: [] }],
  ])("shows demo figures for %s", async (_, replies) => {
    const calls = mockGql(replies);
    renderPage(<ReportsRoute />);
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(await screen.findByText(/Feedback sentiment/)).toBeTruthy();
    expect(screen.queryByText(/Could not load|destructure/)).toBeNull();
  });
  it("a slow earlier period can't replace the chosen one", async () => {
    let finishDaily = (_: unknown) => {};
    mockGql({
      reports: ({ period }: Record<string, unknown>) =>
        period === "DAILY" ? new Promise((r) => (finishDaily = r)) : report(46),
    });
    renderPage(<ReportsRoute />);
    tap("Weekly");
    await screen.findByText("46");
    finishDaily(report(99));
    await waitFor(() => expect(screen.queryByText("99")).toBeNull());
    expect(screen.getByText("46")).toBeTruthy();
  });
  it.each([
    ["while any of the figures are demo", report(47), true],
    [
      "unless every figure is live",
      [
        {
          improvementScore: 47,
          scoreBreakdown: [{ key: "k", label: "Live", weight: 1, value: 9 }],
          payload: { totalKhataGiven: 1 },
        },
      ],
      false,
    ],
  ])("says figures are demo %s", async (_, first, labelled) => {
    const replies: Record<string, unknown> = { reports: first };
    mockGql(replies);
    renderPage(
      <>
        <ReportsRoute />
        <Reload />
      </>,
    );
    await screen.findByText("47");
    replies.reports = new Error("down");
    await reload();
    const error = await screen.findByText(/Could not load/);
    expect(error.textContent?.includes("demo data")).toBe(labelled);
  });
  it("uses the chosen period's demo figures, and keeps the last score meanwhile", async () => {
    mockGql({
      reports: ({ period }: Record<string, unknown>) =>
        period === "DAILY" ? report(48) : new Promise(() => {}),
    });
    renderPage(<ReportsRoute />);
    await screen.findByText("48");
    tap("Monthly");
    expect(await screen.findByText("₹112000")).toBeTruthy();
    expect(screen.getByText("48")).toBeTruthy();
  });
});
