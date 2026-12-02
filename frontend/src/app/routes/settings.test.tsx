import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { readShop, writeShop } from "@/lib/session/stored-shop";
import { useSessionActions } from "@/lib/session/session-context";
import { deferred, mockGql } from "@/testing/mock-gql";
import { renderPage, TEST_SHOP } from "@/testing/render-page";
import { SettingsRoute } from "./settings";

let session: ReturnType<typeof useSessionActions>;
function Capture() {
  session = useSessionActions();
  return null;
}
const view = () =>
  renderPage(
    <>
      <Capture />
      <SettingsRoute />
    </>,
  );
const name = () => screen.getByDisplayValue<HTMLInputElement>(/Store|Shop/);
const type = (value: string) => fireEvent.change(name(), { target: { value } });
const save = () =>
  fireEvent.click(screen.getByRole("button", { name: "Save Settings" }));
const page = () => document.body.textContent ?? "";

describe("SettingsRoute", () => {
  it("saves the edited shop and keeps it", async () => {
    const calls = mockGql({ updateShopSettings: {} });
    view();
    expect(name().value).toBe("Rina Store");
    type("Rina New Store");
    save();
    await waitFor(() => expect(page()).toContain("Saved"));
    expect(calls[0].variables).toEqual({
      shopId: "shop-9",
      input: {
        name: "Rina New Store",
        ownerName: "Rina Das",
        preferredLanguage: "en-IN",
        timezone: "Asia/Kolkata",
      },
    });
    expect(readShop()).toEqual({ ...TEST_SHOP, name: "Rina New Store" });
  });
  it("switches to the saved language, even if the app's was changed meanwhile", async () => {
    const { pending, reply } = deferred("shopId");
    mockGql({ updateShopSettings: reply });
    view();
    const select = screen.getByRole("combobox");
    fireEvent.change(select, { target: { value: "bn-IN" } });
    const form = select.closest("form");
    if (form) fireEvent.submit(form);
    await waitFor(() => expect(pending["shop-9"]).toBeTruthy());
    fireEvent.change(select, { target: { value: "hi-IN" } });
    expect(localStorage.getItem("vbk_lang")).toBe("hi-IN");
    await act(async () => pending["shop-9"]({}));
    expect(localStorage.getItem("vbk_lang")).toBe("bn-IN");
    expect(readShop().preferredLanguage).toBe("bn-IN");
  });
  it.each([
    ["success", {}, "Saved"],
    ["failure", new Error("boom"), "boom"],
  ])(
    "clears the last %s message before saving again",
    async (_, first, text) => {
      const replies: Record<string, unknown> = { updateShopSettings: first };
      mockGql(replies);
      view();
      save();
      // The result is a toast now: assert it, dismiss it, then re-save.
      await waitFor(() => expect(page()).toContain(text));
      const toastEl = screen
        .getAllByRole("button", { name: "Dismiss" })
        .find((b) => b.closest("[role='status'], [role='alert']"));
      if (toastEl) fireEvent.click(toastEl);
      await waitFor(() => expect(page()).not.toContain(text));
      replies.updateShopSettings = () => new Promise(() => {});
      save();
      expect(page()).not.toContain(text);
    },
  );
  it("doesn't reload the page", () => {
    mockGql({ updateShopSettings: {} });
    view();
    const form = name().closest("form");
    expect(form && fireEvent.submit(form)).toBe(false);
  });
  it("reports a failure and stores nothing", async () => {
    mockGql({ updateShopSettings: new Error("boom") });
    view();
    type("Rina New Store");
    save();
    await waitFor(() => expect(page()).toContain("boom"));
    expect(page()).not.toContain("Saved");
    expect(readShop()).toEqual(TEST_SHOP);
  });
  it.each([
    ["signing out", () => session.logout(), null],
    [
      "another account signing in",
      () => {
        session.logout();
        session.login("b", { ...TEST_SHOP, id: "shop-2", name: "B Store" });
      },
      "shop-2",
    ],
  ])("a slow save can't touch the session after %s", async (_, change, id) => {
    const { pending, reply } = deferred("shopId");
    mockGql({ updateShopSettings: reply });
    view();
    save();
    await waitFor(() => expect(pending["shop-9"]).toBeTruthy());
    act(change);
    await act(async () => pending["shop-9"]({}));
    const stored = localStorage.getItem("vbk_shop");
    expect(stored && (JSON.parse(stored) as { id: string }).id).toBe(id);
    expect(page()).not.toContain("Saved");
  });
  it("an older form never overwrites what was stored since", () => {
    mockGql({});
    view();
    writeShop({ ...TEST_SHOP, name: "Elsewhere" });
    expect(readShop().name).toBe("Elsewhere");
  });
});
