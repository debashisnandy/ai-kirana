import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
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
  it("shows the signed-in shop's id and copies it", async () => {
    mockGql({});
    const writeText = vi.fn(async () => {});
    vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
    view();
    expect(screen.getByLabelText<HTMLInputElement>("Shop ID").value).toBe(
      "shop-9",
    );
    expect(screen.getByLabelText<HTMLInputElement>("Shop ID").readOnly).toBe(
      true,
    );
    fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    await waitFor(() => expect(page()).toContain("Shop ID copied"));
    expect(writeText).toHaveBeenCalledWith("shop-9");
  });
  it("says so when the browser refuses to copy", async () => {
    mockGql({});
    vi.stubGlobal("navigator", {
      ...navigator,
      clipboard: { writeText: vi.fn().mockRejectedValue(new Error("denied")) },
    });
    view();
    fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    await waitFor(() => expect(page()).toContain("Could not copy"));
  });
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
  it("clears the last success toast before saving again", async () => {
    const replies: Record<string, unknown> = { updateShopSettings: {} };
    mockGql(replies);
    view();
    save();
    await waitFor(() => expect(page()).toContain("Saved"));
    fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
    await waitFor(() => expect(page()).not.toContain("Saved"));
    replies.updateShopSettings = () => new Promise(() => {});
    save();
    expect(page()).not.toContain("Saved");
  });
  it("shows a failure inline, beside Save, and clears it on the next try", async () => {
    const replies: Record<string, unknown> = {
      updateShopSettings: new Error("boom"),
    };
    mockGql(replies);
    view();
    save();
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain(
      "Save failed. Settings were NOT saved. boom",
    );
    // Not a toast, which could cover the Save button until dismissed.
    expect(
      screen.getByRole("region", { name: "Notifications" }).textContent,
    ).toBe("");
    replies.updateShopSettings = () => new Promise(() => {});
    save();
    expect(screen.queryByRole("alert")).toBeNull();
  });
  it("checks the name and the time zone before sending anything", async () => {
    const calls = mockGql({ updateShopSettings: {} });
    view();
    type("   ");
    fireEvent.change(screen.getByDisplayValue("Asia/Kolkata"), {
      target: { value: "Mars/Olympus" },
    });
    save();
    expect(screen.getByText("Enter the shop name.")).toBeTruthy();
    expect(screen.getByText(/does not know this time zone/)).toBeTruthy();
    expect(
      screen.getByLabelText("Shop Name").getAttribute("aria-invalid"),
    ).toBe("true");
    expect(calls).toHaveLength(0);
  });
  it("moves focus to the first field to fix, and links its message", () => {
    mockGql({ updateShopSettings: {} });
    view();
    type("   ");
    save();
    const field = screen.getByLabelText("Shop Name");
    expect(document.activeElement).toBe(field);
    const error = document.getElementById(
      field.getAttribute("aria-errormessage") ?? "",
    );
    expect(error?.textContent).toBe("Enter the shop name.");
  });
  it("accepts a zone with stray spaces, and saves it trimmed", async () => {
    const calls = mockGql({ updateShopSettings: {} });
    view();
    fireEvent.change(screen.getByDisplayValue("Asia/Kolkata"), {
      target: { value: " Asia/Kathmandu " },
    });
    save();
    await waitFor(() => expect(calls).toHaveLength(1));
    expect((calls[0].variables.input as { timezone: string }).timezone).toBe(
      "Asia/Kathmandu",
    );
  });
  it("keeps what the server kept, not what was typed", async () => {
    mockGql({ updateShopSettings: { ...TEST_SHOP, ownerName: "Rina Das" } });
    view();
    fireEvent.change(screen.getByLabelText("Owner Name"), {
      target: { value: "" },
    });
    save();
    await waitFor(() => expect(page()).toContain("Saved"));
    expect(readShop().ownerName).toBe("Rina Das");
  });
  it("the Save button waits while saving", async () => {
    mockGql({ updateShopSettings: () => new Promise(() => {}) });
    view();
    save();
    await waitFor(() =>
      expect(
        screen
          .getByRole("button", { name: /Save Settings/ })
          .getAttribute("aria-busy"),
      ).toBe("true"),
    );
  });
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
