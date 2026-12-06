/**
 * QA B3 tests (guide §4, §5.3, §8.2–§8.4, §9.2 UI/review rows).
 * Responsibility: pin the B3 contract edges the dev suite did not cover —
 * amount variants, confidence boundaries, mock-health values, FAILED-only
 * retry, Process Now variables, failure propagation (no fake success).
 * Must never: hit the network (FakeApiClient only).
 */
import { render, screen } from "@testing-library/react-native";
import React from "react";
import { FakeApiClient } from "../../testing/fakes";
import { FailedJobNotice } from "../../features/dashboard/FailedJobNotice";
import { processNow, isFailedJob } from "../../features/processing/processNow";
import {
  confirmExtraction,
  dismissExtraction,
} from "../../features/review/actions";
import { customerName, KhataLine } from "../../features/review/KhataLine";
import { OPS } from "../../lib/operations";
import { isMockHealth } from "../mock-banner/MockBanner";
import { ConfidenceSticker } from "./ConfidenceSticker";
import { Stat } from "./Stat";

const entry = (over: Record<string, unknown>) => ({
  id: "e1",
  customer: { id: "c1", name: "Suresh" },
  type: "CREDIT",
  amount: 450,
  confidence: 0.9,
  ...over,
});

// Protects: PAYMENT shows a leading +, CREDIT does not (guide §8.4 row 1).
describe("KhataLine amount variants (B3-D)", () => {
  it("PAYMENT amount carries +, CREDIT does not, real 0 is ₹0", async () => {
    const { unmount } = await render(
      <KhataLine entry={entry({ type: "PAYMENT", amount: 500 })} />,
    );
    expect(screen.getByTestId("khata-amount").props.children).toBe("+₹500");
    await unmount();
    await render(<KhataLine entry={entry({ amount: 0 })} />);
    expect(screen.getByTestId("khata-amount").props.children).toBe("₹0");
  });
  // Protects: a non-finite amount is unknown, never a number (contract §11.2).
  it("NaN amount renders 'amount unclear'", async () => {
    await render(<KhataLine entry={entry({ amount: NaN })} />);
    expect(screen.getByTestId("khata-amount").props.children).toBe(
      "amount unclear",
    );
  });
  // Protects: the excerpt is the evidence and is never truncated (§8.4 row 3).
  it("long excerpt renders in full; string customer shape works", async () => {
    const long = "আমি ".repeat(80).trim();
    await render(
      <KhataLine entry={entry({ excerpt: long, customer: "Rina" })} />,
    );
    expect(screen.getByText(`"${long}"`)).toBeTruthy();
    expect(customerName("Rina")).toBe("Rina");
    expect(customerName({ id: "c", name: "Suresh" })).toBe("Suresh");
  });
});

// Protects: band edges 0.6 (review) and 0.8 (high), clamped percent (§4).
describe("ConfidenceSticker boundaries (B3-D/N)", () => {
  const text = async (c: number) => {
    const { unmount } = await render(<ConfidenceSticker confidence={c} />);
    const out = screen.getByText(/sure/).props.children as string;
    await unmount();
    return out;
  };
  it("0.59 needs review, 0.60 does not; percent clamps to 0–100", async () => {
    expect(await text(0.59)).toContain("59%");
    expect(await text(0.59)).toContain("Needs Review");
    expect(await text(0.6)).not.toContain("Needs Review");
    expect(await text(1.4)).toContain("100%");
    expect(await text(-0.2)).toContain("0%");
  });
});

// Protects: banner only for the contract's exact health values (§5.3, §9.2).
describe("isMockHealth values (B3-N)", () => {
  it("live/google and case variants do not trigger the banner", () => {
    expect(isMockHealth({ mock: false, gemini: "google" })).toBe(false);
    expect(isMockHealth({ mock: false, gemini: "Fake" })).toBe(false);
    expect(isMockHealth({ mock: false, gemini: "" })).toBe(false);
  });
});

// Protects: only FAILED shows the retry notice; Process Now variables (§8.2).
describe("FAILED job + Process Now (B3-D/N)", () => {
  it("RUNNING/PENDING/null show no notice; isFailedJob is FAILED-only", async () => {
    for (const s of ["RUNNING", "PENDING", "DONE", null, undefined, ""]) {
      const { unmount } = await render(
        <FailedJobNotice
          state={s}
          label="Report delayed — retry"
          retryLabel="Retry"
          onRetry={() => undefined}
        />,
      );
      expect(screen.queryByTestId("failed-job-notice")).toBeNull();
      await unmount();
    }
    expect(isFailedJob("FAILED")).toBe(true);
    expect(isFailedJob("failed")).toBe(false);
  });
  it("processNow sends triggerProcessing(shopId, shop-local date)", async () => {
    const api = new FakeApiClient();
    api.gqlResult = { triggerProcessing: { id: "j1", state: "DONE" } };
    await processNow(api, "shop-9", "2026-12-05");
    expect(api.gqlCalls).toEqual([
      {
        query: OPS.trigger,
        variables: { shopId: "shop-9", date: "2026-12-05" },
      },
    ]);
  });
});

// Protects: a failed mutation throws — callers keep the row, no fake success.
describe("review failure honesty (B3-N)", () => {
  it("confirm/dismiss failures propagate to the caller", async () => {
    const api = new FakeApiClient();
    api.gqlError = new Error("server down");
    await expect(confirmExtraction(api, "x1")).rejects.toThrow("server down");
    await expect(dismissExtraction(api, "x1")).rejects.toThrow("server down");
    expect(api.gqlCalls).toHaveLength(2);
  });
});

// Protects: Stat floor — shrinks but never below 13px at fs24 (§4).
describe("Stat limits (B3-N)", () => {
  it("minimumFontScale keeps the value at or above 13px", async () => {
    await render(<Stat label="Open Dues" value="₹9,99,99,999" testID="s" />);
    const v = screen.getByTestId("s-value");
    expect(v.props.minimumFontScale).toBeCloseTo(13 / 24);
    expect(v.props.numberOfLines).toBe(1);
  });
});
