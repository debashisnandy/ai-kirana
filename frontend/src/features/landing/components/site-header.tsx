import { useRef, useState } from "react";
import { AppMark } from "@/components/app-mark/app-mark";
import { LanguageSelect } from "@/components/language-select/language-select";
import { Link } from "@/components/link/link";
import { Dialog } from "@/components/ui/dialog/dialog";
import { IconButton } from "@/components/ui/icon-button/icon-button";
import { useLanguage } from "@/lib/i18n";
import { useIsAuthed } from "@/lib/session/session-context";
import { MOBILE_APP_URL } from "../constants";
import { useNarrow } from "../hooks/use-narrow";
import shared from "./landing-shared.module.scss";
import s from "./site-header.module.scss";

/** Sticky red cloth binding band header for the landing page. */
export function SiteHeader() {
  const { t } = useLanguage();
  const isAuthed = useIsAuthed();
  const isNarrow = useNarrow();
  const [menuOpen, setMenuOpen] = useState(false);
  const menuBtn = useRef<HTMLButtonElement>(null);

  function closeMenu() {
    setMenuOpen(false);
    // Restore keyboard focus to the Menu trigger after closing (including Escape).
    menuBtn.current?.focus();
  }

  return (
    <header className={s.header}>
      <div className={s.header__inner}>
        <Link
          to="/"
          aria-label={t("landing.nav.home")}
          className={s.header__brand}
        >
          <AppMark size={32} />
          <span className={s.header__wordmark}>Galla AI</span>
        </Link>

        <nav aria-label={t("nav.pages")} className={s.header__nav}>
          {!isNarrow ? (
            <>
              <LanguageSelect />
              <a href={MOBILE_APP_URL} className={s.header__link}>
                {t("landing.nav.mobile")}
              </a>
            </>
          ) : null}

          <Link
            to={isAuthed ? "/dashboard" : "/auth"}
            className={shared.cta}
            data-size="sm"
            data-on="binding"
          >
            {t(isAuthed ? "landing.nav.openDashboard" : "landing.nav.signIn")}
          </Link>

          {isNarrow ? (
            <span className={s.header__menuWrap}>
              <IconButton
                ref={menuBtn}
                icon="more"
                size="sm"
                label={t("landing.nav.menu")}
                aria-haspopup="dialog"
                aria-expanded={menuOpen}
                onClick={() => setMenuOpen(true)}
              />
            </span>
          ) : null}
        </nav>
      </div>

      {isNarrow ? (
        <Dialog
          open={menuOpen}
          onClose={closeMenu}
          title={t("landing.nav.menu")}
          closeLabel={t("common.close")}
        >
          <div className={s.header__sheet}>
            <div className={s.header__sheetItem}>
              <LanguageSelect />
            </div>
            <a
              href={MOBILE_APP_URL}
              className={s.header__sheetLink}
              onClick={closeMenu}
            >
              {t("landing.nav.mobile")}
            </a>
          </div>
        </Dialog>
      ) : null}
    </header>
  );
}
