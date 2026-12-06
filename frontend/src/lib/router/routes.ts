export const ROUTES = [
  "/",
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
export type Route = (typeof ROUTES)[number];

const isRoute = (s: string): s is Route =>
  (ROUTES as readonly string[]).includes(s);

/** Unknown hashes fall back to the dashboard. */
export function routeFromHash(hash: string): Route {
  const path = hash.replace(/^#/, "");
  return isRoute(path) ? path : "/";
}
