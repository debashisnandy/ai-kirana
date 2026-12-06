import type { IconName } from "@/components/ui/icon/icon";
import type { Route } from "@/lib/router/routes";

export interface NavItem {
  route: Route;
  icon: IconName;
  /** i18n key for the label */
  label: string;
  /** Shorter i18n key for the phone bottom bar, where space is tight. */
  short?: string;
}

/** Every page, in folder-tab order. */
export const NAV_ITEMS: readonly NavItem[] = [
  { route: "/", icon: "home", label: "nav.dashboard", short: "nav.today" },
  { route: "/device", icon: "mic", label: "nav.device" },
  { route: "/khata", icon: "khata", label: "nav.khata" },
  { route: "/customers", icon: "book", label: "nav.customers" },
  { route: "/demand", icon: "demand", label: "nav.demand" },
  { route: "/feedback", icon: "chat", label: "nav.feedback" },
  { route: "/reports", icon: "reports", label: "nav.reports" },
  { route: "/chat", icon: "spark", label: "nav.chat" },
  { route: "/settings", icon: "settings", label: "nav.settings" },
];

/** The phone bottom bar shows these four, then "More" for the rest. */
const BAR_ROUTES: readonly Route[] = ["/", "/device", "/khata", "/demand"];
export const BAR_ITEMS = NAV_ITEMS.filter((i) => BAR_ROUTES.includes(i.route));
export const MORE_ITEMS = NAV_ITEMS.filter(
  (i) => !BAR_ROUTES.includes(i.route),
);
