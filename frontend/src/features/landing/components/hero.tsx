import { useId } from "react";
import { Link } from "@/components/link/link";
import { useLanguage } from "@/lib/i18n";
import { MOBILE_APP_URL } from "../constants";
import { HeroLedgerCard } from "./hero-ledger-card";
import shared from "./landing-shared.module.scss";
import s from "./hero.module.scss";

/** Hero section: value headline, primary/mobile CTAs, and static sample khata card. */
export function Hero() {
  const { t } = useLanguage();
  const titleId = useId();
  return (
    <section className={s.hero} aria-labelledby={titleId}>
      <div className={s.hero__copy}>
        <h1 id={titleId} className={s.hero__title}>
          {t("landing.hero.title")}
        </h1>
        <p className={s.hero__body}>{t("landing.hero.body")}</p>
        <div className={s.hero__actions}>
          <Link to="/auth" className={shared.cta}>
            {t("landing.hero.cta")}
          </Link>
          <a
            href={MOBILE_APP_URL}
            className={shared.cta}
            data-variant="secondary"
          >
            {t("landing.hero.mobileCta")}
          </a>
        </div>
      </div>
      <div className={s.hero__card}>
        <HeroLedgerCard />
      </div>
    </section>
  );
}
