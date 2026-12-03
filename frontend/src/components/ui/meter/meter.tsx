import type { CSSProperties } from "react";
import s from "./meter.module.scss";

type Props = { value: number; label: string; max?: number };

/**
 * A static bar for a value out of `max` (§6.2: figures the owner reads never
 * animate). Read as a meter with its label and value.
 */
export function Meter({ value, label, max = 100 }: Props) {
  const clamped = Number.isFinite(value)
    ? Math.min(max, Math.max(0, value))
    : 0;
  return (
    <div
      className={s.meter}
      role="meter"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={max}
      aria-valuenow={Math.round(clamped)}
      // The real figure, even when the bar stops at its ends (e.g. 140 or -5).
      aria-valuetext={String(Number.isFinite(value) ? Math.round(value) : 0)}
    >
      <span
        className={s.meter__fill}
        style={{ "--meter-fill": clamped / max } as CSSProperties}
      />
    </div>
  );
}
