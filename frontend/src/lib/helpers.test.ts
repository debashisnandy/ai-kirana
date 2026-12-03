import { describe, expect, it } from "vitest";
import {
  CHUNK_MAX_SEC,
  CHUNK_MIN_SEC,
  clampChunkSec,
  clampScore,
  computeCustomerDues,
  confidenceBand,
  confidencePercent,
  deriveDeviceStatus,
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

describe("chunk splitting", () => {
  it("splits 100s into 45+45+10", () => {
    expect(splitIntoChunks(100)).toEqual([45, 45, 10]);
  });
  it("returns a single chunk for an exact multiple (no empty tail)", () => {
    expect(splitIntoChunks(90)).toEqual([45, 45]);
  });
  it("keeps a short final chunk on Stop", () => {
    expect(splitIntoChunks(12)).toEqual([12]);
  });
  it("returns no chunks for zero/invalid totals", () => {
    expect(splitIntoChunks(0)).toEqual([]);
    expect(splitIntoChunks(-5)).toEqual([]);
    expect(splitIntoChunks(Number.NaN)).toEqual([]);
  });
  it("clamps the configured chunk size into 30–60s", () => {
    expect(clampChunkSec(10)).toBe(CHUNK_MIN_SEC);
    expect(clampChunkSec(120)).toBe(CHUNK_MAX_SEC);
    expect(splitIntoChunks(100, 10)).toEqual([30, 30, 30, 10]);
  });
  it("plans chunks with sequential seq numbers", () => {
    expect(planChunks(100, 45, 3)).toEqual([
      { seq: 3, durationSec: 45 },
      { seq: 4, durationSec: 45 },
      { seq: 5, durationSec: 10 },
    ]);
  });
  it("normalises fractional/negative durations", () => {
    expect(normalizeChunkDurationSec(44.6)).toBe(45);
    expect(normalizeChunkDurationSec(-1)).toBe(0);
  });
});

describe("formatting helpers", () => {
  it("formats bytes as B/KB/MB", () => {
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(2048)).toBe("2.0 KB");
    expect(formatBytes(3 * 1024 * 1024)).toBe("3.0 MB");
    expect(formatBytes(-1)).toBe("0 B");
  });
  it("formats durations as seconds then minutes", () => {
    expect(formatDurationSec(45)).toBe("45s");
    expect(formatDurationSec(65)).toBe("1m 05s");
    expect(formatDurationSec(600)).toBe("10m 00s");
  });
  it("formats INR with Indian grouping and dashes for missing amounts", () => {
    expect(formatINR(4210)).toBe("₹4,210");
    expect(formatINR(112000)).toBe("₹1,12,000");
    expect(formatINR(null)).toBe("—");
    expect(formatINR(undefined)).toBe("—");
  });
});

describe("confidence + score display helpers", () => {
  it("flags low confidence as needs-review below 0.60", () => {
    expect(needsReview(0.42)).toBe(true);
    expect(needsReview(0.6)).toBe(false);
    expect(confidenceBand(0.42)).toBe("review");
    expect(confidenceBand(0.7)).toBe("medium");
    expect(confidenceBand(0.92)).toBe("high");
  });
  it("clamps confidence percent into 0–100", () => {
    expect(confidencePercent(0.92)).toBe(92);
    expect(confidencePercent(1.4)).toBe(100);
    expect(confidencePercent(-0.2)).toBe(0);
  });
  it("clamps scores and labels bands", () => {
    expect(clampScore(108)).toBe(100);
    expect(clampScore(-3)).toBe(0);
    expect(scoreBand(72)).toBe("good");
    expect(scoreBand(35)).toBe("low");
  });
  it("computes a weighted score and normalises weights", () => {
    const factors = [
      { weight: 0.3, value: 80 },
      { weight: 0.25, value: 60 },
      { weight: 0.2, value: 100 },
      { weight: 0.15, value: 40 },
      { weight: 0.1, value: 50 },
    ];
    // (24 + 15 + 20 + 6 + 5) / 1.0 = 70
    expect(weightedScore(factors)).toBe(70);
    expect(weightedScore([])).toBe(0);
    // Out-of-range factor values are clamped before weighting.
    expect(weightedScore([{ weight: 1, value: 140 }])).toBe(100);
  });
});

describe("device status + khata dues", () => {
  it("derives the status pill without a microphone", () => {
    expect(deriveDeviceStatus(false, true, true)).toBe("idle");
    expect(deriveDeviceStatus(true, true, false)).toBe("recording");
    expect(deriveDeviceStatus(true, false, true)).toBe("uploading");
    expect(deriveDeviceStatus(true, false, false)).toBe("idle");
  });
  it("counts only confirmed, non-review entries in dues", () => {
    const dues = computeCustomerDues([
      {
        customerName: "Ramesh-da",
        type: "CREDIT",
        amount: 640,
        confirmed: true,
        needsReview: false,
      },
      {
        customerName: "Ramesh-da",
        type: "PAYMENT",
        amount: 300,
        paidAmount: 300,
        confirmed: true,
        needsReview: false,
      },
      {
        customerName: "Bablu-da",
        type: "CREDIT",
        amount: 120,
        confirmed: false,
        needsReview: true,
      },
    ]);
    expect(dues).toEqual({ "Ramesh-da": 340 });
  });
  it("subtracts what was marked paid on a credit row, like the backend (§6.4)", () => {
    const dues = computeCustomerDues([
      {
        customerName: "A",
        type: "CREDIT",
        amount: 640,
        paidAmount: 640,
        confirmed: true,
        needsReview: false,
      },
      {
        customerName: "B",
        type: "CREDIT",
        amount: 500,
        paidAmount: 200,
        confirmed: true,
        needsReview: false,
      },
      // A payment row counts its own amount.
      {
        customerName: "B",
        type: "PAYMENT",
        amount: 100,
        confirmed: true,
        needsReview: false,
      },
    ]);
    expect(dues).toEqual({ A: 0, B: 200 });
  });
});

describe("edge cases (checker additions)", () => {
  it("handles non-finite inputs without throwing", () => {
    expect(formatBytes(Number.NaN)).toBe("0 B");
    expect(formatINR(Number.NaN)).toBe("—");
    expect(clampScore(Number.NaN)).toBe(0);
    expect(confidencePercent(Number.NaN)).toBe(0);
    expect(clampChunkSec(Number.NaN)).toBe(45);
    expect(needsReview(0.6, 0.6)).toBe(false);
    expect(scoreBand(39)).toBe("low");
    expect(scoreBand(60)).toBe("good");
    expect(scoreBand(80)).toBe("excellent");
  });
  it("ignores zero/negative weights and null amounts in dues", () => {
    expect(
      weightedScore([
        { weight: 0, value: 90 },
        { weight: -1, value: 10 },
      ]),
    ).toBe(0);
    expect(
      weightedScore([
        { weight: 0, value: 90 },
        { weight: 2, value: 50 },
      ]),
    ).toBe(50);
    expect(
      computeCustomerDues([
        {
          customerName: "A",
          type: "CREDIT",
          amount: null,
          confirmed: true,
          needsReview: false,
        },
        {
          customerName: "A",
          type: "PAYMENT",
          amount: 200,
          confirmed: true,
          needsReview: false,
        },
      ]),
    ).toEqual({ A: -200 });
  });
  it("plans zero chunks for empty recordings", () => {
    expect(planChunks(0)).toEqual([]);
    expect(formatDurationSec(0)).toBe("0s");
  });
});
