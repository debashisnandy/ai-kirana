import type { Route } from "./routes";

/** Go to a route from code. Use <Link> for anything the user clicks to navigate. */
export function navigate(to: Route) {
  if (window.location.hash !== `#${to}`) window.location.hash = to;
}
