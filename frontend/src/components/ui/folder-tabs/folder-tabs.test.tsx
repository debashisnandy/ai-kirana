import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { FolderTabs } from "./folder-tabs";

const items = [
  { id: "a", href: "#/a", label: "Alpha", icon: "home" as const },
  { id: "b", href: "#/b", label: "Beta" },
  { id: "c", href: "#/c", label: "Gamma" },
];

afterEach(() => vi.unstubAllGlobals());

/** jsdom has no focus heuristics: say whether this focus came from the keyboard. */
function keyboardFocus(el: Element, keyboard: boolean) {
  const matches = el.matches.bind(el);
  el.matches = (selector: string) =>
    selector === ":focus-visible" ? keyboard : matches(selector);
}

describe("FolderTabs", () => {
  it("is a named navigation of links that marks only the current page", () => {
    render(<FolderTabs items={items} current="b" label="Pages" />);
    const nav = screen.getByRole("navigation", { name: "Pages" });
    const links = screen.getAllByRole("link");
    expect(nav.contains(links[0])).toBe(true);
    expect(links.map((a) => a.getAttribute("href"))).toEqual([
      "#/a",
      "#/b",
      "#/c",
    ]);
    expect(links.map((a) => a.getAttribute("aria-current"))).toEqual([
      null,
      "page",
      null,
    ]);
    expect(screen.queryByRole("tablist")).toBeNull();
  });

  it("follows the link unless onNavigate prevents it", () => {
    const onNavigate = vi.fn((_: string, e: { preventDefault(): void }) =>
      e.preventDefault(),
    );
    render(
      <FolderTabs
        items={items}
        current="a"
        label="Pages"
        onNavigate={onNavigate}
      />,
    );
    const ok = fireEvent.click(screen.getByRole("link", { name: "Gamma" }));
    expect(onNavigate).toHaveBeenCalledWith("c", expect.anything());
    expect(ok).toBe(false); // default prevented
  });

  it("scrolls only the strip to keep the current tab in view", () => {
    const { rerender } = render(
      <FolderTabs items={items} current="a" label="Pages" />,
    );
    const list = screen.getByRole("list");
    const tab = screen.getByRole("link", { name: "Gamma" });
    // jsdom has no layout: give the strip a real, writable scroll position.
    Object.defineProperty(list, "scrollLeft", { value: 0, writable: true });
    Object.defineProperty(list, "clientWidth", { value: 200 });
    Object.defineProperty(tab, "offsetLeft", { value: 250 });
    Object.defineProperty(tab, "offsetWidth", { value: 80 });
    rerender(<FolderTabs items={items} current="c" label="Pages" />);
    // Fully in view, plus room to clear the edge fade (36px).
    expect(list.scrollLeft).toBe(250 + 80 + 36 - 200);
    const first = screen.getByRole("link", { name: "Alpha" });
    Object.defineProperty(first, "offsetLeft", { value: 0 });
    rerender(<FolderTabs items={items} current="a" label="Pages" />);
    expect(list.scrollLeft).toBe(0);
  });

  it("shows the start of a tab that is wider than the strip", () => {
    const { rerender } = render(
      <FolderTabs items={items} current="a" label="Pages" />,
    );
    const list = screen.getByRole("list");
    const tab = screen.getByRole("link", { name: "Gamma" });
    Object.defineProperty(list, "scrollLeft", { value: 0, writable: true });
    Object.defineProperty(list, "clientWidth", { value: 296 });
    // Large text: the tab alone is 300px.
    Object.defineProperty(tab, "offsetLeft", { value: 500 });
    Object.defineProperty(tab, "offsetWidth", { value: 300 });
    rerender(<FolderTabs items={items} current="c" label="Pages" />);
    expect(list.scrollLeft).toBe(500 - 36);
  });

  it("keeps the current tab in view when labels change or the strip resizes", () => {
    const callbacks: (() => void)[] = [];
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(cb: () => void) {
          callbacks.push(cb);
        }
        observe() {}
        disconnect() {}
      },
    );
    const { rerender } = render(
      <FolderTabs items={items} current="c" label="Pages" />,
    );
    const list = screen.getByRole("list");
    const tab = screen.getByRole("link", { name: "Gamma" });
    Object.defineProperty(list, "scrollLeft", { value: 0, writable: true });
    Object.defineProperty(list, "clientWidth", { value: 200 });
    Object.defineProperty(tab, "offsetWidth", { value: 80 });
    // Longer labels (another language) push the tab right.
    Object.defineProperty(tab, "offsetLeft", {
      value: 400,
      configurable: true,
    });
    const longer = items.map((i) => ({ ...i, label: `${i.label} longer` }));
    rerender(<FolderTabs items={longer} current="c" label="Pages" />);
    expect(list.scrollLeft).toBe(400 + 80 + 36 - 200);
    // Larger text or a resize, with no prop change at all.
    Object.defineProperty(tab, "offsetLeft", { value: 600 });
    callbacks.at(-1)?.();
    expect(list.scrollLeft).toBe(600 + 80 + 36 - 200);
  });

  it("scrolls a keyboard-focused tab fully into the strip, with a margin", () => {
    render(<FolderTabs items={items} current="a" label="Pages" />);
    const list = screen.getByRole("list");
    const tab = screen.getByRole("link", { name: "Gamma" });
    Object.defineProperty(list, "scrollLeft", { value: 0, writable: true });
    Object.defineProperty(list, "clientWidth", { value: 200 });
    // A sliver shows (196-200), which browsers treat as visible.
    Object.defineProperty(tab, "offsetLeft", { value: 196 });
    Object.defineProperty(tab, "offsetWidth", { value: 80 });
    keyboardFocus(tab, true);
    fireEvent.focus(tab);
    // The margin clears the edge fade (32px) as well as the focus ring.
    expect(list.scrollLeft).toBe(196 + 80 + 36 - 200);
    // Back to the first tab: the strip returns to its start, never below 0.
    const first = screen.getByRole("link", { name: "Alpha" });
    Object.defineProperty(first, "offsetLeft", { value: 4 });
    Object.defineProperty(first, "offsetWidth", { value: 80 });
    keyboardFocus(first, true);
    fireEvent.focus(first);
    expect(list.scrollLeft).toBe(0);
  });

  it("marks which ends of the strip hide more tabs, for the edge fades", () => {
    render(<FolderTabs items={items} current="a" label="Pages" />);
    const nav = screen.getByRole("navigation");
    const list = screen.getByRole("list");
    let left = 0;
    Object.defineProperty(list, "scrollLeft", {
      get: () => left,
      set: (v: number) => (left = v),
    });
    Object.defineProperty(list, "clientWidth", { value: 100 });
    Object.defineProperty(list, "scrollWidth", { value: 300 });
    fireEvent.scroll(list);
    expect(nav.dataset.more).toBe("end");
    left = 100;
    fireEvent.scroll(list);
    expect(nav.dataset.more).toBe("both");
    left = 200;
    fireEvent.scroll(list);
    expect(nav.dataset.more).toBe("start");
  });

  it("shows no hint when every tab fits", () => {
    render(<FolderTabs items={items} current="a" label="Pages" />);
    const nav = screen.getByRole("navigation");
    const list = screen.getByRole("list");
    Object.defineProperty(list, "clientWidth", { value: 300 });
    Object.defineProperty(list, "scrollWidth", { value: 300 });
    fireEvent.scroll(list);
    expect(nav.dataset.more).toBeUndefined();
  });

  it("leaves the strip alone when a mouse press or tap focuses a tab", () => {
    // Moving the strip on mousedown would slide the tab away before mouseup,
    // and the click would never reach it (QA, Phase 4 round 3).
    render(<FolderTabs items={items} current="a" label="Pages" />);
    const list = screen.getByRole("list");
    const tab = screen.getByRole("link", { name: "Gamma" });
    Object.defineProperty(list, "scrollLeft", { value: 0, writable: true });
    Object.defineProperty(list, "clientWidth", { value: 100 });
    Object.defineProperty(tab, "offsetLeft", { value: 96 });
    Object.defineProperty(tab, "offsetWidth", { value: 80 });
    keyboardFocus(tab, false);
    fireEvent.focus(tab);
    expect(list.scrollLeft).toBe(0);
  });
});
