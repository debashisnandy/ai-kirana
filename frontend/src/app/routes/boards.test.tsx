import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DemandCard } from "@/features/demand/components/demand-card";
import { MOCK_DEMAND, MOCK_FEEDBACK } from "@/lib/mock";
import { todayISO } from "@/lib/types";
import { mockGql } from "@/testing/mock-gql";
import { renderPage } from "@/testing/render-page";
import { Reload, reload } from "@/testing/reload";
import { DemandRoute } from "./demand";
import { FeedbackRoute } from "./feedback";

const variables = { shopId: "shop-9", period: "DAILY", date: todayISO() };
const item = (id: string, itemName: string, status = "OPEN") => ({
  ...MOCK_DEMAND[0],
  id,
  itemName,
  status,
  count: 3,
});
const card = async (name: string) =>
  (await screen.findByText(name)).closest<HTMLElement>(".demand-card") ??
  document.body;

describe("DemandRoute", () => {
  it("loads the shop's board for today", async () => {
    const calls = mockGql({ demandBoard: [item("a", "Soap")] });
    renderPage(<DemandRoute />);
    await screen.findByText("Soap");
    expect(calls).toEqual([{ field: "demandBoard", variables }]);
    expect(screen.queryByText("Horlicks")).toBeNull();
  });
  it("marks one item as ordered, without pretending it was saved", async () => {
    const calls = mockGql({
      demandBoard: [
        item("a", "Soap"),
        item("b", "Oil"),
        item("c", "Tea", "FULFILLED"),
      ],
    });
    renderPage(<DemandRoute />);
    fireEvent.click(within(await card("Soap")).getByRole("button"));
    const label = async (n: string) =>
      within(await card(n)).getByRole("button").textContent;
    expect(await label("Soap")).toBe("✓ Ordered");
    expect(await label("Oil")).toBe("Mark Ordered");
    expect(await label("Tea")).toBe("✓ Ordered");
    fireEvent.click(within(await card("Oil")).getByRole("button"));
    expect(await label("Oil")).toBe("✓ Ordered");
    expect(await label("Soap")).toBe("✓ Ordered");
    expect(calls).toHaveLength(1);
    expect(DemandCard).toMatchObject({ $$typeof: Symbol.for("react.memo") });
  });
  it("copies the order list", async () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    mockGql({ demandBoard: [item("a", "Soap"), item("b", "Oil")] });
    renderPage(<DemandRoute />);
    await screen.findByText("Soap");
    fireEvent.click(screen.getByRole("button", { name: /Copy Order List/ }));
    expect(writeText).toHaveBeenCalledWith("Soap x3\nOil x3");
  });
});

describe("FeedbackRoute", () => {
  it("loads the shop's feedback for today", async () => {
    const entry = { ...MOCK_FEEDBACK[0], id: "x", text: "Too salty" };
    const calls = mockGql({ feedbackBoard: [entry] });
    renderPage(<FeedbackRoute />);
    const text = await screen.findByText("Too salty");
    expect(calls).toEqual([{ field: "feedbackBoard", variables }]);
    expect(text.closest(".feedback-card--negative")).toBeTruthy();
    expect(screen.queryByText(MOCK_FEEDBACK[0].text)).toBeNull();
  });
});

describe.each([
  ["demand", "demandBoard", <DemandRoute key="d" />, MOCK_DEMAND[0].itemName],
  [
    "feedback",
    "feedbackBoard",
    <FeedbackRoute key="f" />,
    MOCK_FEEDBACK[0].text,
  ],
])("%s board", (name, field, page, demo) => {
  it.each([
    ["an empty list", { [field]: [] }],
    ["no data", { "*": null }],
  ])("shows demo rows for %s", async (_, replies) => {
    const calls = mockGql(replies);
    renderPage(page);
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(await screen.findByText(demo)).toBeTruthy();
    expect(screen.queryByText(/Could not load/)).toBeNull();
  });
  it("says why loading failed, and that the rows are demo data", async () => {
    mockGql({ [field]: new Error("boom") });
    renderPage(page);
    const note = await screen.findByText(
      new RegExp(`Could not load live ${name}: boom`),
    );
    expect(note.textContent).toContain("Showing demo data");
    expect(screen.getByText(demo)).toBeTruthy();
  });
  it("keeps the owner's own rows after a later failure, without the demo label", async () => {
    const own = {
      ...MOCK_DEMAND[0],
      ...MOCK_FEEDBACK[0],
      id: "x",
      itemName: "Own",
      text: "Own",
    };
    const replies: Record<string, unknown> = { [field]: [own] };
    mockGql(replies);
    renderPage(
      <>
        {page}
        <Reload />
      </>,
    );
    await screen.findByText("Own");
    replies[field] = new Error("down");
    await reload();
    const note = await screen.findByText(/Could not load/);
    expect(note.textContent).not.toContain("demo data");
    expect(screen.getByText("Own")).toBeTruthy();
  });
  it("labels demo rows even after real ones were cached", async () => {
    const own = {
      ...MOCK_DEMAND[0],
      ...MOCK_FEEDBACK[0],
      id: "x",
      itemName: "Own",
      text: "Own",
    };
    const replies: Record<string, unknown> = { [field]: [own] };
    mockGql(replies);
    renderPage(
      <>
        {page}
        <Reload />
      </>,
    );
    await screen.findByText("Own");
    replies[field] = [];
    await reload();
    await screen.findByText(demo);
    replies[field] = new Error("down");
    await reload();
    const note = await screen.findByText(/Could not load/);
    expect(note.textContent).toContain("Showing demo data");
  });
});
