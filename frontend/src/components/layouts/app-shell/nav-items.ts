import type { IconName } from "@/components/ui/icon/icon";
import type { AppRoute } from "@/lib/router/routes";

export interface NavItem {
  route: AppRoute;
  icon: IconName;
  /** i18n key for the label */
  label: string;
  /** Shorter i18n key for the phone bottom bar, where space is tight. */
  short?: string;
}

/** Every page, in folder-tab order. */
export const NAV_ITEMS: readonly NavItem[] = [
  {
    route: "/dashboard",
    icon: "home",
    label: "nav.dashboard",
    short: "nav.today",
  },
  { route: "/dashboard/device", icon: "mic", label: "nav.device" },
  { route: "/dashboard/khata", icon: "khata", label: "nav.khata" },
  { route: "/dashboard/customers", icon: "book", label: "nav.customers" },
  { route: "/dashboard/demand", icon: "demand", label: "nav.demand" },
  { route: "/dashboard/feedback", icon: "chat", label: "nav.feedback" },
  { route: "/dashboard/reports", icon: "reports", label: "nav.reports" },
  { route: "/dashboard/chat", icon: "spark", label: "nav.chat" },
  { route: "/dashboard/settings", icon: "settings", label: "nav.settings" },
];

/** The phone bottom bar shows these four, then "More" for the rest. */
const BAR_ROUTES: readonly AppRoute[] = [
  "/dashboard",
  "/dashboard/device",
  "/dashboard/khata",
  "/dashboard/demand",
];
export const BAR_ITEMS = NAV_ITEMS.filter((i) => BAR_ROUTES.includes(i.route));
export const MORE_ITEMS = NAV_ITEMS.filter(
  (i) => !BAR_ROUTES.includes(i.route),
);
