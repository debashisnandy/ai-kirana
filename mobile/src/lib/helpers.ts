/**
 * Pure display/domain helpers. Responsibility: chunk sizing, money,
 * confidence and dues maths with no I/O.
 * Must never: do network/file I/O, render ₹0 for an unknown amount, or
 * count unconfirmed/needs-review rows in dues.
 * Port of frontend/src/lib/helpers.ts (guide §6, §7.3, §7.5).
 */

/** Score factor shape (port of frontend/src/lib/types.ts ScoreFactor). */
export interface ScoreFactor {
  key: string;
  label: string;
  weight: number;
  value: number;
}

/** Confidence below this needs the owner's check (web NEEDS_REVIEW_THRESHOLD). */
export const NEEDS_REVIEW_THRESHOLD = 0.6;

export const CHUNK_TARGET_SEC = 45;
export const CHUNK_MIN_SEC = 30;
export const CHUNK_MAX_SEC = 60;

/** Text shown when an amount is unknown — never ₹0, never blank (§11.2 rule 5). */
export const AMOUNT_UNCLEAR = "amount unclear";

/**
 * Round a measured recording duration to whole seconds.
 * Contract: non-finite or <= 0 → 0, else Math.round. Side effects: none.
 */
export function normalizeChunkDurationSec(sec: number): number {
  if (!Number.isFinite(sec) || sec <= 0) return 0;
  return Math.round(sec);
}

/**
 * Clamp a configured chunk length into the device contract range 30–60s.
 * Contract: non-finite → 45 (CHUNK_TARGET_SEC), else round then clamp.
 */
export function clampChunkSec(sec: number): number {
  if (!Number.isFinite(sec)) return CHUNK_TARGET_SEC;
  return Math.min(CHUNK_MAX_SEC, Math.max(CHUNK_MIN_SEC, Math.round(sec)));
}

/**
 * Split a total recording length into chunk durations.
 * Contract: every chunk except the last is exactly the clamped size; the
 * last holds the remainder (may be < 30s on Stop). Zero/invalid → [].
 */
export function splitIntoChunks(
  totalSec: number,
  chunkSec: number = CHUNK_TARGET_SEC,
): number[] {
  const total = normalizeChunkDurationSec(totalSec);
  if (total === 0) return [];
  const size = clampChunkSec(chunkSec);
  const chunks: number[] = [];
  let remaining = total;
  while (remaining > size) {
    chunks.push(size);
    remaining -= size;
  }
  if (remaining > 0) chunks.push(remaining);
  return chunks;
}

/**
 * Chunk plan with sequence numbers, as the uploader sends them.
 * Contract: seq starts at startSeq and increases by 1 per chunk.
 */
export function planChunks(
  totalSec: number,
  chunkSec: number = CHUNK_TARGET_SEC,
  startSeq = 0,
): { seq: number; durationSec: number }[] {
  return splitIntoChunks(totalSec, chunkSec).map((durationSec, i) => ({
    seq: startSeq + i,
    durationSec,
  }));
}

/** Human byte size. Contract: invalid/negative → "0 B". */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return "0 B";
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

/** "45s" under a minute, "1m 05s" at/above a minute. */
export function formatDurationSec(sec: number): string {
  const s = normalizeChunkDurationSec(sec);
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  const rest = s % 60;
  return `${m}m ${String(rest).padStart(2, "0")}s`;
}

/**
 * Indian-format rupee display (web parity).
 * Contract: null/undefined/non-finite → "—" (em dash), else ₹ + en-IN
 * grouping. Never returns ₹0 for an unknown amount. For owner-facing
 * khata rows use formatAmount, which says "amount unclear" instead.
 */
export function formatINR(amount: number | null | undefined): string {
  if (amount === null || amount === undefined || !Number.isFinite(amount))
    return "—";
  return `₹${amount.toLocaleString("en-IN")}`;
}

/**
 * Owner-facing amount for khata rows (guide §6, §8.4).
 * Contract: null/undefined/non-finite → "amount unclear"; else formatINR.
 * A real 0 is a real amount and renders ₹0.
 */
export function formatAmount(amount: number | null | undefined): string {
  if (amount === null || amount === undefined || !Number.isFinite(amount))
    return AMOUNT_UNCLEAR;
  return formatINR(amount);
}

/** True when confidence is below the review threshold (default 0.6). */
export function needsReview(
  confidence: number,
  threshold: number = NEEDS_REVIEW_THRESHOLD,
): boolean {
  return confidence < threshold;
}

/** Confidence as a whole percent, clamped to 0–100; non-finite → 0. */
export function confidencePercent(confidence: number): number {
  if (!Number.isFinite(confidence)) return 0;
  return Math.round(Math.min(1, Math.max(0, confidence)) * 100);
}

export type ConfidenceBand = "review" | "medium" | "high";

/** Band: review < 0.6, medium < 0.8, else high. */
export function confidenceBand(confidence: number): ConfidenceBand {
  if (needsReview(confidence)) return "review";
  if (confidence < 0.8) return "medium";
  return "high";
}

/** Score clamped to an integer in 0–100; non-finite → 0. */
export function clampScore(score: number): number {
  if (!Number.isFinite(score)) return 0;
  return Math.min(100, Math.max(0, Math.round(score)));
}

export type ScoreBand = "low" | "growing" | "good" | "excellent";

/** Band: low < 40, growing < 60, good < 80, else excellent. */
export function scoreBand(score: number): ScoreBand {
  const s = clampScore(score);
  if (s < 40) return "low";
  if (s < 60) return "growing";
  if (s < 80) return "good";
  return "excellent";
}

/**
 * Weighted Improvement Score; weights are normalised so they need not
 * sum to 1. Contract: no positive weight → 0. Values clamped first.
 */
export function weightedScore(
  factors: Pick<ScoreFactor, "weight" | "value">[],
): number {
  const totalWeight = factors.reduce(
    (sum, f) => sum + (f.weight > 0 ? f.weight : 0),
    0,
  );
  if (totalWeight === 0) return 0;
  const raw =
    factors.reduce(
      (sum, f) => sum + (f.weight > 0 ? f.weight * clampScore(f.value) : 0),
      0,
    ) / totalWeight;
  return clampScore(raw);
}

export type DeviceStatus = "recording" | "uploading" | "idle";

/**
 * Status-pill derivation (web deriveDeviceStatus).
 * Contract: closed shop → idle; recording wins over pending upload.
 */
export function deriveDeviceStatus(
  isOpen: boolean,
  isRecording: boolean,
  hasPendingUpload: boolean,
): DeviceStatus {
  if (!isOpen) return "idle";
  if (isRecording) return "recording";
  if (hasPendingUpload) return "uploading";
  return "idle";
}

export interface DueEntry {
  customerName: string;
  type: "CREDIT" | "PAYMENT";
  amount: number | null;
  paidAmount?: number;
  confirmed: boolean;
  needsReview: boolean;
}

/**
 * Per-customer dues from khata entries.
 * Contract: only confirmed, non-review entries count; CREDIT adds
 * amount − paidAmount, PAYMENT subtracts amount. Null amount counts as 0
 * here only as arithmetic input — display must use formatAmount.
 */
export function computeCustomerDues(
  entries: DueEntry[],
): Record<string, number> {
  const dues: Record<string, number> = {};
  for (const e of entries) {
    if (!e.confirmed || e.needsReview) continue;
    // Same rule as the backend CustomerDues: a payment row subtracts its
    // amount; a credit row adds its amount less whatever was marked paid.
    const delta =
      e.type === "CREDIT"
        ? (e.amount ?? 0) - (e.paidAmount ?? 0)
        : -(e.amount ?? 0);
    dues[e.customerName] = (dues[e.customerName] ?? 0) + delta;
  }
  return dues;
}
