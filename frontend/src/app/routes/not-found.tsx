import { AppMark } from "@/components/app-mark/app-mark";
import { Link } from "@/components/link/link";
import { useLanguage } from "@/lib/i18n";
import s from "./not-found.module.scss";

/** Unknown paths show a clear not-found page with links to Home and Dashboard. */
export function NotFoundRoute() {
  const { t } = useLanguage();
  return (
    <main className={s.notFound}>
      <div className={s.notFound__card}>
        <div className={s.notFound__brand}>
          <AppMark size={36} />
          <span className={s.notFound__wordmark}>Galla AI</span>
        </div>
        <h1 className={s.notFound__title}>{t("landing.notFound.title")}</h1>
        <p className={s.notFound__body}>{t("landing.notFound.body")}</p>
        <nav aria-label={t("nav.pages")} className={s.notFound__actions}>
          <Link to="/" className={s.notFound__primary}>
            {t("landing.notFound.home")}
          </Link>
          <Link to="/dashboard" className={s.notFound__secondary}>
            {t("landing.notFound.dashboard")}
          </Link>
        </nav>
      </div>
    </main>
  );
}
