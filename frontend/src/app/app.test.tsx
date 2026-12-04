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
import { mockGql } from "@/testing/mock-gql";
import { App } from ".";

const heading = (name: string) =>
  screen.findByRole("heading", { level: 1, name });
const go = (hash: string) =>
  act(async () => {
    window.location.hash = hash;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
const signedIn = () => localStorage.setItem("vbk_token", "tok");
/** Types a login into the (blank) login form and sends it. */
const login = async () => {
  for (const label of [/Email/, /Password/])
    fireEvent.change(await screen.findByLabelText(label), {
      target: { value: "x" },
    });
  fireEvent.click(screen.getByRole("button", { name: "Login" }));
};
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
  it("signs in, uses that shop, and signs out", async () => {
    const shop = { ...MOCK_SHOP, id: "shop-7" };
    const calls = mockGql({ login: { token: "tok", shop } });
    render(<App />);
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
  });
  it("never shows one account's cached data to the next, even for the same shop", async () => {
    signedIn();
    const replies: Record<string, unknown> = {
      login: { token: "t2", shop: MOCK_SHOP },
      dashboard: { totalKhataGivenToday: 777 },
    };
    mockGql(replies);
    render(<App />);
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
