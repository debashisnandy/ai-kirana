import type { AppRoute, MatchedRoute } from "@/lib/router/routes";

const DASHBOARD_TITLE_KEYS: Record<AppRoute, string> = {
  "/dashboard": "nav.dashboard",
  "/dashboard/device": "nav.device",
  "/dashboard/khata": "nav.khata",
  "/dashboard/customers": "nav.customers",
  "/dashboard/transcripts": "nav.transcripts",
  "/dashboard/demand": "nav.demand",
  "/dashboard/feedback": "nav.feedback",
  "/dashboard/reports": "nav.reports",
  "/dashboard/chat": "nav.chat",
  "/dashboard/settings": "nav.settings",
};

type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;

function translated(
  t: Translate,
  key: string,
  fallback: string,
  vars?: Record<string, string | number>,
): string {
  const value = t(key, vars);
  return value === key ? fallback : value;
}

/** Computes the localized `document.title` for the active route. */
export function pageTitleFor(route: MatchedRoute, t: Translate): string {
  if (route === "/") {
    return translated(
      t,
      "landing.meta.title",
      "Galla AI: the khata that writes itself",
    );
  }
  if (route === "/auth") {
    return translated(t, "auth.meta.title", "Sign in · Galla AI");
  }
  if (route === "not-found") {
    return translated(t, "notFound.meta.title", "Page not found · Galla AI");
  }
  const page = t(DASHBOARD_TITLE_KEYS[route]);
  return translated(t, "common.pageTitle", `${page} · Galla AI`, { page });
}
