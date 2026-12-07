import { useRef, useState } from "react";
import { Link } from "@/components/link/link";
import { Dialog } from "@/components/ui/dialog/dialog";
import { Icon } from "@/components/ui/icon/icon";
import { useLanguage } from "@/lib/i18n";
import { navigate } from "@/lib/router/navigate";
import { useRoute } from "@/lib/router/use-route";
import { useSessionActions } from "@/lib/session/session-context";
import { BAR_ITEMS, MORE_ITEMS } from "./nav-items";
import { useFitLabels } from "./use-fit-labels";
import s from "./bottom-nav.module.scss";

/**
 * Phone-only bottom tab bar: four pages in thumb reach, and "More" for the rest.
 * CSS hides it on wider screens and on short landscape phones, where the folder
 * tabs at the top already hold every page.
 */
export function BottomNav() {
  const { t } = useLanguage();
  const route = useRoute();
  const { logout } = useSessionActions();
  const [open, setOpen] = useState(false);
  const inMore = MORE_ITEMS.find((i) => i.route === route);
  const bar = useRef<HTMLElement>(null);
  const labels = [
    ...BAR_ITEMS.map((i) => t(i.short ?? i.label)),
    t("nav.more"),
  ];
  useFitLabels(bar, `.${s["bottom-nav__label"]}`, labels.join("\u0000"));
  return (
    <>
      <nav ref={bar} aria-label={t("nav.quick")} className={s["bottom-nav"]}>
        {BAR_ITEMS.map((item) => (
          <Link
            key={item.route}
            to={item.route}
            className={s["bottom-nav__item"]}
            aria-current={item.route === route ? "page" : undefined}
          >
            <Icon name={item.icon} />
            <span className={s["bottom-nav__label"]}>
              {t(item.short ?? item.label)}
            </span>
          </Link>
        ))}
        <button
          type="button"
          className={s["bottom-nav__item"]}
          aria-haspopup="dialog"
          // Screen readers hear which page inside More is open.
          aria-label={
            inMore ? `${t("nav.more")}, ${t(inMore.label)}` : undefined
          }
          aria-expanded={open}
          data-active={inMore ? true : undefined}
          onClick={() => setOpen(true)}
        >
          <Icon name="more" />
          <span className={s["bottom-nav__label"]}>{t("nav.more")}</span>
        </button>
      </nav>
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        title={t("nav.more")}
        closeLabel={t("common.close")}
      >
        <ul className={s["bottom-nav__more"]}>
          {MORE_ITEMS.map((item) => (
            <li key={item.route}>
              <Link
                to={item.route}
                className={s["bottom-nav__more-link"]}
                aria-current={item.route === route ? "page" : undefined}
                onClick={() => setOpen(false)}
              >
                <Icon name={item.icon} />
                {t(item.label)}
              </Link>
            </li>
          ))}
          {/* The header keeps Logout only from tablet width up. */}
          <li>
            <button
              type="button"
              className={s["bottom-nav__more-link"]}
              onClick={() => {
                logout();
                navigate("/auth", { replace: true });
              }}
            >
              <Icon name="logout" />
              {t("nav.logout")}
            </button>
          </li>
        </ul>
      </Dialog>
    </>
  );
}
