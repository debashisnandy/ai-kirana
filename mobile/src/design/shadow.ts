/**
 * Hard shadows (guide §3.2). Responsibility: produce the solid ink offset
 * shadow (no blur) via RN `boxShadow` on the New Architecture.
 * Must never: use `elevation` or blurred shadows.
 */
import { border, color, radius, shadow } from "./tokens";

/** Shadow size token. */
export type HardShadowSize = keyof typeof shadow;

/**
 * Returns a style object with `boxShadow: "<n>px <n>px 0px 0px <border>"`.
 * Side effects: none (pure). Errors: none.
 */
export function hardShadow(size: HardShadowSize): { boxShadow: string } {
  const n = shadow[size];
  return { boxShadow: `${n}px ${n}px 0px 0px ${color.border}` };
}

/**
 * Ink-box style helper (port of web `ink-box` mixin, guide §3.7): ink border
 * + md radius + hard shadow. Pure; no side effects.
 */
export function inkBox(size: HardShadowSize = "md"): {
  borderWidth: number;
  borderColor: string;
  borderRadius: number;
  boxShadow: string;
} {
  return {
    borderWidth: border.w,
    borderColor: color.border,
    borderRadius: radius.md,
    ...hardShadow(size),
  };
}
