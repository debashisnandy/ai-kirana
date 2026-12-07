import { Ledger } from "@/components/ui/ledger/ledger";
import { Stamp } from "@/components/ui/stamp/stamp";
import { Waveform } from "@/components/ui/waveform/waveform";
import { formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import s from "./hero-ledger-card.module.scss";

/** Static sample khata card shown in the landing hero (hard-coded data, no API call). */
export function HeroLedgerCard() {
  const { t } = useLanguage();
  return (
    <div className={s.card}>
      <div className={s.card__head}>
        <span className={s.card__title}>{t("landing.hero.card.title")}</span>
        <div className={s.card__wave}>
          <Waveform bars={16} />
        </div>
      </div>
      <Ledger label={t("landing.hero.card.title")} variant="inset">
        <Ledger.Row entryId="landing-credit" margin="#1">
          <div className={s.card__row}>
            <span className={s.card__label}>
              {t("landing.hero.card.credit")}
            </span>
            <span className={s.card__amount} data-type="CREDIT">
              {formatINR(500)}
            </span>
          </div>
        </Ledger.Row>
        <Ledger.Row entryId="landing-paid" margin="#2">
          <div className={s.card__row}>
            <span className={s.card__label}>{t("landing.hero.card.paid")}</span>
            <span className={s.card__amount} data-type="PAYMENT">
              +{formatINR(100)}
            </span>
          </div>
        </Ledger.Row>
        <Ledger.Row entryId="landing-asked" margin="#3">
          <div className={s.card__row}>
            <span className={s.card__label}>
              {t("landing.hero.card.asked")}
            </span>
            <span className={s.card__stamp}>
              <Stamp tone="neutral">{t("landing.hero.card.review")}</Stamp>
            </span>
          </div>
        </Ledger.Row>
      </Ledger>
    </div>
  );
}
