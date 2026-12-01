import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { useQueryClient } from "@tanstack/react-query";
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
  it("uses live totals, with demo lists for what the API omits", async () => {
    const calls = mockGql({
      dashboard: { totalKhataGivenToday: 5, openDuesCount: 0, topDemand: [] },
    });
    const result = setup();
    await waitFor(() =>
      expect(result.current.dashboard.totalKhataGivenToday).toBe(5),
    );
    expect(result.current.dashboard).toMatchObject({
      openDuesCount: 0,
      topDemand: MOCK_DASHBOARD.topDemand,
      latestFeedback: MOCK_DASHBOARD.latestFeedback,
    });
    expect(result.current.loadError).toBeNull();
    expect(result.current.isDemo).toBe(false);
    expect(calls[0].variables).toEqual({ shopId: "shop-9", date: todayISO() });
    expect(result.current.client.getQueryCache().getAll()[0].queryKey).toEqual([
      "dashboard",
      "shop-9",
      todayISO(),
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
    ["an error", { dashboard: new Error("boom") }, true],
    ["a null dashboard", { dashboard: null }, false],
    ["no data", { "*": null }, false],
  ])("falls back to demo data for %s", async (_, replies, fails) => {
    const calls = mockGql(replies);
    const result = setup();
    await waitFor(() => expect(calls).toHaveLength(1));
    await waitFor(() => expect(result.current.client.isFetching()).toBe(0));
    await waitFor(() => expect(!!result.current.loadError).toBe(fails));
    expect(result.current.dashboard).toEqual(MOCK_DASHBOARD);
    expect(result.current.isDemo).toBe(true);
  });
  it("a later failure keeps the owner's figures, not labelled as demo", async () => {
    const replies: Record<string, unknown> = {
      dashboard: { totalKhataGivenToday: 5 },
    };
    mockGql(replies);
    const result = setup();
    await waitFor(() => expect(result.current.isDemo).toBe(false));
    replies.dashboard = new Error("down");
    await act(() => result.current.client.refetchQueries());
    await waitFor(() => expect(result.current.loadError).not.toBeNull());
    expect(result.current.dashboard.totalKhataGivenToday).toBe(5);
    expect(result.current.isDemo).toBe(false);
  });
  it("labels demo figures even after live ones were cached", async () => {
    const replies: Record<string, unknown> = {
      dashboard: { totalKhataGivenToday: 5 },
    };
    mockGql(replies);
    const result = setup();
    await waitFor(() => expect(result.current.isDemo).toBe(false));
    replies.dashboard = null;
    await act(() => result.current.client.refetchQueries());
    await waitFor(() => expect(result.current.isDemo).toBe(true));
    replies.dashboard = new Error("down");
    await act(() => result.current.client.refetchQueries());
    expect(result.current.dashboard).toEqual(MOCK_DASHBOARD);
    expect(result.current.isDemo).toBe(true);
  });
});
