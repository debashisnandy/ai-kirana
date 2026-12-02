import { act, fireEvent, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { shopDate } from "@/lib/dates";
import { renderPage, TEST_SHOP } from "@/testing/render-page";
import { AppShell } from "./app-shell";

const go = (hash: string) =>
  act(async () => {
    window.location.hash = hash;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
const shell = () =>
  renderPage(
    <AppShell actions={<button type="button">Run it</button>}>
      <p>Page body</p>
    </AppShell>,
  );

beforeEach(() => {
  window.location.hash = "/khata";
});

describe("AppShell", () => {
  it("binds the page with the shop, a date stamp, the actions and the book", () => {
    shell();
    expect(screen.getByText(TEST_SHOP.name)).toBeTruthy();
    const main = screen.getByRole("main");
    expect(within(main).getByText("Page body")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Run it" })).toBeTruthy();
    const stamp = document.querySelector("time");
    expect(stamp?.getAttribute("datetime")).toBe(
      shopDate(TEST_SHOP.timezone).iso,
    );
    // The stamp is decoration; the spoken date is written out.
    expect(stamp?.textContent).toMatch(/\d{2} · [IVX]+ · \d{4}/);
    expect(stamp?.textContent).toMatch(/[A-Z][a-z]+day/);
  });

  it("hides the decorative Bangla from screen readers", () => {
    shell();
    const deco = screen.getByText("হালখাতা");
    expect(deco.getAttribute("aria-hidden")).toBe("true");
  });

  it("links every page in folder tabs and marks the current one", async () => {
    shell();
    const pages = screen.getByRole("navigation", { name: "Pages" });
    const links = within(pages).getAllByRole("link");
    expect(links.map((a) => a.getAttribute("href"))).toEqual([
      "#/",
      "#/device",
      "#/khata",
      "#/demand",
      "#/feedback",
      "#/reports",
      "#/chat",
      "#/settings",
    ]);
    const current = () =>
      within(pages)
        .getAllByRole("link")
        .filter((a) => a.getAttribute("aria-current") === "page")
        .map((a) => a.getAttribute("href"));
    expect(current()).toEqual(["#/khata"]);
    await go("/reports");
    expect(current()).toEqual(["#/reports"]);
  });

  it("puts four pages and More in the phone bottom bar", async () => {
    shell();
    const bar = screen.getByRole("navigation", { name: "Quick links" });
    expect(
      within(bar)
        .getAllByRole("link")
        .map((a) => a.getAttribute("href")),
    ).toEqual(["#/", "#/device", "#/khata", "#/demand"]);
    // Short label where space is tight; the folder tab keeps "Dashboard".
    expect(within(bar).getAllByRole("link")[0].textContent).toBe("Today");
    const more = within(bar).getByRole("button", { name: "More" });
    expect(more.getAttribute("aria-haspopup")).toBe("dialog");
    expect(more.hasAttribute("data-active")).toBe(false);
    await go("/settings");
    expect(more.hasAttribute("data-active")).toBe(true);
    // Not colour alone: screen readers hear which page is open.
    expect(more.getAttribute("aria-label")).toBe("More, Settings");
    expect(screen.getByRole("button", { name: "More, Settings" })).toBe(more);
  });

  it("More opens the other pages, and choosing one closes it", () => {
    shell();
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    const dialog = document.querySelector("dialog");
    expect(dialog?.hasAttribute("open")).toBe(true);
    const links = within(dialog as HTMLElement).getAllByRole("link");
    expect(links.map((a) => a.getAttribute("href"))).toEqual([
      "#/feedback",
      "#/reports",
      "#/chat",
      "#/settings",
    ]);
    fireEvent.click(links[1]);
    expect(dialog?.hasAttribute("open")).toBe(false);
  });

  it("More also holds Logout, which the phone header leaves out", () => {
    shell();
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    const dialog = document.querySelector("dialog") as HTMLElement;
    fireEvent.click(within(dialog).getByRole("button", { name: "Logout" }));
    expect(localStorage.getItem("vbk_token")).toBeNull();
  });

  it("changes the UI language from the header", () => {
    shell();
    fireEvent.change(screen.getByRole("combobox", { name: "Language" }), {
      target: { value: "bn-IN" },
    });
    expect(screen.getByRole("navigation", { name: "পাতা" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "আরও" })).toBeTruthy();
    expect(document.documentElement.lang).toBe("bn");
  });

  it("signs out from the header", () => {
    shell();
    fireEvent.click(
      within(screen.getByRole("banner")).getByRole("button", {
        name: "Logout",
      }),
    );
    expect(localStorage.getItem("vbk_token")).toBeNull();
  });

  it("starts a new page at its top", async () => {
    shell();
    document.documentElement.scrollTop = 900;
    await go("/demand");
    expect(document.documentElement.scrollTop).toBe(0);
  });

  it("does not move the page on the first render", () => {
    document.documentElement.scrollTop = 300;
    shell();
    expect(document.documentElement.scrollTop).toBe(300);
    document.documentElement.scrollTop = 0;
  });

  it("names the More dialog's close button in the UI language", () => {
    shell();
    fireEvent.change(screen.getByRole("combobox", { name: "Language" }), {
      target: { value: "bn-IN" },
    });
    fireEvent.click(screen.getByRole("button", { name: "আরও" }));
    const dialog = document.querySelector("dialog") as HTMLElement;
    expect(
      within(dialog).getByRole("button", { name: "বন্ধ করুন" }),
    ).toBeTruthy();
  });

  it("skips to the page content", () => {
    shell();
    fireEvent.click(screen.getByRole("button", { name: "Skip to content" }));
    expect(document.activeElement).toBe(screen.getByRole("main"));
    expect(window.location.hash).toBe("#/khata");
  });
});
