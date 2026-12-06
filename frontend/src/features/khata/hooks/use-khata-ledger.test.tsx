import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { useQueryClient } from "@tanstack/react-query";
import { MOCK_KHATA } from "@/lib/mock";
import { writeShop } from "@/lib/session/stored-shop";
import { deferred, mockGql } from "@/testing/mock-gql";
import { TEST_SHOP } from "@/testing/render-page";
import { TestProvider } from "@/testing/test-provider";
import { KhataLine } from "../components/khata-line";
import { useKhataLedger } from "./use-khata-ledger";

const row = (id: string, more: object = {}) => ({
  id,
  amount: 100,
  type: "CREDIT",
  excerpt: "x",
  confidence: 0.9,
  needsReview: false,
  confirmed: true,
  customer: { name: "Rina" },
  items: [],
  ...more,
});
const unsure = { needsReview: true, confirmed: false };
const setup = () =>
  renderHook(() => ({ ...useKhataLedger(), client: useQueryClient() }), {
    wrapper: TestProvider,
  }).result;
type Result = ReturnType<typeof setup>;
const ids = (r: Result) => r.current.rows.map((x) => x.id);
const loaded = (r: Result, expected: string[]) =>
  waitFor(() => expect(ids(r)).toEqual(expected));

beforeEach(() => writeShop(TEST_SHOP));

describe("useKhataLedger: loading", () => {
  it("asks for the signed-in shop and maps every field", async () => {
    const calls = mockGql({
      khataLedger: [
        row("a", {
          dueHint: "month end",
          paidAmount: 40,
          items: [{ name: "Rice", quantity: "2 kg" }],
        }),
        {
          id: "b",
          amount: null,
          excerpt: "y",
          confidence: 0.5,
          needsReview: true,
        },
      ],
    });
    const result = setup();
    await loaded(result, ["a", "b"]);
    expect(calls).toEqual([
      { field: "khataLedger", variables: { shopId: "shop-9" } },
    ]);
    expect(result.current.rows[0]).toEqual({
      id: "a",
      amount: 100,
      type: "CREDIT",
      excerpt: "x",
      confidence: 0.9,
      needsReview: false,
      confirmed: true,
      customerName: "Rina",
      items: [{ name: "Rice", quantity: "2 kg" }],
      dueHint: "month end",
      paidAmount: 40,
      createdAt: "",
    });
    expect(result.current.rows[1]).toMatchObject({
      customerName: "Unknown customer",
      items: [],
      type: "CREDIT",
      confirmed: false,
    });
    // 100 on credit, 40 of it marked paid: 60 due, as the backend counts it (§6.4).
    expect(result.current.dues).toEqual({ Rina: 60 });
    expect(result.current.isDemo).toBe(false);
  });
  it("keeps each shop's rows apart", async () => {
    mockGql({ khataLedger: [row("a")] });
    const result = setup();
    await loaded(result, ["a"]);
    const keys = result.current.client
      .getQueryCache()
      .getAll()
      .map((q) => q.queryKey);
    expect(keys).toEqual([["khata", "shop-9"]]);
  });
  it("shows an empty ledger as empty, never as demo rows", async () => {
    const calls = mockGql({ khataLedger: [] });
    const result = setup();
    await waitFor(() => expect(calls).toHaveLength(1));
    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.rows).toEqual([]);
    expect(result.current.isDemo).toBe(false);
    expect(result.current.error).toBe("");
  });
  it("shows no rows at all while loading", () => {
    mockGql({ khataLedger: () => new Promise(() => {}) });
    const result = setup();
    expect(result.current.isLoading).toBe(true);
    expect(result.current.rows).toEqual([]);
    expect(result.current.isDemo).toBe(false);
  });
  it.each([
    ["an error", { khataLedger: new Error("boom") }],
    ["no data", { "*": null }],
    ["a null ledger", { khataLedger: null }],
  ])("shows labelled demo rows for %s", async (_, replies) => {
    const calls = mockGql(replies);
    const result = setup();
    await waitFor(() => expect(calls).toHaveLength(1));
    await waitFor(() => expect(result.current.client.isFetching()).toBe(0));
    expect(result.current.rows).toEqual(MOCK_KHATA);
    expect(result.current.isDemo).toBe(true);
  });
  it("explains a failed load", async () => {
    mockGql({ khataLedger: new Error("boom") });
    const result = setup();
    await waitFor(() =>
      expect(result.current.error).toBe("Could not load live khata: boom."),
    );
  });
  it("a later failure keeps the owner's own rows, not labelled as demo", async () => {
    const replies: Record<string, unknown> = { khataLedger: [row("a")] };
    mockGql(replies);
    const result = setup();
    await loaded(result, ["a"]);
    replies.khataLedger = new Error("down");
    await act(() => result.current.client.refetchQueries());
    await waitFor(() => expect(result.current.error).toContain("down"));
    expect(ids(result)).toEqual(["a"]);
    expect(result.current.isDemo).toBe(false);
  });
});

describe("useKhataLedger: demo rows are always labelled", () => {
  const reload = (r: Result) => act(() => r.current.client.refetchQueries());
  it("an empty ledger after real rows stays empty, even when a later load fails", async () => {
    const replies: Record<string, unknown> = { khataLedger: [row("a")] };
    mockGql(replies);
    const result = setup();
    await loaded(result, ["a"]);
    replies.khataLedger = [];
    await reload(result);
    await loaded(result, []);
    replies.khataLedger = new Error("down");
    await reload(result);
    await waitFor(() => expect(result.current.error).toContain("down"));
    expect(result.current.rows).toEqual([]);
    expect(result.current.isDemo).toBe(false);
  });
  it("an action on a demo row changes nothing", async () => {
    const calls = mockGql({
      khataLedger: new Error("boom"),
      confirmExtraction: true,
    });
    const result = setup();
    await waitFor(() => expect(result.current.isDemo).toBe(true));
    act(() => result.current.review("k2", true));
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(result.current.rows).toEqual(MOCK_KHATA);
    expect(result.current.isDemo).toBe(true);
  });
  it("and real rows stop being demo", async () => {
    const replies: Record<string, unknown> = { khataLedger: new Error("boom") };
    mockGql(replies);
    const result = setup();
    await waitFor(() => expect(result.current.isDemo).toBe(true));
    replies.khataLedger = [row("a")];
    await reload(result);
    await loaded(result, ["a"]);
    expect(result.current.isDemo).toBe(false);
  });
});

describe("useKhataLedger: errors", () => {
  it("a review clears the last error", async () => {
    const replies: Record<string, unknown> = {
      khataLedger: [row("a", unsure)],
      confirmExtraction: new Error("down"),
    };
    mockGql(replies);
    const result = setup();
    await loaded(result, ["a"]);
    act(() => result.current.review("a", true));
    await waitFor(() => expect(result.current.error).toContain("down"));
    replies.confirmExtraction = () => new Promise(() => {});
    act(() => result.current.review("a", true));
    expect(result.current.error).toBe("");
  });
  it("an action's error is shown over the load's", async () => {
    mockGql({
      khataLedger: new Error("boom"),
      markKhataPaid: new Error("down"),
    });
    const result = setup();
    await waitFor(() => expect(result.current.error).toContain("boom"));
    act(() => result.current.markPaid("k1"));
    await waitFor(() =>
      expect(result.current.error).toBe("Mark Paid failed: down"),
    );
  });
  it("an action before anything has loaded stores nothing", async () => {
    mockGql({ khataLedger: new Error("boom"), markKhataPaid: {} });
    const result = setup();
    await waitFor(() => expect(result.current.error).toContain("boom"));
    act(() => result.current.markPaid("k1"));
    await waitFor(() => expect(result.current.error).toContain("boom"));
    expect(
      result.current.client.getQueryData(["khata", "shop-9"]),
    ).toBeUndefined();
  });
});

describe("useKhataLedger: mark paid", () => {
  it("changes that row only, and only after the server confirms", async () => {
    const { pending, reply } = deferred("khataEntryId");
    const calls = mockGql({
      khataLedger: [row("a", { amount: 250 }), row("b")],
      markKhataPaid: reply,
    });
    const result = setup();
    await loaded(result, ["a", "b"]);
    const other = result.current.rows[1];
    act(() => result.current.markPaid("a"));
    await waitFor(() => expect(pending.a).toBeTruthy());
    expect(calls[1]).toEqual({
      field: "markKhataPaid",
      variables: { khataEntryId: "a", amount: null },
    });
    expect(result.current.rows[0].paidAmount).toBeUndefined();
    await act(async () => pending.a({ id: "a", paidAmount: 250 }));
    await waitFor(() => expect(result.current.rows[0].paidAmount).toBe(250));
    expect(result.current.rows[1]).toBe(other);
    // Nothing was loading, so nothing is loaded again.
    expect(calls).toHaveLength(2);
  });
  it("leaves the row alone and reports a failure, then clears it on the next try", async () => {
    const replies: Record<string, unknown> = {
      khataLedger: [row("a")],
      markKhataPaid: new Error("down"),
    };
    mockGql(replies);
    const result = setup();
    await loaded(result, ["a"]);
    act(() => result.current.markPaid("a"));
    await waitFor(() =>
      expect(result.current.error).toBe("Mark Paid failed: down"),
    );
    expect(result.current.rows[0].paidAmount).toBeUndefined();
    replies.markKhataPaid = {};
    act(() => result.current.markPaid("a"));
    expect(result.current.error).toBe("");
    await waitFor(() => expect(result.current.rows[0].paidAmount).toBe(100));
  });
  it("reports the first failure even after a second payment was started", async () => {
    const { pending, reply } = deferred("khataEntryId");
    mockGql({ khataLedger: [row("a"), row("b")], markKhataPaid: reply });
    const result = setup();
    await loaded(result, ["a", "b"]);
    act(() => result.current.markPaid("a"));
    act(() => result.current.markPaid("b"));
    await waitFor(() => expect(Object.keys(pending)).toEqual(["a", "b"]));
    await act(async () => pending.a(new Error("down")));
    await waitFor(() => expect(result.current.error).toContain("down"));
  });
  it("doesn't throw away a reload that was on its way", async () => {
    let load: unknown = [row("a")];
    mockGql({ khataLedger: () => load, markKhataPaid: {} });
    const result = setup();
    await loaded(result, ["a"]);
    // A reload starts and hangs; the owner pays; the next load has a new row.
    load = new Promise(() => {});
    void act(() => void result.current.client.refetchQueries());
    await waitFor(() => expect(result.current.client.isFetching()).toBe(1));
    load = [row("a", { paidAmount: 100 }), row("new")];
    act(() => result.current.markPaid("a"));
    await loaded(result, ["a", "new"]);
    expect(result.current.rows[0].paidAmount).toBe(100);
  });
  it("an older reload can't undo the payment on screen", async () => {
    let finishReload = (_: unknown) => {};
    let load: unknown = [row("a")];
    mockGql({ khataLedger: () => load, markKhataPaid: {} });
    const result = setup();
    await loaded(result, ["a"]);
    load = new Promise((r) => (finishReload = r));
    void act(() => void result.current.client.refetchQueries());
    await waitFor(() => expect(result.current.client.isFetching()).toBe(1));
    load = new Promise(() => {});
    act(() => result.current.markPaid("a"));
    await waitFor(() => expect(result.current.rows[0].paidAmount).toBe(100));
    await act(async () => finishReload([row("a")]));
    expect(result.current.rows[0].paidAmount).toBe(100);
  });
  it("acting during the first load never turns the ledger into demo rows", async () => {
    let finish = (_: unknown) => {};
    const first = new Promise((r) => (finish = r));
    let loads = 0;
    mockGql({
      khataLedger: () => (loads++ ? [row("real")] : first),
      markKhataPaid: {},
    });
    const result = setup();
    act(() => result.current.markPaid("k1"));
    await loaded(result, ["real"]);
    await act(async () => finish([row("real")]));
    expect(ids(result)).toEqual(["real"]);
    expect(result.current.isDemo).toBe(false);
  });
});

describe("useKhataLedger: review", () => {
  it.each([
    [true, "confirmExtraction"],
    [false, "dismissExtraction"],
  ])("accept=%s calls %s for that row", async (accept, field) => {
    const calls = mockGql({
      khataLedger: [row("a", unsure), row("b", unsure)],
      [field]: true,
    });
    const result = setup();
    await loaded(result, ["a", "b"]);
    const other = result.current.rows[1];
    act(() => result.current.review("a", accept));
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(calls[1]).toEqual({ field, variables: { id: "a", kind: "KHATA" } });
    if (accept) {
      await waitFor(() =>
        expect(result.current.rows[0]).toMatchObject({
          id: "a",
          needsReview: false,
          confirmed: true,
        }),
      );
      expect(result.current.rows[1]).toBe(other);
    } else await loaded(result, ["b"]);
  });
  it("dismissing the last row leaves an empty list, not demo rows", async () => {
    mockGql({ khataLedger: [row("a", unsure)], dismissExtraction: true });
    const result = setup();
    await loaded(result, ["a"]);
    act(() => result.current.review("a", false));
    await loaded(result, []);
  });
  it.each([
    [true, "confirmExtraction", "Confirm failed: down"],
    [false, "dismissExtraction", "Dismiss failed: down"],
  ])(
    "accept=%s reports a failure and keeps the row",
    async (accept, field, text) => {
      mockGql({ khataLedger: [row("a", unsure)], [field]: new Error("down") });
      const result = setup();
      await loaded(result, ["a"]);
      act(() => result.current.review("a", accept));
      await waitFor(() => expect(result.current.error).toBe(text));
      expect(result.current.rows[0]).toMatchObject({
        id: "a",
        needsReview: true,
      });
    },
  );
});

it("only changed rows re-render: stable callbacks, memoized cards", async () => {
  mockGql({ khataLedger: [row("a")] });
  const result = setup();
  const { markPaid, review } = result.current;
  await loaded(result, ["a"]);
  expect(result.current.markPaid).toBe(markPaid);
  expect(result.current.review).toBe(review);
  expect(KhataLine).toMatchObject({ $$typeof: Symbol.for("react.memo") });
});
