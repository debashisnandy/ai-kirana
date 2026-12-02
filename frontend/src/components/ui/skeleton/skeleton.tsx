import s from "./skeleton.module.scss";
type Props = { rows?: number; label?: string };
export function Skeleton({ rows = 3, label = "Loading" }: Props) {
  return (
    <div
      className={s.skeleton}
      role="status"
      aria-label={label}
      aria-busy="true"
    >
      {Array.from({ length: rows }, (_, i) => (
        <span key={i} className={s.skeleton__bar} aria-hidden="true" />
      ))}
    </div>
  );
}
