import {
  act,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DemandItem } from "@/features/demand/components/demand-item";
import { MOCK_DEMAND, MOCK_FEEDBACK } from "@/lib/mock";
import { todayISO } from "@/lib/types";
import { mockGql } from "@/testing/mock-gql";
import { renderPage, TEST_SHOP } from "@/testing/render-page";
import { Reload, reload } from "@/testing/reload";
import { DemandRoute } from "./demand";
import { FeedbackRoute } from "./feedback";

const variables = {
  shopId: "shop-9",
  period: "DAILY",
  date: todayISO(TEST_SHOP.timezone),
};
const never = () => new Promise(() => {});
const item = (id: string, itemName: string, count = 3, status = "OPEN") => ({
  ...MOCK_DEMAND[0],
  id,
  itemName,
  status,
  count,
  excerpt: `${itemName} achhe?`,
});
const fb = (id: string, sentiment: string, text: string) => ({
  ...MOCK_FEEDBACK[0],
  id,
  sentiment,
  text,
  excerpt: `said ${text}`,
});
/** The ledger row holding this item. */
const rowOf = async (name: string) =>
  (await screen.findByText(name)).closest("li") as HTMLElement;
const section = (name: RegExp | string) =>
  screen.getByRole("heading", { name }).closest("section") as HTMLElement;

describe("DemandRoute", () => {
  it("loads today's board, most asked first, with the customer's words", async () => {
    const calls = mockGql({
      demandBoard: [
        item("a", "Soap", 2),
        item("b", "Oil", 9),
        item("c", "Tea", 1),
      ],
    });
    renderPage(<DemandRoute />);
    await screen.findByText("Oil");
    expect(calls).toEqual([{ field: "demandBoard", variables }]);
    const list = within(section("To order")).getAllByRole("listitem");
    expect(list.map((li) => li.textContent)).toEqual([
      expect.stringContaining("Oil"),
      expect.stringContaining("Soap"),
      expect.stringContaining("Tea"),
    ]);
    expect(list[0].textContent).toContain("Asked 9 times");
    expect(list[2].textContent).toContain("Asked once");
    expect(list[0].textContent).toContain("Oil achhe?");
    expect(screen.queryByText("Horlicks")).toBeNull();
  });

  it("saves Mark Ordered, then moves the item to Already ordered", async () => {
    const calls = mockGql({
      demandBoard: [item("a", "Soap"), item("b", "Oil")],
      setDemandStatus: { id: "a", status: "FULFILLED" },
    });
    renderPage(<DemandRoute />);
    fireEvent.click(
      within(await rowOf("Soap")).getByRole("button", { name: /Mark Ordered/ }),
    );
    await waitFor(() =>
      expect(calls.at(-1)).toEqual({
        field: "setDemandStatus",
        variables: { id: "a", status: "FULFILLED" },
      }),
    );
    const done = await waitFor(() => section("Already ordered"));
    expect(within(done).getByText("Soap")).toBeTruthy();
    expect(within(done).getByText("Ordered")).toBeTruthy();
    expect(within(section("To order")).queryByText("Soap")).toBeNull();
    expect(screen.getByRole("status").textContent).toContain(
      "Soap marked ordered",
    );
    expect(DemandItem).toMatchObject({ $$typeof: Symbol.for("react.memo") });
  });

  it("Undo puts the item back on the order list", async () => {
    const calls = mockGql({
      demandBoard: [item("a", "Soap")],
      setDemandStatus: (v: { status: string }) => ({
        id: "a",
        status: v.status,
      }),
    });
    renderPage(<DemandRoute />);
    fireEvent.click(
      within(await rowOf("Soap")).getByRole("button", { name: /Mark Ordered/ }),
    );
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() =>
      expect(calls.at(-1)).toEqual({
        field: "setDemandStatus",
        variables: { id: "a", status: "OPEN" },
      }),
    );
    await waitFor(() =>
      expect(within(section("To order")).getByText("Soap")).toBeTruthy(),
    );
    expect(
      screen.queryByRole("heading", { name: "Already ordered" }),
    ).toBeNull();
  });

  it("keeps the item in place and says why when saving fails", async () => {
    mockGql({
      demandBoard: [item("a", "Soap")],
      setDemandStatus: new Error("down"),
    });
    renderPage(<DemandRoute />);
    fireEvent.click(
      within(await rowOf("Soap")).getByRole("button", { name: /Mark Ordered/ }),
    );
    expect((await screen.findByRole("alert")).textContent).toContain(
      "Mark Ordered failed: down",
    );
    expect(within(section("To order")).getByText("Soap")).toBeTruthy();
  });

  it("a double click sends one request, and the button waits", async () => {
    const calls = mockGql({
      demandBoard: [item("a", "Soap")],
      setDemandStatus: never,
    });
    renderPage(<DemandRoute />);
    const button = within(await rowOf("Soap")).getByRole("button", {
      name: /Mark Ordered/,
    });
    fireEvent.click(button);
    fireEvent.click(button);
    await waitFor(() => expect(button.getAttribute("aria-busy")).toBe("true"));
    expect(calls.filter((c) => c.field === "setDemandStatus")).toHaveLength(1);
  });

  it("copies only what still has to be ordered", async () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    mockGql({
      demandBoard: [
        item("a", "Soap"),
        item("b", "Oil", 5),
        item("c", "Tea", 2, "FULFILLED"),
      ],
    });
    renderPage(<DemandRoute />);
    await screen.findByText("Soap");
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /Copy Order List/ }));
    });
    expect(writeText).toHaveBeenCalledWith("Oil x5\nSoap x3");
    expect(await screen.findByText("Order list copied")).toBeTruthy();
  });

  it("offers no Mark Ordered and no Copy on demo rows", async () => {
    mockGql({ demandBoard: new Error("boom") });
    renderPage(<DemandRoute />);
    await screen.findByText(/Could not load live demand: boom/);
    expect(
      screen.queryAllByRole("button", { name: /Mark Ordered/ }),
    ).toHaveLength(0);
    const copy = screen.getByRole("button", { name: /Copy Order List/ });
    expect((copy as HTMLButtonElement).disabled).toBe(true);
  });

  it("keeps keyboard focus with the work: the next item, then the item Undo brings back", async () => {
    mockGql({
      demandBoard: [item("a", "Soap", 5), item("b", "Oil", 3)],
      setDemandStatus: (v: { id: string; status: string }) => v,
    });
    renderPage(<DemandRoute />);
    const button = within(await rowOf("Soap")).getByRole("button", {
      name: /Mark Ordered/,
    });
    button.focus();
    fireEvent.click(button);
    // While waiting the button keeps focus (busy, not disabled).
    expect(document.activeElement).toBe(button);
    await waitFor(() =>
      expect(document.activeElement).toBe(
        document.getElementById("demand-row-b"),
      ),
    );
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() =>
      expect(document.activeElement).toBe(
        document.getElementById("demand-row-a"),
      ),
    );
  });

  it("ordering the last open item moves focus to the To order heading", async () => {
    mockGql({
      demandBoard: [item("a", "Soap")],
      setDemandStatus: (v: object) => v,
    });
    renderPage(<DemandRoute />);
    fireEvent.click(
      within(await rowOf("Soap")).getByRole("button", { name: /Mark Ordered/ }),
    );
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("heading", { name: "To order" }),
      ),
    );
  });
});

describe("FeedbackRoute", () => {
  it("loads today's feedback, counts it by sentiment and filters it", async () => {
    const calls = mockGql({
      feedbackBoard: [
        fb("x", "NEGATIVE", "Too salty"),
        fb("y", "POSITIVE", "Kind owner"),
        fb("z", "NEGATIVE", "Dear oil"),
      ],
    });
    renderPage(<FeedbackRoute />);
    await screen.findByText("said Too salty");
    expect(calls).toEqual([{ field: "feedbackBoard", variables }]);
    const stats = screen
      .getByText("Unhappy", { selector: "span" })
      .closest("ul") as HTMLElement;
    expect(stats.textContent).toContain("Unhappy2");
    expect(stats.textContent).toContain("Happy1");
    fireEvent.click(screen.getByRole("tab", { name: "Happy (1)" }));
    expect(screen.queryByText("said Too salty")).toBeNull();
    expect(screen.getByText("said Kind owner")).toBeTruthy();
    fireEvent.click(screen.getByRole("tab", { name: "Neutral (0)" }));
    expect(screen.getByText("Nothing in this group today.")).toBeTruthy();
    expect(screen.queryByText(MOCK_FEEDBACK[0].text)).toBeNull();
  });
  it("the filter controls a tab panel labelled by the active tab", async () => {
    mockGql({ feedbackBoard: [fb("x", "NEGATIVE", "Too salty")] });
    renderPage(<FeedbackRoute />);
    await screen.findByText("said Too salty");
    const panel = screen.getByRole("tabpanel");
    const active = screen.getByRole("tab", { name: "All (1)" });
    expect(active.getAttribute("aria-controls")).toBe(panel.id);
    expect(panel.getAttribute("aria-labelledby")).toBe(active.id);
    // Tab from the filter reaches the feedback.
    expect(panel.tabIndex).toBe(0);
  });
  it("shows the sentiment and category in words, not colour alone", async () => {
    mockGql({
      feedbackBoard: [
        { ...fb("x", "NEGATIVE", "Too salty"), category: "PRICE" },
      ],
    });
    renderPage(<FeedbackRoute />);
    const bubble = (await screen.findByText("said Too salty")).closest(
      "article",
    ) as HTMLElement;
    expect(bubble.textContent).toContain("Unhappy · Price · Too salty");
    expect(bubble.getAttribute("data-sentiment")).toBe("NEGATIVE");
  });
});

describe.each([
  [
    "demand",
    "demandBoard",
    <DemandRoute key="d" />,
    MOCK_DEMAND[0].itemName,
    /No one asked/,
  ],
  [
    "feedback",
    "feedbackBoard",
    <FeedbackRoute key="f" />,
    MOCK_FEEDBACK[0].excerpt,
    /No feedback today/,
  ],
])("%s board", (name, field, page, demo, empty) => {
  it("shows a skeleton, never demo rows, while loading", () => {
    mockGql({ [field]: never });
    renderPage(page);
    expect(screen.getByRole("status", { name: /Loading/ })).toBeTruthy();
    expect(screen.queryByText(demo)).toBeNull();
  });
  it("shows an empty board as empty, never as demo rows", async () => {
    mockGql({ [field]: [] });
    renderPage(page);
    expect(await screen.findByText(empty)).toBeTruthy();
    expect(screen.queryByText(demo)).toBeNull();
    expect(screen.queryByText(/Could not load/)).toBeNull();
  });
  it.each([
    ["an error", { [field]: new Error("boom") }, "boom"],
    ["no data", { "*": null }, "Empty reply"],
  ])(
    "says why loading failed after %s, and that the rows are demo data",
    async (_, replies, text) => {
      mockGql(replies);
      renderPage(page);
      const note = await screen.findByText(
        new RegExp(`Could not load live ${name}: ${text}`),
      );
      expect(note.textContent).toContain("Showing demo data");
      expect(screen.getAllByText(demo).length).toBeGreaterThan(0);
    },
  );
  it("keeps the owner's own rows after a later failure, without the demo label", async () => {
    const own = {
      ...MOCK_DEMAND[0],
      ...MOCK_FEEDBACK[0],
      id: "x",
      itemName: "Own",
      excerpt: "Own",
    };
    const replies: Record<string, unknown> = { [field]: [own] };
    mockGql(replies);
    renderPage(
      <>
        {page}
        <Reload />
      </>,
    );
    await screen.findAllByText("Own");
    replies[field] = new Error("down");
    await reload();
    const note = await screen.findByText(/Could not load/);
    expect(note.textContent).not.toContain("demo data");
    expect(screen.getAllByText("Own").length).toBeGreaterThan(0);
  });
});
