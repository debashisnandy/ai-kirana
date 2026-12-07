import { fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LanguageProvider, UI_LANGUAGES } from "@/lib/i18n";
import { landingCopy } from "@/lib/landing-copy";
import { LandingRoute } from "./landing";

function stubMatchMedia(matcher: (query: string) => boolean) {
  vi.stubGlobal(
    "matchMedia",
    vi.fn((query: string) => ({
      matches: matcher(query),
      media: query,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })),
  );
}

function renderLanding() {
  return render(
    <LanguageProvider>
      <LandingRoute />
    </LanguageProvider>,
  );
}

beforeEach(() => {
  localStorage.clear();
  window.history.replaceState(null, "", "/");
  document.documentElement.lang = "en";
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("LandingRoute", () => {
  it("renders one h1 and all 10 sections in order", () => {
    renderLanding();
    const h1s = screen.getAllByRole("heading", { level: 1 });
    expect(h1s).toHaveLength(1);
    expect(h1s[0].textContent).toBe(landingCopy["en-IN"]["landing.hero.title"]);

    const header = screen.getByRole("banner");
    const main = screen.getByRole("main");
    const footer = screen.getByRole("contentinfo");
    expect(header).toBeTruthy();
    expect(footer).toBeTruthy();

    const sections = [...main.querySelectorAll("section")];
    // Header (1) + 8 <section> elements inside <main> (2..9) + Footer (10) = 10 sections.
    expect(sections).toHaveLength(8);
    for (const sec of sections) {
      expect(sec.getAttribute("aria-labelledby")).toBeTruthy();
    }
    const sectionHeadings = sections.map(
      (sec) => sec.querySelector("h1, h2")?.textContent,
    );
    expect(sectionHeadings).toEqual([
      landingCopy["en-IN"]["landing.hero.title"],
      landingCopy["en-IN"]["landing.problem.title"],
      landingCopy["en-IN"]["landing.steps.title"],
      landingCopy["en-IN"]["landing.benefits.title"],
      landingCopy["en-IN"]["landing.trust.title"],
      landingCopy["en-IN"]["landing.languages.title"],
      landingCopy["en-IN"]["landing.try.title"],
      landingCopy["en-IN"]["landing.final.title"],
    ]);
  });

  it("links Get started buttons to /auth and every mobile link to https://m.galla-ai.in", () => {
    renderLanding();
    const getStarted = screen.getAllByRole("link", { name: "Get started" });
    expect(getStarted).toHaveLength(2);
    for (const link of getStarted) {
      expect(link.getAttribute("href")).toBe("/auth");
    }

    const mobileLinks = screen
      .getAllByRole("link")
      .filter((a) => /mobile app/i.test(a.textContent ?? ""));
    expect(mobileLinks.length).toBeGreaterThanOrEqual(4);
    for (const link of mobileLinks) {
      expect(link.getAttribute("href")).toBe("https://m.galla-ai.in");
    }
  });

  it("renders the always-visible #try section with mobile, no-install, demo and QR content", () => {
    renderLanding();
    const trySection = document.getElementById("try");
    expect(trySection).toBeTruthy();
    const text = trySection?.textContent ?? "";
    expect(text).toContain(landingCopy["en-IN"]["landing.try.body"]);
    expect(text).toContain(landingCopy["en-IN"]["landing.try.noInstall"]);
    expect(text).toContain(landingCopy["en-IN"]["landing.try.demo"]);
    expect(text).toContain(landingCopy["en-IN"]["landing.try.qr"]);
    const qrImg = within(trySection as HTMLElement).getByRole("img", {
      name: landingCopy["en-IN"]["landing.try.qr"],
    });
    expect(qrImg.getAttribute("src")).toBe("/qr-m-galla-ai-in.svg");
  });

  it("shows Open dashboard in the header when signed in", () => {
    localStorage.setItem("vbk_token", "tok");
    renderLanding();
    const header = screen.getByRole("banner");
    const openDash = within(header).getByRole("link", {
      name: "Open dashboard",
    });
    expect(openDash.getAttribute("href")).toBe("/dashboard");
    expect(within(header).queryByRole("link", { name: "Sign in" })).toBeNull();
  });

  it("never displays credentials (@ or password)", () => {
    renderLanding();
    const bodyText = document.body.textContent ?? "";
    expect(bodyText).not.toContain("@");
    expect(bodyText.toLowerCase()).not.toContain("password");
  });

  it("opens the header menu dialog under 720 px, closes on Escape and restores focus", () => {
    stubMatchMedia((q) => q.includes("max-width: 719px"));
    renderLanding();
    const header = screen.getByRole("banner");
    const menuBtn = within(header).getByRole("button", { name: "Menu" });
    // Sign in stays visible in the header; LanguageSelect and Mobile app live inside the menu.
    expect(within(header).getByRole("link", { name: "Sign in" })).toBeTruthy();
    expect(within(header).queryByRole("combobox")).toBeNull();

    fireEvent.click(menuBtn);
    const dialog = document.querySelector("dialog") as HTMLDialogElement;
    expect(dialog).toBeTruthy();
    expect(dialog.hasAttribute("open")).toBe(true);
    expect(
      within(dialog).getByRole("combobox", { name: "Language" }),
    ).toBeTruthy();
    expect(
      within(dialog)
        .getByRole("link", { name: "Mobile app" })
        .getAttribute("href"),
    ).toBe("https://m.galla-ai.in");

    // Simulate Escape closing the native <dialog> via the cancel event.
    fireEvent(dialog, new Event("cancel", { cancelable: true }));
    expect(dialog.hasAttribute("open")).toBe(false);
    expect(document.activeElement).toBe(menuBtn);
  });

  it("switches language to Hindi, updates html lang and stores vbk_lang", () => {
    renderLanding();
    const select = screen.getByRole("combobox", { name: "Language" });
    fireEvent.change(select, { target: { value: "hi-IN" } });
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(
      landingCopy["hi-IN"]["landing.hero.title"],
    );
    expect(document.documentElement.lang).toBe("hi");
    expect(localStorage.getItem("vbk_lang")).toBe("hi-IN");
  });

  it("lists all 12 languages with each element's own lang attribute", () => {
    renderLanding();
    for (const item of UI_LANGUAGES) {
      const el = screen.getByText(item.label, { selector: "li" });
      expect(el.getAttribute("lang")).toBe(item.code);
    }
  });

  it("does not apply the reveal animate class when prefers-reduced-motion is reduce", () => {
    stubMatchMedia((q) => q.includes("prefers-reduced-motion: reduce"));
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        observe() {}
        disconnect() {}
      },
    );
    renderLanding();
    const sections = [...document.querySelectorAll("main section")];
    for (const sec of sections) {
      expect(sec.className).not.toMatch(/reveal/);
      expect(sec.hasAttribute("data-visible")).toBe(false);
    }
  });

  it("reveals sections once when scrolling into view with motion allowed", () => {
    stubMatchMedia(() => false);
    const callbacks: IntersectionObserverCallback[] = [];
    const disconnect = vi.fn();
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        constructor(cb: IntersectionObserverCallback) {
          callbacks.push(cb);
        }
        observe() {}
        disconnect = disconnect;
      },
    );
    renderLanding();
    const problem = document.querySelectorAll("main section")[1];
    expect(problem.className).toMatch(/reveal/);
    expect(problem.getAttribute("data-visible")).toBe("false");
    callbacks.forEach((cb) =>
      cb(
        [{ isIntersecting: true } as IntersectionObserverEntry],
        {} as IntersectionObserver,
      ),
    );
    expect(disconnect).toHaveBeenCalled();
  });
});
