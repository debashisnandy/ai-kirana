import { useId } from "react";
import { ScoreBadge } from "@/components/ui/score-badge/score-badge";
import { useLanguage } from "@/lib/i18n";
import s from "./dashboard-cards.module.scss";

/** The Improvement Score as a stuck-on badge, with what it measures. */
export function ScoreCard({ score }: { score: number | null }) {
  const { t } = useLanguage();
  const titleId = useId();
  return (
    <section className={s["score-card"]} aria-labelledby={titleId}>
      {score === null ? null : (
        <ScoreBadge score={score} label={t("dash.score")} />
      )}
      <div className={s["score-card__text"]}>
        <h2 id={titleId} className={s["dash-card__title"]}>
          {t("dash.score")}
        </h2>
        <p className={s["score-card__help"]}>
          {score === null ? t("dash.noScore") : t("dash.scoreHelp")}
        </p>
      </div>
    </section>
  );
}
