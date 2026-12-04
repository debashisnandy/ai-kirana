import { useLayoutEffect, type RefObject } from "react";

/** The smallest label size, in px, the bar will shrink to. */
const MIN_PX = 10;
/** Re-measures after a shrink: shaped scripts don't scale exactly linearly. */
const PASSES = 4;

/** Share of the room a fitted label may fill, so subpixel rounding never clips it. */
const SAFETY = 0.97;

/**
 * The label's text width and the room its slot gives it, in fractional px.
 * Whole-pixel scrollWidth / clientWidth miss a 64px label in a 63.6px slot,
 * which the browser still ellipsises. Falls back to them where Range has no
 * layout (jsdom).
 */
function measure(label: HTMLElement) {
  const range = document.createRange?.();
  if (!range || typeof range.getBoundingClientRect !== "function")
    return { need: label.scrollWidth, room: label.clientWidth };
  range.selectNodeContents(label);
  const need = range.getBoundingClientRect().width;
  const slot = label.parentElement ?? label;
  const cs = getComputedStyle(slot);
  const edges =
    (parseFloat(cs.paddingLeft) || 0) +
    (parseFloat(cs.paddingRight) || 0) +
    (parseFloat(cs.borderLeftWidth) || 0) +
    (parseFloat(cs.borderRightWidth) || 0);
  return { need, room: slot.getBoundingClientRect().width - edges };
}

/**
 * Keeps every bottom-bar label on one line and whole. When the widest label
 * (relative to its slot) doesn't fit, all labels shrink by the same factor,
 * written to `--label-fit` on the bar, so the bar stays even. It never grows
 * past the label's normal (text-size-aware) size, and a word is never broken.
 * Re-measured on resize, larger text, a language switch, and when fonts load.
 */
export function useFitLabels(
  bar: RefObject<HTMLElement | null>,
  labelSelector: string,
  /** Changes whenever the label text changes (a language switch). */
  text: string,
) {
  useLayoutEffect(() => {
    const el = bar.current;
    if (!el) return;
    let frame = 0;
    const labels = () => el.querySelectorAll<HTMLElement>(labelSelector);
    /** Room / need of the tightest label at the current size (1 when all fit). */
    const tightest = () => {
      let ratio = 1;
      for (const label of labels()) {
        const { need, room } = measure(label);
        if (need > room && need > 0) ratio = Math.min(ratio, room / need);
      }
      return ratio;
    };
    const fit = () => {
      // Measure at full size first, then shrink until every label fits.
      el.style.removeProperty("--label-fit");
      const first = labels()[0];
      const full = first ? parseFloat(getComputedStyle(first).fontSize) : 0;
      const floor = full > 0 ? Math.min(1, MIN_PX / full) : 0.5;
      let fitted = 1;
      for (let pass = 0; pass < PASSES; pass++) {
        const ratio = tightest();
        if (ratio >= 1) break;
        const next = Math.max(
          floor,
          Math.floor(fitted * ratio * SAFETY * 100) / 100,
        );
        if (next >= fitted) break;
        fitted = next;
        el.style.setProperty("--label-fit", String(fitted));
        if (fitted === floor) break;
      }
    };
    const schedule = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(fit);
    };
    fit();
    // A web font arriving changes every label's width.
    void document.fonts?.ready.then(schedule);
    if (typeof ResizeObserver === "undefined")
      return () => cancelAnimationFrame(frame);
    // The bar resizes with the screen; the root's font size is larger text.
    const observer = new ResizeObserver(schedule);
    observer.observe(el);
    observer.observe(document.documentElement);
    return () => {
      observer.disconnect();
      cancelAnimationFrame(frame);
    };
  }, [bar, labelSelector, text]);
}
