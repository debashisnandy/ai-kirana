/**
 * The zone as typed, trimmed, if Intl can use it; otherwise null. Every date in
 * the app is computed in it. Stray spaces from a phone keyboard are not an error.
 * It is not rewritten to a "canonical" name: ICU builds disagree on it
 * (Asia/Kolkata vs Asia/Calcutta).
 */
export function checkedZone(zone: string): string | null {
  const trimmed = zone.trim();
  if (!trimmed) return null;
  try {
    new Intl.DateTimeFormat("en", { timeZone: trimmed });
    return trimmed;
  } catch {
    return null;
  }
}

/** Default shop timezone (contract RegisterShopInput.timezone). */
export const DEFAULT_TIMEZONE = "Asia/Kolkata";
