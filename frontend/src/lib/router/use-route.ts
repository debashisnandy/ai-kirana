import { useSyncExternalStore } from "react";
import { NAVIGATE_EVENT, routeFromPath, type MatchedRoute } from "./routes";

function subscribe(onChange: () => void) {
  window.addEventListener("popstate", onChange);
  window.addEventListener(NAVIGATE_EVENT, onChange);
  return () => {
    window.removeEventListener("popstate", onChange);
    window.removeEventListener(NAVIGATE_EVENT, onChange);
  };
}

/**
 * The current route from `window.location.pathname`. Subscribes to browser
 * Back/Forward (`popstate`) and programmatic History navigation (`galla:navigate`).
 */
export const useRoute = (): MatchedRoute =>
  useSyncExternalStore(subscribe, () =>
    routeFromPath(window.location.pathname),
  );
