import { flushSync } from "react-dom";

const reduced = () =>
  typeof matchMedia !== "undefined" &&
  matchMedia("(prefers-reduced-motion: reduce)").matches;

type ViewTransitionDoc = Document & {
  startViewTransition?: (update: () => void) => unknown;
};

/** Runs `update` inside a view transition unless reduced motion / unsupported. */
export function withListTransition(update: () => void): void {
  if (typeof document === "undefined") {
    update();
    return;
  }
  const doc = document as ViewTransitionDoc;
  if (!doc.startViewTransition || reduced()) {
    update();
    return;
  }
  doc.startViewTransition(() => flushSync(update));
}

/** Resolves after the element's exit animations finish (at once if none). */
export const afterExit = (el: Element): Promise<unknown> =>
  Promise.race([
    Promise.allSettled((el.getAnimations?.() ?? []).map((a) => a.finished)),
    new Promise((r) => setTimeout(r, 2000)),
  ]);

export const prefersReducedMotion = reduced;
