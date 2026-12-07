export const APP_PAGES = [
  "",
  "/device",
  "/khata",
  "/customers",
  "/transcripts",
  "/demand",
  "/feedback",
  "/reports",
  "/chat",
  "/settings",
] as const;

export const APP_ROUTES = [
  "/dashboard",
  "/dashboard/device",
  "/dashboard/khata",
  "/dashboard/customers",
  "/dashboard/transcripts",
  "/dashboard/demand",
  "/dashboard/feedback",
  "/dashboard/reports",
  "/dashboard/chat",
  "/dashboard/settings",
] as const;
export type AppRoute = (typeof APP_ROUTES)[number];

export const PUBLIC_ROUTES = ["/", "/auth"] as const;
export type PublicRoute = (typeof PUBLIC_ROUTES)[number];

export const ROUTES = [...PUBLIC_ROUTES, ...APP_ROUTES] as const;
export type Route = PublicRoute | AppRoute;
export type MatchedRoute = Route | "not-found";

export const NAVIGATE_EVENT = "galla:navigate";

export function isAppRoute(s: string): s is AppRoute {
  return (APP_ROUTES as readonly string[]).includes(s);
}

export function isRoute(s: string): s is Route {
  return (ROUTES as readonly string[]).includes(s);
}

/** Exact path match only; trailing slashes, uppercase and unknown paths are not-found. */
export function routeFromPath(pathname: string): MatchedRoute {
  return isRoute(pathname) ? pathname : "not-found";
}

/**
 * Maps legacy hash routes (`#/khata`, `#/`, `#`, `#/nope`) to their `/dashboard` paths.
 * Returns `null` for `#/ui` (dev gallery), empty hashes, and in-page anchors (`#try`).
 */
export function legacyHashTarget(hash: string): Route | null {
  if (!hash) return null;
  if (hash === "#" || hash === "#/") return "/dashboard";
  if (hash === "#/ui") return null;
  if (!hash.startsWith("#/")) return null;
  const page = hash.slice(1);
  if ((APP_PAGES as readonly string[]).includes(page)) {
    return `/dashboard${page}` as AppRoute;
  }
  return "/dashboard";
}

/** Accepts only exact `/dashboard` routes; rejects external URLs, `/auth`, `/` and unknown paths. */
export function safeNext(value: string | null | undefined): AppRoute {
  if (value && isAppRoute(value)) return value;
  return "/dashboard";
}

/** Reads and validates the `next` query parameter from a location search string. */
export function nextFromSearch(search: string): AppRoute {
  return safeNext(new URLSearchParams(search).get("next"));
}
