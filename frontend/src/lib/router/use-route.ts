import { useSyncExternalStore } from "react";
import { routeFromHash } from "./routes";

function subscribe(onChange: () => void) {
  window.addEventListener("hashchange", onChange);
  return () => window.removeEventListener("hashchange", onChange);
}

/**
 * The current route. The URL hash is the store, so no provider is needed and a
 * component re-renders only when the route itself changes.
 */
export const useRoute = () =>
  useSyncExternalStore(subscribe, () => routeFromHash(window.location.hash));
