import type { CSSProperties } from "react";
import s from "./stat.module.scss";

export type StatTone = "plain" | "highlight" | "ok" | "info" | "attention";
type Props = { label: string; value: string; sub?: string; tone?: StatTone };

/** A key figure on a solid sticker colour. */
export function Stat({ label, value, sub, tone = "plain" }: Props) {
  return (
    <div className={s.stat} data-tone={tone}>
      <span className={s.stat__label}>{label}</span>
      {/* The length lets CSS shrink a long figure to fit on one line. */}
      <span
        className={s.stat__value}
        style={{ "--stat-chars": Math.max(value.length, 4) } as CSSProperties}
      >
        {value}
      </span>
      {sub ? <span className={s.stat__sub}>{sub}</span> : null}
    </div>
  );
}
