import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { OPS } from "@/lib/api";
import { MOCK_REPORTS } from "@/lib/mock";
import { todayISO } from "@/lib/types";
import { mockGql as mockQueries } from "@/testing/mock-gql";
import { renderPage, TEST_SHOP } from "@/testing/render-page";
import { Reload, reload } from "@/testing/reload";
import { ReportsRoute } from "./reports";

const mockGql = (replies: Record<string, unknown>) => {
  replies.heatmap ??= [];
  return mockQueries(replies);
};

const never = () => new Promise(() => {});
const report = (score: number, more: object = {}) => [
  {
    id: "r",
    periodStart: "2026-12-01",
    periodEnd: "2026-12-07",
    improvementScore: score,
    scoreBreakdown: [
      {
        key: "khataRecovery",
        label: "Khata recovery",
        weight: 0.15,
        value: 64,
      },
      { key: "newThing", label: "Server label", weight: 0.1, value: 30 },
    ],
    payload: {
      totalKhataGiven: 4500,
      totalRecovered: 1200,
      topDemand: ["Horlicks", "Boost", "Horlicks"],
      feedbackThemes: [],
    },
    ...more,
  },
];
const tab = (name: string) => screen.getByRole("tab", { name });
const score = (n: number) =>
  screen.findByRole("img", { name: `Improvement Score: ${n} / 100` });

describe("ReportsRoute", () => {
  it("asks for every figure it shows", () => {
    for (const field of [
      "periodStart",
      "periodEnd",
      "scoreBreakdown{",
      "payload",
    ])
      expect(OPS.reports).toContain(field);
  });

  it("loads the period that is chosen", async () => {
    const calls = mockGql({
      report: ({ period }: Record<string, unknown>) =>
        report(period === "WEEKLY" ? 41 : 40),
    });
    renderPage(<ReportsRoute />);
    await score(40);
    fireEvent.click(tab("Weekly"));
    await score(41);
    expect(
      calls.filter((c) => c.field === "report").map((c) => c.variables),
    ).toEqual([
      { shopId: "shop-9", period: "DAILY", date: todayISO(TEST_SHOP.timezone) },
      {
        shopId: "shop-9",
        period: "WEEKLY",
        date: todayISO(TEST_SHOP.timezone),
      },
    ]);
  });

  it("shows the live report: range, money, factors and lists", async () => {
    mockGql({ report: report(44) });
    renderPage(<ReportsRoute />);
    await score(44);
    expect(screen.getByText("1 Dec – 7 Dec")).toBeTruthy();
    expect(screen.getByText("₹4,500")).toBeTruthy();
    expect(screen.getByText("₹1,200")).toBeTruthy();
    // A translated factor, and the server's label for one with no translation.
    expect(
      screen
        .getByRole("meter", { name: "Khata recovered" })
        .getAttribute("aria-valuenow"),
    ).toBe("64");
    expect(screen.getByRole("meter", { name: "Server label" })).toBeTruthy();
    const demand = screen
      .getByRole("heading", { name: "Top Demand" })
      .closest("section") as HTMLElement;
    expect(
      within(demand)
        .getAllByRole("listitem")
        .map((li) => li.textContent),
    ).toEqual(["Horlicks ×2", "Boost"]);
    const themes = screen
      .getByRole("heading", { name: "Feedback Themes" })
      .closest("section") as HTMLElement;
    expect(themes.textContent).toContain("None in this period.");
    // Nothing from the demo report, nor the invented score trend.
    expect(screen.queryByText(/Feedback sentiment/)).toBeNull();
    expect(screen.queryByText(/Score trend/)).toBeNull();
  });

  it("accepts a single report as well as a list", async () => {
    mockGql({ report: report(43)[0] });
    renderPage(<ReportsRoute />);
    await score(43);
  });

  it("counts recordings without demand in the busy-hours grid", async () => {
    mockGql({
      report: report(43, {
        payload: {
          recordingHours: [
            { dayOfWeek: 1, hour: 9, count: 1 },
            { dayOfWeek: 2, hour: 18, count: 1 },
            { dayOfWeek: 4, hour: 10, count: 1 },
            { dayOfWeek: 6, hour: 19, count: 1 },
          ],
        },
      }),
      heatmap: [
        { dayOfWeek: 2, hour: 18, item: "Pepsodent", requests: 1, refused: 1 },
      ],
    });
    renderPage(<ReportsRoute />);
    fireEvent.click(tab("Weekly"));
    const grid = await screen.findByRole("table", { name: "Busy hours" });
    expect(
      within(grid)
        .getAllByRole("cell")
        .filter((cell) => cell.textContent === "1"),
    ).toHaveLength(4);
    expect(
      await screen.findByText(/top unmet demand.*Pepsodent/i),
    ).toBeTruthy();
  });

  it("fills fields the server left out with nothing, not demo figures", async () => {
    mockGql({ report: [{ improvementScore: 42 }] });
    renderPage(<ReportsRoute />);
    await score(42);
    expect(screen.getAllByText("₹0")).toHaveLength(2);
    expect(screen.queryByText(/Horlicks/)).toBeNull();
  });

  it("shows a skeleton while loading, and never another period's figures", async () => {
    mockGql({
      report: ({ period }: Record<string, unknown>) =>
        period === "DAILY" ? report(48) : never(),
    });
    renderPage(<ReportsRoute />);
    await score(48);
    fireEvent.click(tab("Monthly"));
    expect(
      screen.getByRole("status", { name: "Loading the report" }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("img", { name: /Improvement Score: 48/ }),
    ).toBeNull();
  });

  it("a slow earlier period can't replace the chosen one", async () => {
    let finishDaily = (_: unknown) => {};
    mockGql({
      report: ({ period }: Record<string, unknown>) =>
        period === "DAILY" ? new Promise((r) => (finishDaily = r)) : report(46),
    });
    renderPage(<ReportsRoute />);
    fireEvent.click(tab("Weekly"));
    await score(46);
    finishDaily(report(99));
    await waitFor(() =>
      expect(screen.queryByRole("img", { name: /: 99 \// })).toBeNull(),
    );
    expect(await score(46)).toBeTruthy();
  });

  it.each([
    ["an error", { report: new Error("boom") }, "boom"],
    ["no data", { "*": null }, "Empty reply"],
    ["no report", { report: [] }, "Empty reply"],
  ])("labels the period's demo report after %s", async (_, replies, text) => {
    mockGql(replies);
    renderPage(<ReportsRoute />);
    const note = await screen.findByText(
      new RegExp(`Could not load the Daily report: ${text}`),
    );
    expect(note.textContent).toContain("Showing demo data");
    await score(MOCK_REPORTS.DAILY.improvementScore);
  });

  it("choosing the current period tries again after a failure", async () => {
    const replies: Record<string, unknown> = { report: new Error("boom") };
    mockGql(replies);
    renderPage(<ReportsRoute />);
    await screen.findByText(/Could not load/);
    replies.report = report(45);
    fireEvent.click(tab("Daily"));
    await score(45);
    expect(screen.queryByText(/Could not load/)).toBeNull();
  });

  it("keeps the owner's figures after a later failure, without the demo label", async () => {
    const replies: Record<string, unknown> = { report: report(47) };
    mockGql(replies);
    renderPage(
      <>
        <ReportsRoute />
        <Reload />
      </>,
    );
    await score(47);
    replies.report = new Error("down");
    await reload();
    const note = await screen.findByText(/Could not load/);
    expect(note.textContent).not.toContain("demo data");
    expect(await score(47)).toBeTruthy();
  });

  it("the period tabs control a focusable tab panel", async () => {
    mockGql({ report: report(40) });
    renderPage(<ReportsRoute />);
    await score(40);
    const panel = screen.getByRole("tabpanel");
    expect(tab("Daily").getAttribute("aria-controls")).toBe(panel.id);
    expect(panel.getAttribute("aria-labelledby")).toBe(tab("Daily").id);
    expect(panel.tabIndex).toBe(0);
  });
});
