/**
 * Design tokens (guide §3.1). Responsibility: the ONLY place raw hex/px
 * values live in mobile/. Tier-1 primitives are private to this module.
 * Must never: be bypassed with literals elsewhere, or invent new colours.
 * Source of truth: frontend/src/design/tokens.css (web wins on conflict).
 */
// Tier 1 — primitives (not exported)
const p = {
  red700: "#8f0b21",
  red600: "#c8102e",
  red100: "#ffe3e7",
  red50: "#ffd9df",
  haldi400: "#ffc928",
  haldi100: "#fff4cc",
  leaf600: "#0b7a41",
  leaf200: "#9be7b9",
  leaf100: "#e1f8ea",
  sky200: "#bfe3ff",
  pink200: "#ffb3c1",
  ink900: "#121212",
  ink600: "#444444",
  ink500: "#555555",
  paper0: "#ffffff",
  paper50: "#fdfdfb",
  paperTotal: "#fff8d6",
  rule200: "#cfe0f2",
} as const;

// Tier 2 — semantic (names match the web's --color-* tokens, camelCased)
/** Semantic colours; components import only these, never primitives. */
export const color = {
  binding: p.red600,
  bindingTab: p.red700,
  onBinding: p.paper0,
  onBindingTab: p.red50,
  surface: p.paper50,
  surfaceRaised: p.paper0,
  text: p.ink900,
  textMuted: p.ink600,
  border: p.ink900,
  rule: p.rule200,
  marginLine: p.red600,
  credit: p.red600,
  payment: p.leaf600,
  review: p.haldi400,
  ok: p.leaf200,
  info: p.sky200,
  attention: p.pink200,
  okBg: p.leaf100,
  reviewBg: p.haldi100,
  total: p.paperTotal,
  dangerBg: p.red100,
  highlight: p.haldi400,
  focus: p.ink900,
  focusOnBinding: p.paper0,
} as const;

/** Spacing scale in px (web --space-*). */
export const space = { 1: 4, 2: 8, 3: 12, 4: 16, 5: 20, 6: 24, 8: 32 } as const;
/** Corner radii in px (web --radius-*). */
export const radius = { sm: 8, md: 12, lg: 16, pill: 999 } as const;
/** Ink border widths; never round 2.5 (guide §3.1). */
export const border = { w: 2.5, thin: 1.5 } as const;
/** Font sizes in px (web --fs-* rem x 16). */
export const fs = {
  12: 12,
  13: 13,
  14: 14,
  15: 15,
  17: 17,
  20: 20,
  24: 24,
  32: 32,
  40: 40,
} as const;
/** Minimum tap targets in px. */
export const tap = { min: 52, sm: 44 } as const;
/** Ledger margin column width in px. */
export const ledgerMargin = 56;
/** Motion durations (ms) and easing; no other durations allowed (guide §3.3). */
export const motion = {
  press: 100,
  state: 160,
  enter: 200,
  modal: 250,
  toast: 400,
  loopPulse: 1200,
  loopWave: 900,
  easeOut: [0.23, 1, 0.32, 1] as const,
} as const;
/** Hard-shadow offsets in px, 0 blur (guide §3.2). */
export const shadow = { sm: 3, md: 4, lg: 8 } as const;
