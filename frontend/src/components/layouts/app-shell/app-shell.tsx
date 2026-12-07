import { useEffect, useLayoutEffect, useRef, type ReactNode } from "react";
import { LanguageSelect } from "@/components/language-select/language-select";
import { FolderTabs } from "@/components/ui/folder-tabs/folder-tabs";
import { IconButton } from "@/components/ui/icon-button/icon-button";
import { useLanguage } from "@/lib/i18n";
import { navigate } from "@/lib/router/navigate";
import { isAppRoute } from "@/lib/router/routes";
import { useRoute } from "@/lib/router/use-route";
import { useSession, useSessionActions } from "@/lib/session/session-context";
import { BottomNav } from "./bottom-nav";
import { DateStamp } from "./date-stamp";
import { NAV_ITEMS } from "./nav-items";
import s from "./app-shell.module.scss";

type Props = {
  /** The header's main action, composed by the app (Process Now). */
  actions?: ReactNode;
  children: ReactNode;
};

/**
 * The red cloth binding of the khata book: header, folder tabs, the paper page
 * that holds the current route, and the phone bottom bar.
 */
export function AppShell({ actions, children }: Props) {
  const { t } = useLanguage();
  const route = useRoute();
  const { shop } = useSession();
  const { logout } = useSessionActions();
  const page = useRef<HTMLElement>(null);
  // A new page starts at its top. SPA routing keeps the old scroll position, and
  // from the phone bottom bar that would land mid-page.
  const shown = useRef(route);
  // The shell appears after signing in: take focus to the page, not <body>.
  useEffect(() => {
    page.current?.focus({ preventScroll: true });
  }, []);
  // Before paint, so the new page never flashes at the old position.
  useLayoutEffect(() => {
    if (shown.current === route) return;
    shown.current = route;
    document.documentElement.scrollTop = 0;
    document.body.scrollTop = 0;
  }, [route]);
  const tabs = NAV_ITEMS.map((item) => ({
    id: item.route,
    href: item.route,
    label: t(item.label),
    icon: item.icon,
  }));
  function handleLogout() {
    logout();
    navigate("/auth", { replace: true });
  }
  return (
    <div className={s["app-shell"]}>
      <button
        type="button"
        className={s["app-shell__skip"]}
        onClick={() => page.current?.focus()}
      >
        {t("nav.skip")}
      </button>
      <header className={s["app-shell__head"]}>
        <div className={s["app-shell__title"]}>
          <p className={s["app-shell__shop"]}>{shop.name}</p>
          <DateStamp />
        </div>
        <div className={s["app-shell__actions"]}>
          <LanguageSelect />
          {/* Process Now and Logout stay together, so Logout never ends up alone. */}
          <div className={s["app-shell__group"]}>
            {actions ? (
              <div className={s["app-shell__primary"]}>{actions}</div>
            ) : null}
            {/* On phones Logout lives in the bottom bar's More dialog. */}
            <span className={s["app-shell__logout"]}>
              <IconButton
                icon="logout"
                label={t("nav.logout")}
                onClick={handleLogout}
              />
            </span>
          </div>
        </div>
      </header>
      <div className={s["app-shell__tabs"]}>
        <FolderTabs
          label={t("nav.pages")}
          current={route}
          items={tabs}
          onNavigate={(id, e) => {
            if (
              !e.defaultPrevented &&
              e.button === 0 &&
              !e.ctrlKey &&
              !e.metaKey &&
              !e.shiftKey &&
              !e.altKey &&
              isAppRoute(id)
            ) {
              e.preventDefault();
              navigate(id);
            }
          }}
        />
      </div>
      <main ref={page} tabIndex={-1} className={s["app-shell__book"]}>
        {children}
      </main>
      <BottomNav />
    </div>
  );
}
