import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { todayISO } from "@/lib/types";
import { mockGql } from "@/testing/mock-gql";
import { renderPage } from "@/testing/render-page";
import { DashboardRoute } from "./dashboard";

const run = () => screen.getByRole("button", { name: /Process Now/ });
const page = () => document.body.textContent ?? "";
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
  it("processes today's audio once per tap and reports the result", async () => {
    let finish = (_: unknown) => {};
    const calls = mockGql({
      triggerProcessing: () => new Promise((r) => (finish = r)),
    });
    renderPage(<DashboardRoute />);
    fireEvent.click(run());
    fireEvent.click(run());
    await waitFor(() => expect(page()).toContain("Running"));
    expect(calls.filter((c) => c.field === "triggerProcessing")).toEqual([
      {
        field: "triggerProcessing",
        variables: { shopId: "shop-9", date: todayISO() },
      },
    ]);
    finish({ state: "DONE", message: "2 chunks" });
    await waitFor(() => expect(page()).toContain("DONE"));
    expect(page()).not.toContain("Running");
  });
  it.each([
    ["an error", { triggerProcessing: new Error("boom") }, "boom"],
    ["an empty answer", { triggerProcessing: null }, "Empty reply"],
    ["no data", { "*": null }, "Empty reply"],
  ])("never swallows %s", async (_, replies, text) => {
    mockGql(replies);
    renderPage(<DashboardRoute />);
    fireEvent.click(run());
    await waitFor(() => expect(page()).toContain(text));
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
  describe("leaving and coming back", () => {
    const processes = (calls: { field: string }[]) =>
      calls.filter((c) => c.field === "triggerProcessing").length;
    const visit = () => {
      const view = renderPage(<DashboardRoute key="1" />);
      return {
        leave: () => view.rerender(<p>Elsewhere</p>),
        comeBack: () => view.rerender(<DashboardRoute key="2" />),
      };
    };
    it.each([
      ["result", { state: "DONE", message: "2 chunks" }, "DONE"],
      ["failure", new Error("boom"), "boom"],
    ])(
      "while it runs shows that it runs, then its %s",
      async (_, reply, text) => {
        let finish = (_: unknown) => {};
        const calls = mockGql({
          triggerProcessing: () => new Promise((r) => (finish = r)),
        });
        const { leave, comeBack } = visit();
        fireEvent.click(run());
        await waitFor(() => expect(page()).toContain("Running"));
        leave();
        comeBack();
        expect(page()).toContain("Running");
        fireEvent.click(run());
        await act(async () => finish(reply));
        await waitFor(() => expect(page()).toContain(text));
        expect(page()).not.toContain("Running");
        expect(processes(calls)).toBe(1);
      },
    );
    it("after it finished shows nothing old, and can run again", async () => {
      const calls = mockGql({ triggerProcessing: { state: "DONE" } });
      const { leave, comeBack } = visit();
      fireEvent.click(run());
      // The result is a toast now: assert it, dismiss it, then revisit.
      await waitFor(() => expect(page()).toContain("DONE"));
      fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
      await waitFor(() => expect(page()).not.toContain("DONE"));
      leave();
      comeBack();
      expect(page()).not.toContain("DONE");
      await act(async () => void (await new Promise((r) => setTimeout(r, 5))));
      fireEvent.click(run());
      await waitFor(() => expect(page()).toContain("DONE"));
      expect(processes(calls)).toBe(2);
    });
  });
});
