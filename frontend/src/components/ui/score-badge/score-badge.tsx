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
      <span className={s["score-badge__label"]}>{label}</span>
    </div>
  );
}
