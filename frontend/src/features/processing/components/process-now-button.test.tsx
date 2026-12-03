import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { todayISO } from "@/lib/types";
import { mockGql } from "@/testing/mock-gql";
import { renderPage, TEST_SHOP } from "@/testing/render-page";
import { ProcessNowButton } from "./process-now-button";

// Moved from the dashboard tests: Process Now now lives in the app shell.
const run = () =>
  screen.getByRole("button", { name: /Process Now|Processing/ });
const page = () => document.body.textContent ?? "";
const processes = (calls: { field: string }[]) =>
  calls.filter((c) => c.field === "triggerProcessing").length;
beforeEach(() => {
  window.location.hash = "";
});

describe("ProcessNowButton", () => {
  it("processes today's audio once per tap and reports the result", async () => {
    let finish = (_: unknown) => {};
    const calls = mockGql({
      triggerProcessing: () => new Promise((r) => (finish = r)),
    });
    renderPage(<ProcessNowButton />);
    fireEvent.click(run());
    fireEvent.click(run());
    await waitFor(() => expect(run().textContent).toContain("Processing"));
    expect(run().getAttribute("aria-busy")).toBe("true");
    expect(calls.filter((c) => c.field === "triggerProcessing")).toEqual([
      {
        field: "triggerProcessing",
        variables: { shopId: "shop-9", date: todayISO(TEST_SHOP.timezone) },
      },
    ]);
    finish({ state: "DONE", message: "2 chunks" });
    await waitFor(() => expect(page()).toContain("Processing DONE: 2 chunks"));
    expect(run().textContent).toContain("Process Now");
    expect(run().getAttribute("aria-busy")).toBeNull();
  });

  it("does not end the message with a colon when the server sends none", async () => {
    mockGql({ triggerProcessing: { state: "DONE" } });
    renderPage(<ProcessNowButton />);
    fireEvent.click(run());
    await waitFor(() => expect(page()).toContain("Processing DONE"));
    expect(page()).not.toContain("DONE:");
  });

  it.each([
    ["an error", { triggerProcessing: new Error("boom") }, "boom"],
    ["an empty answer", { triggerProcessing: null }, "Empty reply"],
    ["no data", { "*": null }, "Empty reply"],
  ])("never swallows %s", async (_, replies, text) => {
    mockGql(replies);
    renderPage(<ProcessNowButton />);
    fireEvent.click(run());
    await waitFor(() => expect(page()).toContain("Process Now failed"));
    expect(page()).toContain(text);
    expect(screen.getByRole("alert").textContent).toContain(text);
  });

  describe("leaving and coming back", () => {
    const visit = () => {
      const view = renderPage(<ProcessNowButton key="1" />);
      return {
        leave: () => view.rerender(<p>Elsewhere</p>),
        comeBack: () => view.rerender(<ProcessNowButton key="2" />),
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
        await waitFor(() => expect(run().textContent).toContain("Processing"));
        leave();
        comeBack();
        expect(run().textContent).toContain("Processing");
        fireEvent.click(run());
        await act(async () => finish(reply));
        await waitFor(() => expect(page()).toContain(text));
        expect(run().textContent).not.toContain("Processing");
        expect(processes(calls)).toBe(1);
      },
    );
    it("after it finished shows nothing old, and can run again", async () => {
      const calls = mockGql({ triggerProcessing: { state: "DONE" } });
      const { leave, comeBack } = visit();
      fireEvent.click(run());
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
