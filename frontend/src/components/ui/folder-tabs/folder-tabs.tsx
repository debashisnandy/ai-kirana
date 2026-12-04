import { useLayoutEffect, useRef, type MouseEvent } from "react";
import type { IconName } from "../icon/icon";
import { Icon } from "../icon/icon";
import s from "./folder-tabs.module.scss";

export type FolderTabsItem = {
  id: string;
  href: string;
  label: string;
  icon?: IconName;
};
type Props = {
  items: readonly FolderTabsItem[];
  /** Id of the page being shown. */
  current: string;
  /** Names the navigation landmark. */
  label: string;
  /** Called before the browser follows the link. */
  onNavigate?: (id: string, e: MouseEvent<HTMLAnchorElement>) => void;
};

// Space kept beside the current or focused tab, so it clears the edge fade
// (32px) and its focus ring, and a hint of the next tab shows.
const EDGE_MARGIN = 36;

/**
 * Keyboard focus only. A mouse press or a tap also focuses a link (on mousedown),
 * and scrolling the strip then would move the tab out from under the pointer, so
 * the click never lands.
 */
function isKeyboardFocus(el: Element) {
  try {
    return el.matches(":focus-visible");
  } catch {
    return false; // no :focus-visible support: leave the strip alone
  }
}

/** Scroll only the strip (scrollIntoView would also scroll the page). */
function reveal(list: HTMLElement, tab: HTMLElement, margin = 0) {
  const start = tab.offsetLeft - margin;
  const end = tab.offsetLeft + tab.offsetWidth + margin;
  // A tab wider than the room (long words at large text): show its start,
  // clear of the fade, rather than hide both of its ends.
  if (end - start > list.clientWidth) {
    list.scrollLeft = Math.max(0, start);
    return;
  }
  if (start < list.scrollLeft) list.scrollLeft = Math.max(0, start);
  else if (end > list.scrollLeft + list.clientWidth)
    list.scrollLeft = end - list.clientWidth;
}

/** Which ends of the strip hide more tabs: the edge fades show where to scroll. */
function hiddenEnds(list: HTMLElement) {
  const max = list.scrollWidth - list.clientWidth;
  if (max <= 1) return undefined;
  // scrollLeft is negative in right-to-left layouts.
  const pos = Math.abs(list.scrollLeft);
  const start = pos > 1;
  const end = pos < max - 1;
  return start && end ? "both" : start ? "start" : end ? "end" : undefined;
}

/**
 * Folder tabs that sit on the top edge of the next surface. They are links, not a
 * tablist, so Back, open-in-new-tab and the keyboard work natively. On narrow
 * screens the strip scrolls sideways and keeps the current tab in view.
 */
export function FolderTabs({ items, current, label, onNavigate }: Props) {
  const strip = useRef<HTMLUListElement>(null);
  const nav = useRef<HTMLElement>(null);
  const active = useRef<HTMLAnchorElement>(null);
  // A language switch, larger text or a resize moves the current tab too.
  const labels = items.map((i) => i.label).join("\u0000");
  useLayoutEffect(() => {
    const list = strip.current;
    if (!list) return;
    // Written to the DOM, not state: scrolling must not re-render the tabs.
    const markEnds = () => {
      const ends = hiddenEnds(list);
      if (!nav.current) return;
      if (ends) nav.current.dataset.more = ends;
      else delete nav.current.dataset.more;
    };
    const keepInView = () => {
      if (active.current) reveal(list, active.current, EDGE_MARGIN);
      markEnds();
    };
    keepInView();
    list.addEventListener("scroll", markEnds, { passive: true });
    if (typeof ResizeObserver === "undefined")
      return () => list.removeEventListener("scroll", markEnds);
    const observer = new ResizeObserver(keepInView);
    observer.observe(list);
    // The tab itself changes width when a web font arrives or text is resized.
    if (active.current) observer.observe(active.current);
    return () => {
      observer.disconnect();
      list.removeEventListener("scroll", markEnds);
    };
  }, [current, labels]);
  return (
    <nav ref={nav} aria-label={label} className={s["folder-tabs"]}>
      <ul ref={strip} className={s["folder-tabs__list"]}>
        {items.map((item) => {
          const on = item.id === current;
          return (
            <li key={item.id} className={s["folder-tabs__item"]}>
              <a
                ref={on ? active : undefined}
                href={item.href}
                className={s["folder-tabs__tab"]}
                aria-current={on ? "page" : undefined}
                onClick={onNavigate ? (e) => onNavigate(item.id, e) : undefined}
                // Browsers only scroll a focused element that is fully hidden; a
                // sliver counts as visible, which hides the focus ring.
                onFocus={(e) => {
                  if (strip.current && isKeyboardFocus(e.currentTarget))
                    reveal(strip.current, e.currentTarget, EDGE_MARGIN);
                }}
              >
                {item.icon ? <Icon name={item.icon} size="sm" /> : null}
                <span>{item.label}</span>
              </a>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
