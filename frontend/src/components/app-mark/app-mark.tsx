/**
 * Brand app mark: ledger book with voice waveform, red binding spine and haldi
 * bookmark in the ink-box style. Geometry matches `mobile/src/design/AppMark.tsx`.
 * Decorative: the wordmark beside it carries the name.
 */
export const APP_MARK_VIEWBOX = "0 0 120 120";
export const APP_MARK_BARS = [14, 30, 44, 24, 36, 18] as const;

export function AppMark({ size = 32 }: { size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox={APP_MARK_VIEWBOX}
      aria-hidden="true"
      focusable="false"
    >
      <rect
        x={14}
        y={14}
        width={98}
        height={98}
        rx={16}
        fill="var(--color-border)"
      />
      <rect
        x={6}
        y={6}
        width={98}
        height={98}
        rx={16}
        fill="var(--color-surface-raised)"
      />
      <path
        d="M22 6 H32 V104 H22 A16 16 0 0 1 6 88 V22 A16 16 0 0 1 22 6 Z"
        fill="var(--color-binding-tab)"
      />
      <line
        x1={32}
        y1={6}
        x2={32}
        y2={104}
        stroke="var(--color-border)"
        strokeWidth={4}
      />
      <line
        x1={42}
        y1={82}
        x2={94}
        y2={82}
        stroke="var(--color-rule)"
        strokeWidth={3}
      />
      <line
        x1={42}
        y1={92}
        x2={94}
        y2={92}
        stroke="var(--color-rule)"
        strokeWidth={3}
      />
      {APP_MARK_BARS.map((h, i) => (
        <rect
          key={i}
          x={44 + i * 9}
          y={52 - h / 2}
          width={5}
          height={h}
          rx={2.5}
          fill="var(--color-border)"
        />
      ))}
      <path
        d="M78 6 H92 V34 L85 27 L78 34 Z"
        fill="var(--color-highlight)"
        stroke="var(--color-border)"
        strokeWidth={3}
        strokeLinejoin="round"
      />
      <rect
        x={6}
        y={6}
        width={98}
        height={98}
        rx={16}
        fill="none"
        stroke="var(--color-border)"
        strokeWidth={5}
      />
    </svg>
  );
}
