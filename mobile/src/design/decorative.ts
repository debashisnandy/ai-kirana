/**
 * Bangla labels set in Tiro Bangla. They are ornament next to translated text, so
 * they stay in Bangla in every language and are hidden from screen readers.
 * The font file only holds these letters: see public/fonts/README.md.
 * Verbatim copy of frontend/src/design/decorative.ts (guide §3.5).
 * Must never: be translated or shown to screen readers.
 */
export const DECORATIVE = {
  haalKhata: "হালখাতা",
  khata: "খাতা",
  paid: "জমা",
  dayClosed: "আজকের হিসাব",
  todaysKhata: "আজকের খাতা",
} as const;
