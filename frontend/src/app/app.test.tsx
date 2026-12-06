import { StrictMode } from "react";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { MOCK_SHOP } from "@/lib/mock";
import { fakeIdentity } from "@/testing/fake-identity";
import { gqlError, mockGql } from "@/testing/mock-gql";
import { App } from ".";

const heading = (name: string) =>
  screen.findByRole("heading", { level: 1, name });
const go = (hash: string) =>
  act(async () => {
    window.location.hash = hash;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
const signedIn = () => localStorage.setItem("vbk_token", "tok");
/** Presses "Continue with Google" (the only way in). */
const login = async () =>
  fireEvent.click(
    await screen.findByRole("button", { name: "Continue with Google" }),
  );
const signedInAs = (token: string, shop: unknown) => ({
  status: "SIGNED_IN",
  email: "owner@example.test",
  displayName: "Owner",
  auth: { token, shop },
});
const logout = () =>
  fireEvent.click(screen.getAllByRole("button", { name: "Logout" })[0]);
const PAGES = [
  ["/", "Dashboard"],
  ["/device", "Device Simulator"],
  ["/khata", "Khata Book"],
  ["/demand", "Demand Board"],
  ["/feedback", "Feedback"],
  ["/reports", "Reports"],
  ["/chat", "AI Chat"],
  ["/settings", "Settings"],
] as const;

beforeEach(() => {
  window.location.hash = "";
});

describe("App", () => {
  it.each(PAGES)("%s opens %s", async (route, title) => {
    signedIn();
    window.location.hash = route;
    mockGql({});
    render(<App />);
    await heading(title);
  });
  it("links to every page and marks the current one", async () => {
    signedIn();
    window.location.hash = "/khata";
    mockGql({});
    render(<App />);
    await heading("Khata Book");
    const hrefs = screen
      .getAllByRole("link")
      .map((a) => a.getAttribute("href"));
    for (const [route] of PAGES) expect(hrefs).toContain(`#${route}`);
  });
  it("follows hash changes, and sends unknown ones to the dashboard", async () => {
    signedIn();
    mockGql({});
    render(<App />);
    await go("/demand");
    await heading("Demand Board");
    await go("/nope");
    await heading("Dashboard");
  });
  // Protects: a token the server no longer accepts (shop or account removed) sends the owner
  // back to sign-in, signed out of Google too, instead of an error on every page.
  it("a refused session returns to sign-in", async () => {
    signedIn();
    const identity = fakeIdentity();
    mockGql({ dashboard: gqlError("unauthenticated", "UNAUTHENTICATED") });
    render(<App identity={identity} />);
    await screen.findByRole("button", { name: "Continue with Google" });
    expect(localStorage.getItem("vbk_token")).toBeNull();
    expect(identity.signOut).toHaveBeenCalledTimes(1);
  });
  it("signs in, uses that shop, and signs out of both sessions", async () => {
    const shop = { ...MOCK_SHOP, id: "shop-7" };
    const calls = mockGql({ signInWithGoogle: signedInAs("tok", shop) });
    const google = fakeIdentity();
    render(<App identity={google} />);
    await login();
    await heading("Dashboard");
    await waitFor(() =>
      expect(
        calls.find((c) => c.field === "dashboard")?.variables,
      ).toMatchObject({ shopId: "shop-7" }),
    );
    logout();
    await heading("Voice Book Keeper");
    expect(localStorage.getItem("vbk_token")).toBeNull();
    expect(google.signOut).toHaveBeenCalledTimes(1);
  });
  it("a new Google account sets up its shop and every page uses the new shop's id", async () => {
    const shop = {
      id: "shop-84ca420b4596",
      name: "Das Store",
      ownerName: "Asha Das",
      preferredLanguage: "en-IN",
      timezone: "Asia/Kolkata",
    };
    const calls = mockGql({
      signInWithGoogle: {
        status: "NEEDS_REGISTRATION",
        email: "asha@example.test",
        displayName: "Asha Das",
        auth: null,
      },
      registerShop: { token: "tok-new", shop },
    });
    render(<App identity={fakeIdentity()} />);
    await login();
    fireEvent.change(await screen.findByLabelText("Shop Name"), {
      target: { value: "Das Store" },
    });
    fireEvent.change(screen.getByLabelText("Preferred Language"), {
      target: { value: "en-IN" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Create my shop" }));
    await heading("Dashboard");
    await waitFor(() =>
      expect(
        calls.find((c) => c.field === "dashboard")?.variables,
      ).toMatchObject({ shopId: shop.id }),
    );
    await go("/khata");
    await heading("Khata Book");
    await waitFor(() =>
      expect(
        calls.filter((c) => c.field === "khataLedger").map((c) => c.variables),
      ).toContainEqual({ shopId: shop.id }),
    );
    for (const c of calls.filter((c) => "shopId" in c.variables))
      expect(c.variables.shopId).toBe(shop.id);
  });
  it("never shows one account's cached data to the next, even for the same shop", async () => {
    signedIn();
    const replies: Record<string, unknown> = {
      signInWithGoogle: signedInAs("t2", MOCK_SHOP),
      dashboard: { totalKhataGivenToday: 777 },
    };
    mockGql(replies);
    render(<App identity={fakeIdentity()} />);
    await screen.findByText("₹777");
    logout();
    replies.dashboard = () => new Promise(() => {});
    await login();
    await heading("Dashboard");
    expect(screen.queryByText("₹777")).toBeNull();
  });
  it("switches language everywhere and remembers it", async () => {
    signedIn();
    mockGql({});
    render(<App />);
    fireEvent.change(screen.getByRole("combobox"), {
      target: { value: "bn-IN" },
    });
    await heading("ড্যাশবোর্ড");
    expect(document.documentElement.lang).toBe("bn");
    expect(localStorage.getItem("vbk_lang")).toBe("bn-IN");
  });
  it("loads once under StrictMode", async () => {
    signedIn();
    const calls = mockGql({ dashboard: { totalKhataGivenToday: 5 } });
    render(
      <StrictMode>
        <App />
      </StrictMode>,
    );
    await screen.findByText("₹5");
    // The dashboard also writes today's khata page: still one request each.
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(calls.map((c) => c.field).sort()).toEqual([
      "dashboard",
      "khataLedger",
    ]);
  });
});
