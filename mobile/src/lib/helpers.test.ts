/**
 * Helpers port tests (guide §9.2): the web helpers.test.ts cases, kept.
 * Must never: assert ₹0 for a null amount.
 */
import {
  AMOUNT_UNCLEAR,
  clampChunkSec,
  clampScore,
  computeCustomerDues,
  confidenceBand,
  confidencePercent,
  deriveDeviceStatus,
  formatAmount,
  formatBytes,
  formatDurationSec,
  formatINR,
  needsReview,
  normalizeChunkDurationSec,
  planChunks,
  scoreBand,
  splitIntoChunks,
  weightedScore,
} from "./helpers";

// Protects: chunk splitting keeps a short final chunk and no empty tail.
describe("chunk splitting", () => {
  it.each([
    [100, undefined, [45, 45, 10]],
    [90, undefined, [45, 45]],
    [12, undefined, [12]],
    [0, undefined, []],
    [-5, undefined, []],
    [Number.NaN, undefined, []],
    [100, 10, [30, 30, 30, 10]],
  ])("splitIntoChunks(%s, %s) → %j", (total, size, want) => {
    expect(splitIntoChunks(total, size)).toEqual(want);
  });

  // Protects: configured chunk length clamped to 30–60 (§7.3).
  it.each([
    [10, 30],
    [120, 60],
    [45, 45],
    [Number.NaN, 45],
  ])("clampChunkSec(%s) → %s", (input, want) => {
    expect(clampChunkSec(input)).toBe(want);
  });

  // Protects: plans carry sequential seq numbers from startSeq.
  it("plans chunks with sequential seq numbers", () => {
    expect(planChunks(100, 45, 3)).toEqual([
      { seq: 3, durationSec: 45 },
      { seq: 4, durationSec: 45 },
      { seq: 5, durationSec: 10 },
    ]);
  });

  // Protects: fractional/negative durations normalise safely.
  it.each([
    [44.6, 45],
    [-1, 0],
    [Number.NaN, 0],
  ])("normalizeChunkDurationSec(%s) → %s", (input, want) => {
    expect(normalizeChunkDurationSec(input)).toBe(want);
  });
});

// Protects: byte/duration/INR formatting matches the web exactly.
describe("formatting helpers", () => {
  it.each([
    [512, "512 B"],
    [2048, "2.0 KB"],
    [3 * 1024 * 1024, "3.0 MB"],
    [-1, "0 B"],
  ])("formatBytes(%s) → %s", (input, want) => {
    expect(formatBytes(input)).toBe(want);
  });

  it.each([
    [45, "45s"],
    [65, "1m 05s"],
    [600, "10m 00s"],
  ])("formatDurationSec(%s) → %s", (input, want) => {
    expect(formatDurationSec(input)).toBe(want);
  });

  // Protects: Indian grouping; null amount is never ₹0 (§11.2 rule 5).
  it.each([
    [4210, "₹4,210"],
    [112000, "₹1,12,000"],
    [0, "₹0"],
    [null, "—"],
    [undefined, "—"],
  ])("formatINR(%s) → %s", (input, want) => {
    expect(formatINR(input)).toBe(want);
  });

  // Protects: owner-facing rows say "amount unclear" for null (§6/§8.4).
  it.each([
    [null, AMOUNT_UNCLEAR],
    [undefined, AMOUNT_UNCLEAR],
    [500, "₹500"],
    [0, "₹0"],
  ])("formatAmount(%s) → %s", (input, want) => {
    expect(formatAmount(input)).toBe(want);
  });
});

// Protects: confidence/score bands keep the web thresholds.
describe("confidence + score display helpers", () => {
  it.each([
    [0.42, true, "review"],
    [0.6, false, "medium"],
    [0.7, false, "medium"],
    [0.92, false, "high"],
  ])("confidence %s needsReview=%s band=%s", (conf, review, band) => {
    expect(needsReview(conf)).toBe(review);
    expect(confidenceBand(conf)).toBe(band);
  });

  it.each([
    [0.92, 92],
    [1.4, 100],
    [-0.2, 0],
    [Number.NaN, 0],
  ])("confidencePercent(%s) → %s", (input, want) => {
    expect(confidencePercent(input)).toBe(want);
  });

  it.each([
    [108, 100],
    [-3, 0],
  ])("clampScore(%s) → %s", (input, want) => {
    expect(clampScore(input)).toBe(want);
  });

  it.each([
    [72, "good"],
    [35, "low"],
    [50, "growing"],
    [90, "excellent"],
  ])("scoreBand(%s) → %s", (input, want) => {
    expect(scoreBand(input)).toBe(want);
  });

  // Protects: weighted score normalises weights and clamps values.
  it("computes a weighted score and normalises weights", () => {
    const factors = [
      { weight: 0.3, value: 80 },
      { weight: 0.25, value: 60 },
      { weight: 0.2, value: 100 },
      { weight: 0.15, value: 40 },
      { weight: 0.1, value: 50 },
    ];
    expect(weightedScore(factors)).toBe(70);
    expect(weightedScore([])).toBe(0);
    expect(weightedScore([{ weight: 1, value: 140 }])).toBe(100);
  });
});

// Protects: device status priority and dues counting rules (web parity).
describe("device status + khata dues", () => {
  it.each([
    [false, true, true, "idle"],
    [true, true, false, "recording"],
    [true, false, true, "uploading"],
    [true, false, false, "idle"],
  ])(
    "deriveDeviceStatus(open=%s rec=%s pending=%s) → %s",
    (open, rec, pending, want) => {
      expect(deriveDeviceStatus(open, rec, pending)).toBe(want);
    },
  );

  // Protects: only confirmed, non-review entries count in dues.
  it("counts only confirmed, non-review entries in dues", () => {
    const dues = computeCustomerDues([
      {
        customerName: "Ramesh",
        type: "CREDIT",
        amount: 500,
        confirmed: true,
        needsReview: false,
      },
      {
        customerName: "Ramesh",
        type: "PAYMENT",
        amount: 200,
        confirmed: true,
        needsReview: false,
      },
      {
        customerName: "Ramesh",
        type: "CREDIT",
        amount: 999,
        confirmed: false,
        needsReview: false,
      },
      {
        customerName: "Sita",
        type: "CREDIT",
        amount: 300,
        confirmed: true,
        needsReview: true,
      },
      {
        customerName: "Sita",
        type: "CREDIT",
        amount: 100,
        paidAmount: 40,
        confirmed: true,
        needsReview: false,
      },
    ]);
    expect(dues).toEqual({ Ramesh: 300, Sita: 60 });
  });
});
