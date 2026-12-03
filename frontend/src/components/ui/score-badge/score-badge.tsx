import s from "./score-badge.module.scss";
type Props = { score: number; label: string };
export function ScoreBadge({ score, label }: Props) {
  const value = Math.min(100, Math.max(0, Math.round(score)));
  return (
    <div
      className={s["score-badge"]}
      role="img"
      aria-label={`${label}: ${value} / 100`}
    >
      <span className={s["score-badge__value"]}>{value}</span>
      {/* The label names the badge for screen readers; the card beside it shows it. */}
      <span className={s["score-badge__label"]}>/ 100</span>
    </div>
  );
}
