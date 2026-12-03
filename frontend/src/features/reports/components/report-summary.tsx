import { useId } from "react";
import { Stat } from "@/components/ui/stat/stat";
import { formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import type { Report } from "@/lib/types";
import s from "./report-cards.module.scss";

/** The period's money, most asked-for items and what customers talked about. */
export function ReportSummary({ payload }: { payload: Report["payload"] }) {
  const { t } = useLanguage();
  const demandId = useId();
  const themesId = useId();
  const list = (items: string[]) =>
    items.length > 0 ? (
      <ul className={s.chips}>
        {/* Repeats (one per mention) collapse to one chip with a count. */}
        {Object.entries(
          items.reduce<Record<string, number>>(
            (n, i) => ({ ...n, [i]: (n[i] ?? 0) + 1 }),
            {},
          ),
        ).map(([item, n]) => (
          <li key={item} className={s.chips__chip}>
            {item}
            {n > 1 ? <span className={s.chips__count}> ×{n}</span> : null}
          </li>
        ))}
      </ul>
    ) : (
      <p className={s.none}>{t("reports.none")}</p>
    );
  return (
    <div className={s.summary}>
      <ul className={s.summary__money}>
        <li className={s.summary__stat}>
          <Stat
            tone="highlight"
            label={t("reports.khataGiven")}
            value={formatINR(payload.totalKhataGiven)}
          />
        </li>
        <li className={s.summary__stat}>
          <Stat
            tone="ok"
            label={t("reports.recovered")}
            value={formatINR(payload.totalRecovered)}
          />
        </li>
      </ul>
      <section className={s.card} aria-labelledby={demandId}>
        <h2 id={demandId} className={s.card__title}>
          {t("reports.topDemand")}
        </h2>
        {list(payload.topDemand)}
      </section>
      <section className={s.card} aria-labelledby={themesId}>
        <h2 id={themesId} className={s.card__title}>
          {t("reports.feedbackThemes")}
        </h2>
        {list(payload.feedbackThemes)}
      </section>
    </div>
  );
}
