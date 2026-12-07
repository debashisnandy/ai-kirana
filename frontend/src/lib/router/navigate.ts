import { NAVIGATE_EVENT, type Route } from "./routes";

export type NavigateTarget = Route | `/auth?next=${string}`;
export interface NavigateOptions {
  replace?: boolean;
}

/** Go to a route from code using the History API. Use <Link> for user clicks. */
export function navigate(to: NavigateTarget, options?: NavigateOptions) {
  const current = `${window.location.pathname}${window.location.search}${window.location.hash}`;
  if (current === to) return;
  if (options?.replace) window.history.replaceState(null, "", to);
  else window.history.pushState(null, "", to);
  window.dispatchEvent(new Event(NAVIGATE_EVENT));
}
