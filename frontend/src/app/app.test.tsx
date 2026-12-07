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
import { navigate } from "@/lib/router/navigate";
import type { Route } from "@/lib/router/routes";
import { fakeIdentity } from "@/testing/fake-identity";
import { gqlError, mockGql } from "@/testing/mock-gql";
import { App } from ".";
import { redirectLegacyHash } from "./legacy-redirect";

const heading = (name: string) =>
  screen.findByRole("heading", { level: 1, name });
const go = (path: Route) =>
  act(async () => {
    navigate(path);
  });
const visit = (url: string) => window.history.replaceState(null, "", url);
const signedIn = () => localStorage.setItem("vbk_token", "tok");
/** Presses "Continue with Google". */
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
  ["/dashboard", "Dashboard"],
  ["/dashboard/device", "Device Simulator"],
  ["/dashboard/khata", "Khata Book"],
  ["/dashboard/demand", "Demand Board"],
  ["/dashboard/feedback", "Feedback"],
  ["/dashboard/reports", "Reports"],
  ["/dashboard/chat", "AI Chat"],
  ["/dashboard/settings", "Settings"],
] as const;

beforeEach(() => {
  visit("/");
  document.title = "";
});

describe("App", () => {
  it.each(PAGES)("%s opens %s", async (route, title) => {
    signedIn();
    visit(route);
    mockGql({});
    render(<App />);
    await heading(title);
  });

  it("links to every page and marks the current one", async () => {
    signedIn();
    visit("/dashboard/khata");
    mockGql({});
    render(<App />);
    await heading("Khata Book");
    const hrefs = screen
      .getAllByRole("link")
      .map((a) => a.getAttribute("href"));
    for (const [route] of PAGES) expect(hrefs).toContain(route);
  });

  it("follows path navigation and renders not-found for unknown paths", async () => {
    signedIn();
    visit("/dashboard");
    mockGql({});
    render(<App />);
    await heading("Dashboard");
    await go("/dashboard/demand");
    await heading("Demand Board");
    await act(async () => {
      window.history.pushState(null, "", "/nope");
      window.dispatchEvent(new PopStateEvent("popstate"));
    });
    await heading("This page does not exist");
    expect(document.title).toContain("Page not found");
  });

  it("redirects signed-out visits on /dashboard/* to /auth?next=... and returns after sign-in", async () => {
    visit("/dashboard/reports");
    const shop = { ...MOCK_SHOP, id: "shop-7" };
    mockGql({ signInWithGoogle: signedInAs("tok", shop) });
    render(<App identity={fakeIdentity()} />);
    await screen.findByRole("button", { name: "Continue with Google" });
    expect(window.location.pathname).toBe("/auth");
    expect(window.location.search).toBe("?next=%2Fdashboard%2Freports");
    await login();
    await heading("Reports");
    expect(window.location.pathname).toBe("/dashboard/reports");
  });

  it("redirects signed-in visits on /auth to /dashboard or valid next", async () => {
    signedIn();
    visit("/auth");
    mockGql({});
    const { unmount } = render(<App />);
    await heading("Dashboard");
    expect(window.location.pathname).toBe("/dashboard");
    unmount();

    visit("/auth?next=%2Fdashboard%2Freports");
    render(<App />);
    await heading("Reports");
    expect(window.location.pathname).toBe("/dashboard/reports");
  });

  it("ignores unsafe next parameters on /auth", async () => {
    signedIn();
    visit("/auth?next=%2F%2Fevil.com");
    mockGql({});
    render(<App />);
    await heading("Dashboard");
    expect(window.location.pathname).toBe("/dashboard");
  });

  it("renders the landing page at / whether signed out or signed in", async () => {
    const { unmount } = render(<App />);
    await heading("You talk to customers. Galla writes the khata.");
    expect(
      screen
        .getAllByRole("link", { name: "Get started" })[0]
        .getAttribute("href"),
    ).toBe("/auth");
    unmount();

    signedIn();
    render(<App />);
    await heading("You talk to customers. Galla writes the khata.");
    expect(
      screen.getByRole("link", { name: "Open dashboard" }).getAttribute("href"),
    ).toBe("/dashboard");
  });

  it("redirects legacy #/khata hash URLs to /dashboard/khata", async () => {
    signedIn();
    visit("/#/khata");
    redirectLegacyHash();
    expect(window.location.pathname).toBe("/dashboard/khata");
    expect(window.location.hash).toBe("");
    mockGql({});
    render(<App />);
    await heading("Khata Book");
  });

  // Protects: a token the server no longer accepts (shop or account removed) sends the owner
  // back to sign-in, signed out of Google too, instead of an error on every page.
  it("a refused session returns to sign-in", async () => {
    signedIn();
    visit("/dashboard");
    const identity = fakeIdentity();
    mockGql({ dashboard: gqlError("unauthenticated", "UNAUTHENTICATED") });
    render(<App identity={identity} />);
    await screen.findByRole("button", { name: "Continue with Google" });
    expect(window.location.pathname).toBe("/auth");
    expect(localStorage.getItem("vbk_token")).toBeNull();
    expect(identity.signOut).toHaveBeenCalledTimes(1);
  });

  it("signs in, uses that shop, and signs out to /auth", async () => {
    visit("/auth");
    const shop = { ...MOCK_SHOP, id: "shop-7" };
    const calls = mockGql({ signInWithGoogle: signedInAs("tok", shop) });
    const google = fakeIdentity();
    render(<App identity={google} />);
    await login();
    await heading("Dashboard");
    expect(window.location.pathname).toBe("/dashboard");
    await waitFor(() =>
      expect(
        calls.find((c) => c.field === "dashboard")?.variables,
      ).toMatchObject({ shopId: "shop-7" }),
    );
    logout();
    await heading("Galla AI");
    expect(window.location.pathname).toBe("/auth");
    expect(window.location.search).toBe("");
    expect(localStorage.getItem("vbk_token")).toBeNull();
    expect(google.signOut).toHaveBeenCalledTimes(1);
  });

  it("a new Google account sets up its shop and every page uses the new shop's id", async () => {
    visit("/auth");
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
    await go("/dashboard/khata");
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
    visit("/dashboard");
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
    visit("/dashboard");
    mockGql({});
    render(<App />);
    await heading("Dashboard");
    fireEvent.change(screen.getByRole("combobox"), {
      target: { value: "bn-IN" },
    });
    await heading("ড্যাশবোর্ড");
    expect(document.documentElement.lang).toBe("bn");
    expect(localStorage.getItem("vbk_lang")).toBe("bn-IN");
  });

  it("loads once under StrictMode", async () => {
    signedIn();
    visit("/dashboard");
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

  it("updates document.title per route", async () => {
    visit("/auth");
    render(<App />);
    await screen.findByRole("button", { name: "Continue with Google" });
    expect(document.title).toBe("Sign in · Galla AI");

    await go("/");
    expect(document.title).toBe("Galla AI: the khata that writes itself");

    signedIn();
    mockGql({});
    await go("/dashboard/khata");
    await heading("Khata Book");
    expect(document.title).toBe("Khata · Galla AI");
  });
});
