import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { useQueryClient } from "@tanstack/react-query";
import { OPS } from "@/lib/api";
import { MOCK_DASHBOARD, MOCK_DEMAND, MOCK_FEEDBACK } from "@/lib/mock";
import { writeShop } from "@/lib/session/stored-shop";
import { todayISO } from "@/lib/types";
import { mockGql } from "@/testing/mock-gql";
import { TEST_SHOP } from "@/testing/render-page";
import { TestProvider } from "@/testing/test-provider";
import { useDashboard } from "./get-dashboard";

const setup = () =>
  renderHook(() => ({ ...useDashboard(), client: useQueryClient() }), {
    wrapper: TestProvider,
  }).result;

beforeEach(() => writeShop(TEST_SHOP));

describe("useDashboard", () => {
  it("asks for the lists it shows", () => {
    expect(OPS.dashboard).toContain("topDemand{");
    expect(OPS.dashboard).toContain("latestFeedback{");
  });

  it("shows nothing invented while loading", () => {
    mockGql({ dashboard: () => new Promise(() => {}) });
    const result = setup();
    expect(result.current.dashboard).toBeNull();
    expect(result.current.isDemo).toBe(false);
    expect(result.current.loadError).toBeNull();
  });

  it("uses live figures, and keeps an empty live list empty", async () => {
    const calls = mockGql({
      dashboard: { totalKhataGivenToday: 5, openDuesCount: 0, topDemand: [] },
    });
    const result = setup();
    await waitFor(() =>
      expect(result.current.dashboard?.totalKhataGivenToday).toBe(5),
    );
    expect(result.current.dashboard).toMatchObject({
      openDuesCount: 0,
      totalRecoveredToday: 0,
      topDemand: [],
      latestFeedback: [],
    });
    expect(result.current.loadError).toBeNull();
    expect(result.current.isDemo).toBe(false);
    expect(calls[0].variables).toEqual({
      shopId: "shop-9",
      date: todayISO(TEST_SHOP.timezone),
    });
    expect(result.current.client.getQueryCache().getAll()[0].queryKey).toEqual([
      "dashboard",
      "shop-9",
      todayISO(TEST_SHOP.timezone),
    ]);
  });

  it("uses live lists when there are any", async () => {
    const topDemand = [MOCK_DEMAND[2]];
    const latestFeedback = [MOCK_FEEDBACK[1]];
    mockGql({ dashboard: { topDemand, latestFeedback } });
    const result = setup();
    await waitFor(() =>
      expect(result.current.dashboard).toMatchObject({
        topDemand,
        latestFeedback,
      }),
    );
  });

  it.each([
    ["an error", { dashboard: new Error("boom") }, "boom"],
    ["a null dashboard", { dashboard: null }, "Empty reply"],
    ["no data", { "*": null }, "Empty reply"],
  ])("shows labelled demo data after %s", async (_, replies, text) => {
    mockGql(replies);
    const result = setup();
    await waitFor(() => expect(result.current.loadError).not.toBeNull());
    expect(String(result.current.loadError)).toContain(text);
    expect(result.current.dashboard).toEqual(MOCK_DASHBOARD);
    expect(result.current.isDemo).toBe(true);
  });

  it("a later failure keeps the owner's figures, not labelled as demo", async () => {
    const replies: Record<string, unknown> = {
      dashboard: { totalKhataGivenToday: 5 },
    };
    mockGql(replies);
    const result = setup();
    await waitFor(() => expect(result.current.dashboard).not.toBeNull());
    for (const next of [new Error("down"), null]) {
      replies.dashboard = next;
      await act(() => result.current.client.refetchQueries());
      await waitFor(() => expect(result.current.loadError).not.toBeNull());
      expect(result.current.dashboard?.totalKhataGivenToday).toBe(5);
      expect(result.current.isDemo).toBe(false);
    }
  });
});
