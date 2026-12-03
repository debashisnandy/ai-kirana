import { Meter } from "@/components/ui/meter/meter";
import { useLanguage } from "@/lib/i18n";
import type { ScoreFactor } from "@/lib/types";
import s from "./report-cards.module.scss";

/** What the score is made of: each factor's value out of 100 and its weight. */
export function ScoreBreakdown({ factors }: { factors: ScoreFactor[] }) {
  const { t } = useLanguage();
  // The server's English label stands in for a factor without a translation.
  const name = (f: ScoreFactor) => {
    const key = `score.factor.${f.key}`;
    const text = t(key);
    return text === key ? f.label : text;
  };
  return (
    <ul className={s.factors}>
      {factors.map((f) => (
        <li key={f.key} className={s.factors__item}>
          <span className={s.factors__name}>
            {name(f)}{" "}
            <span className={s.factors__weight}>
              {Math.round(f.weight * 100)}%
            </span>
          </span>
          <span className={s.factors__value}>{Math.round(f.value)}</span>
          <span className={s.factors__bar}>
            <Meter value={f.value} label={name(f)} />
          </span>
        </li>
      ))}
    </ul>
  );
}
