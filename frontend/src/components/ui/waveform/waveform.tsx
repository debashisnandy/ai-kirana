import s from "./waveform.module.scss";
type Props = { bars?: number; active?: boolean; label?: string };
const SCALES = [
  s["waveform__bar--s0"],
  s["waveform__bar--s1"],
  s["waveform__bar--s2"],
  s["waveform__bar--s3"],
  s["waveform__bar--s4"],
  s["waveform__bar--s5"],
  s["waveform__bar--s6"],
  s["waveform__bar--s7"],
  s["waveform__bar--s8"],
  s["waveform__bar--s9"],
];
/** Static unless `active` (recording). Bars scale, never resize. */
export function Waveform({ bars = 24, active = false, label }: Props) {
  return (
    <div
      className={s.waveform}
      data-active={active || undefined}
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
    >
      {Array.from({ length: bars }, (_, i) => (
        <span
          key={i}
          className={`${s.waveform__bar} ${SCALES[(i * 7) % 10]}`}
        />
      ))}
    </div>
  );
}
