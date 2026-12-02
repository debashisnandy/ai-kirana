import s from "./stat.module.scss";
type Props = { label: string; value: string; sub?: string };
export function Stat({ label, value, sub }: Props) {
  return (
    <div className={s.stat}>
      <span className={s.stat__label}>{label}</span>
      <span className={s.stat__value}>{value}</span>
      {sub ? <span className={s.stat__sub}>{sub}</span> : null}
    </div>
  );
}
