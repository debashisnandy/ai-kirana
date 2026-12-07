import {
  act,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { ProcessNowButton } from "@/features/processing/components/process-now-button";
import { shopDate } from "@/lib/dates";
import { MOCK_DASHBOARD } from "@/lib/mock";
import { mockGql } from "@/testing/mock-gql";
import { renderPage, TEST_SHOP } from "@/testing/render-page";
import { DashboardRoute } from "./dashboard";

const page = () => document.body.textContent ?? "";
const never = () => new Promise(() => {});
// Noon today in the shop's zone, and the same time yesterday.
const today = shopDate(TEST_SHOP.timezone).iso;
const at = (iso: string) => `${iso}T06:30:00Z`;
const yesterday = new Date(Date.parse(`${today}T12:00:00Z`) - 864e5)
  .toISOString()
  .slice(0, 10);
const entry = (id: string, more: object = {}) => ({
  id,
  amount: 640,
  type: "CREDIT",
  excerpt: "said",
  confidence: 0.92,
  needsReview: false,
  confirmed: true,
  createdAt: at(today),
  customer: { name: `Cust ${id}` },
  items: [{ name: "Chawal", quantity: "2 kg" }],
  ...more,
});

beforeEach(() => {
  window.history.replaceState(null, "", "/dashboard");
});

describe("DashboardRoute", () => {
  it("shows the shop's figures on their sticker tiles", async () => {
    mockGql({
      dashboard: {
        totalKhataGivenToday: 111,
        totalRecoveredToday: 222,
        openDuesCount: 33,
        needsReviewCount: 44,
        improvementScore: 55,
        topDemand: [],
        latestFeedback: [],
      },
      khataLedger: [],
    });
    renderPage(<DashboardRoute />);
    for (const text of ["₹111", "₹222", "33", "44"])
      expect(await screen.findByText(text)).toBeTruthy();
    expect(
      screen.getByRole("img", { name: "Improvement Score: 55 / 100" }),
    ).toBeTruthy();
    expect(
      screen.getByRole("heading", { level: 1, name: "Dashboard" }),
    ).toBeTruthy();
  });

  it("shows a skeleton, never demo figures, while loading", () => {
    mockGql({ dashboard: never, khataLedger: never });
    renderPage(<DashboardRoute />);
    expect(
      screen.getAllByRole("status", { name: /Loading today's figures/ }).length,
    ).toBeGreaterThan(0);
    expect(page()).not.toContain(
      `₹${MOCK_DASHBOARD.totalKhataGivenToday.toLocaleString("en-IN")}`,
    );
    expect(page()).not.toContain("Horlicks");
  });

  it("says why loading failed, and that the figures are demo data", async () => {
    mockGql({ dashboard: new Error("boom"), khataLedger: [] });
    renderPage(<DashboardRoute />);
    const notice = await screen.findByText(
      /Could not load live dashboard: boom/,
    );
    expect(notice.textContent).toContain("Showing demo data");
    expect(page()).toContain("₹4,210");
  });

  it("keeps empty live lists empty instead of filling them with demo items", async () => {
    mockGql({
      dashboard: { totalKhataGivenToday: 1, topDemand: [], latestFeedback: [] },
      khataLedger: [],
    });
    renderPage(<DashboardRoute />);
    expect(
      await screen.findByText(/No one has asked for a missing item yet/),
    ).toBeTruthy();
    expect(screen.getByText("No feedback yet.")).toBeTruthy();
    expect(await screen.findByText("No khata entries yet today.")).toBeTruthy();
    expect(page()).not.toContain("Horlicks");
    expect(page()).not.toContain("Showing demo");
  });

  it("lists open restock items and what customers said, from the API", async () => {
    mockGql({
      dashboard: {
        topDemand: [
          {
            id: "d1",
            itemName: "Boost",
            count: 9,
            status: "OPEN",
            excerpt: "",
            confidence: 0.9,
            needsReview: false,
          },
          {
            id: "d2",
            itemName: "Ghee",
            count: 4,
            status: "FULFILLED",
            excerpt: "",
            confidence: 0.9,
            needsReview: false,
          },
        ],
        latestFeedback: [
          {
            id: "f1",
            category: "PRICE",
            sentiment: "NEGATIVE",
            text: "Oil is dear",
            excerpt: "Tel-er daam beshi",
            confidence: 0.8,
          },
          {
            id: "f2",
            category: "ODD",
            sentiment: "POSITIVE",
            text: "Kind",
            excerpt: "Bhalo",
            confidence: 0.8,
          },
        ],
      },
      khataLedger: [],
    });
    renderPage(<DashboardRoute />);
    const restock = (
      await screen.findByRole("heading", { name: "To restock" })
    ).closest("section") as HTMLElement;
    expect(within(restock).getByText("Boost")).toBeTruthy();
    expect(within(restock).getByText("Asked 9 times")).toBeTruthy();
    expect(within(restock).queryByText("Ghee")).toBeNull();
    const said = screen
      .getByRole("heading", { name: "Customers said" })
      .closest("section") as HTMLElement;
    expect(within(said).getByText("Tel-er daam beshi")).toBeTruthy();
    expect(said.textContent).toContain("Unhappy · Price · Oil is dear");
    // An unknown category shows as sent, not as a translation key.
    expect(said.textContent).toContain("Happy · ODD · Kind");
  });

  it("writes today's khata on ruled paper, oldest first, with the day's totals", async () => {
    mockGql({
      dashboard: { topDemand: [], latestFeedback: [] },
      khataLedger: [
        entry("late", { createdAt: `${today}T09:00:00Z` }),
        entry("pay", {
          type: "PAYMENT",
          amount: 300,
          createdAt: `${today}T07:00:00Z`,
        }),
        entry("old", {
          createdAt: at(yesterday),
          customer: { name: "Yesterday" },
        }),
        entry("early", {
          amount: 120,
          createdAt: `${today}T04:00:00Z`,
          dueHint: "next week",
        }),
      ],
    });
    renderPage(<DashboardRoute />);
    const list = await screen.findByRole("list", { name: "Today's khata" });
    const rows = within(list).getAllByRole("listitem");
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringContaining("Cust early"),
      expect.stringContaining("Cust pay"),
      expect.stringContaining("Cust late"),
    ]);
    expect(rows[0].textContent).toContain("Chawal 2 kg · Due: next week");
    expect(rows[1].textContent).toContain("+₹300");
    expect(page()).not.toContain("Yesterday");
    expect(page()).toContain("Credit ₹760");
    expect(page()).toContain("Paid ₹300");
  });

  it("merges repeat signals for one item into one line", async () => {
    const d = (id: string, itemName: string, count: number) => ({
      id,
      itemName,
      count,
      status: "OPEN",
      excerpt: "",
      confidence: 0.9,
      needsReview: false,
    });
    mockGql({
      dashboard: {
        topDemand: [
          d("1", "Horlicks", 1),
          d("2", "Boost", 2),
          d("3", "horlicks ", 2),
        ],
        latestFeedback: [],
      },
      khataLedger: [],
    });
    renderPage(<DashboardRoute />);
    const restock = (
      await screen.findByRole("heading", { name: "To restock" })
    ).closest("section") as HTMLElement;
    expect(
      within(restock)
        .getAllByRole("listitem")
        .map((li) => li.textContent),
    ).toEqual([
      expect.stringContaining("Horlicks"),
      expect.stringContaining("Boost"),
    ]);
    expect(within(restock).getByText("Asked 3 times")).toBeTruthy();
  });

  it("says 'once' for a single request, and reads the count, not the chip", async () => {
    mockGql({
      dashboard: {
        topDemand: [
          {
            id: "d1",
            itemName: "Boost",
            count: 1,
            status: "OPEN",
            excerpt: "",
            confidence: 0.9,
            needsReview: false,
          },
        ],
        latestFeedback: [],
      },
      khataLedger: [],
    });
    renderPage(<DashboardRoute />);
    expect(await screen.findByText("Asked once")).toBeTruthy();
    expect(screen.getByText("1×").getAttribute("aria-hidden")).toBe("true");
  });

  it("shows no invented score before the first report", async () => {
    mockGql({
      dashboard: { improvementScore: null, topDemand: [], latestFeedback: [] },
      khataLedger: [],
    });
    renderPage(<DashboardRoute />);
    expect(await screen.findByText(/No score yet/)).toBeTruthy();
    expect(screen.queryByRole("img", { name: /Improvement Score/ })).toBeNull();
  });

  it("puts four separate figures in a list", async () => {
    mockGql({
      dashboard: { topDemand: [], latestFeedback: [] },
      khataLedger: [],
    });
    renderPage(<DashboardRoute />);
    await screen.findByText("Khata Given");
    const kpis = screen.getByText("Khata Given").closest("ul") as HTMLElement;
    expect(within(kpis).getAllByRole("listitem")).toHaveLength(4);
  });

  it("says so when a refresh of today's khata fails, keeping the rows", async () => {
    const replies: Record<string, unknown> = {
      dashboard: { topDemand: [], latestFeedback: [] },
      khataLedger: [entry("a")],
    };
    mockGql(replies);
    let client: QueryClient | undefined;
    function Grab() {
      client = useQueryClient();
      return null;
    }
    renderPage(
      <>
        <Grab />
        <DashboardRoute />
      </>,
    );
    expect(await screen.findByText("Cust a")).toBeTruthy();
    replies.khataLedger = new Error("down");
    await act(() => client!.refetchQueries({ queryKey: ["khata"] }));
    expect(
      await screen.findByText(/Could not refresh today's khata/),
    ).toBeTruthy();
    expect(screen.getByText("Cust a")).toBeTruthy();
  });

  it("labels demo khata entries when the ledger fails", async () => {
    mockGql({
      dashboard: { topDemand: [], latestFeedback: [] },
      khataLedger: new Error("down"),
    });
    renderPage(<DashboardRoute />);
    expect(
      await screen.findByText(
        /Could not load today's khata. Showing demo entries./,
      ),
    ).toBeTruthy();
    expect(screen.getByRole("list", { name: "Today's khata" })).toBeTruthy();
  });

  it.each([
    ["Open khata book", "/dashboard/khata"],
    ["Demand board", "/dashboard/demand"],
    ["All feedback", "/dashboard/feedback"],
  ])("the %s link opens its page", async (name, path) => {
    mockGql({
      dashboard: { topDemand: [], latestFeedback: [] },
      khataLedger: [],
    });
    renderPage(<DashboardRoute />);
    const link = await screen.findByRole("link", { name });
    expect(link.getAttribute("href")).toBe(path);
  });

  it("leaves Process Now to the app shell", () => {
    mockGql({ dashboard: never, khataLedger: never });
    renderPage(<DashboardRoute />);
    expect(screen.queryByRole("button", { name: /Process Now/ })).toBeNull();
  });

  describe("the day-closed stamp (motion #7)", () => {
    const view = () =>
      renderPage(
        <>
          <ProcessNowButton />
          <DashboardRoute />
        </>,
      );
    it("lands when today's processing finishes, and refreshes the figures", async () => {
      let n = 0;
      const calls = mockGql({
        dashboard: () => ({
          totalKhataGivenToday: ++n * 100,
          topDemand: [],
          latestFeedback: [],
        }),
        khataLedger: [],
        triggerProcessing: { state: "DONE", message: "ok" },
      });
      view();
      expect(await screen.findByText("₹100")).toBeTruthy();
      expect(screen.queryByText("Today's accounts are processed")).toBeNull();
      fireEvent.click(screen.getByRole("button", { name: /Process Now/ }));
      expect(
        await screen.findByText("Today's accounts are processed"),
      ).toBeTruthy();
      expect(screen.getByText("আজকের হিসাব").getAttribute("aria-hidden")).toBe(
        "true",
      );
      expect(await screen.findByText("₹200")).toBeTruthy();
      expect(calls.filter((c) => c.field === "dashboard").length).toBe(2);
    });
    it("stays away when processing fails", async () => {
      mockGql({
        dashboard: { topDemand: [], latestFeedback: [] },
        khataLedger: [],
        triggerProcessing: new Error("boom"),
      });
      view();
      fireEvent.click(screen.getByRole("button", { name: /Process Now/ }));
      await waitFor(() => expect(page()).toContain("Process Now failed"));
      expect(screen.queryByText("Today's accounts are processed")).toBeNull();
    });
    it("does not replay when the owner comes back later", async () => {
      mockGql({
        dashboard: { topDemand: [], latestFeedback: [] },
        khataLedger: [],
        triggerProcessing: { state: "DONE" },
      });
      const { rerender } = view();
      fireEvent.click(screen.getByRole("button", { name: /Process Now/ }));
      expect(
        await screen.findByText("Today's accounts are processed"),
      ).toBeTruthy();
      rerender(<p>Elsewhere</p>);
      await act(async () => void (await new Promise((r) => setTimeout(r, 5))));
      rerender(<DashboardRoute key="again" />);
      expect(screen.queryByText("Today's accounts are processed")).toBeNull();
    });
  });
});
