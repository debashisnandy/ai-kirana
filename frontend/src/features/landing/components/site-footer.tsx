import { AppMark } from "@/components/app-mark/app-mark";
import { Link } from "@/components/link/link";
import { useLanguage } from "@/lib/i18n";
import { MOBILE_APP_URL } from "../constants";
import s from "./site-footer.module.scss";

/** Section 10: footer with wordmark, Sign in, Mobile app link and rights line. */
export function SiteFooter() {
  const { t } = useLanguage();
  return (
    <footer className={s.footer}>
      <div className={s.footer__inner}>
        <div className={s.footer__brand}>
          <AppMark size={24} />
          <span className={s.footer__wordmark}>Galla AI</span>
        </div>
        <nav aria-label={t("nav.quick")} className={s.footer__links}>
          <Link to="/auth" className={s.footer__link}>
            {t("landing.nav.signIn")}
          </Link>
          <a href={MOBILE_APP_URL} className={s.footer__link}>
            {t("landing.nav.mobile")}
          </a>
        </nav>
        <p className={s.footer__rights}>{t("landing.footer.rights")}</p>
      </div>
    </footer>
  );
}
