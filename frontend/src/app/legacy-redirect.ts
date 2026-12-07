import { legacyHashTarget } from "@/lib/router/routes";

/** Replaces a legacy `#/...` hash URL with its `/dashboard/...` path before first render. */
export function redirectLegacyHash() {
  const target = legacyHashTarget(window.location.hash);
  if (target) window.history.replaceState(null, "", target);
}
