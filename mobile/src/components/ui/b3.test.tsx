/**
 * B3 component/screen tests (guide §9.2 UI + review rows). Responsibility:
 * prove null-amount honesty, mock-banner rule, FAILED-job retry, one-line
 * Stat, and Confirm/Dismiss wiring. Must never: hit the network.
 */
import { fireEvent, render, screen } from "@testing-library/react-native";
import React from "react";
import { FakeApiClient } from "../../testing/fakes";
import { FailedJobNotice } from "../../features/dashboard/FailedJobNotice";
import {
  confirmExtraction,
  dismissExtraction,
} from "../../features/review/actions";
import { KhataLine } from "../../features/review/KhataLine";
import { OPS } from "../../lib/operations";
import { isMockHealth, MockBanner } from "../mock-banner/MockBanner";
import { LanguageProvider } from "../../lib/i18n";
import { MemoryStorage } from "../../lib/storage";
import { Stat } from "./Stat";

describe("KhataLine amount honesty", () => {
  it("null amount renders 'amount unclear', never ₹0", async () => {
    await render(
      <KhataLine
        entry={{
          id: "e1",
          customer: { id: "c1", name: "Suresh" },
          type: "CREDIT",
          amount: null,
          confidence: 0.5,
        }}
      />,
    );
    expect(screen.getByTestId("khata-amount").props.children).toBe(
      "amount unclear",
    );
    expect(screen.queryByText("₹0")).toBeNull();
  });
  it("real amount renders with Indian formatting", async () => {
    await render(
      <KhataLine
        entry={{
          id: "e2",
          customer: { id: "c1", name: "Suresh" },
          type: "PAYMENT",
          amount: 500,
          confidence: 0.9,
        }}
      />,
    );
    expect(screen.getByTestId("khata-amount").props.children).toContain("500");
  });
});

describe("mock banner rule (§9.2)", () => {
  it("isMockHealth only for mock:true or gemini fake/mock", () => {
    expect(isMockHealth({ mock: true, gemini: "live" })).toBe(true);
    expect(isMockHealth({ mock: false, gemini: "fake" })).toBe(true);
    expect(isMockHealth({ mock: false, gemini: "mock" })).toBe(true);
    expect(isMockHealth({ mock: false, gemini: "live" })).toBe(false);
    expect(isMockHealth(null)).toBe(false);
    expect(isMockHealth(undefined)).toBe(false);
  });
  it("MockBanner renders only when mock", async () => {
    const storage = new MemoryStorage();
    const live = await render(
      <LanguageProvider storage={storage}>
        <MockBanner health={{ mock: false, gemini: "live" }} />
      </LanguageProvider>,
    );
    expect(live.queryByTestId("mock-banner")).toBeNull();
    await live.unmount();
    await render(
      <LanguageProvider storage={storage}>
        <MockBanner health={{ mock: true, gemini: "live" }} />
      </LanguageProvider>,
    );
    expect(screen.getByTestId("mock-banner")).toBeTruthy();
  });
});

describe("FAILED job (§8.2)", () => {
  it("FAILED shows 'Report delayed - retry', other states do not", async () => {
    const onRetry = jest.fn();
    const { rerender } = await render(
      <FailedJobNotice
        state="FAILED"
        label="Report delayed — retry"
        retryLabel="Retry"
        onRetry={onRetry}
      />,
    );
    expect(screen.getByTestId("failed-job-notice")).toBeTruthy();
    expect(screen.getByText("Report delayed — retry")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("failed-job-retry"));
    expect(onRetry).toHaveBeenCalledTimes(1);
    await rerender(
      <FailedJobNotice
        state="DONE"
        label="Report delayed — retry"
        retryLabel="Retry"
        onRetry={onRetry}
      />,
    );
    expect(screen.queryByTestId("failed-job-notice")).toBeNull();
  });
});

describe("Stat one line (§9.2)", () => {
  it("value is exactly one line and shrinks to fit", async () => {
    await render(<Stat label="Khata Given" value="₹12,34,567" testID="stat" />);
    const v = screen.getByTestId("stat-value");
    expect(v.props.numberOfLines).toBe(1);
    expect(v.props.adjustsFontSizeToFit).toBe(true);
  });
});

describe("review actions (§9.2)", () => {
  it("Confirm sends confirmExtraction with the right id + KHATA", async () => {
    const api = new FakeApiClient();
    await confirmExtraction(api, "ext-42");
    expect(api.gqlCalls).toEqual([
      { query: OPS.confirm, variables: { id: "ext-42", kind: "KHATA" } },
    ]);
  });
  it("Dismiss mutation also uses KHATA, and KhataLine asks first (no direct call)", async () => {
    const api = new FakeApiClient();
    const onDismiss = jest.fn();
    await render(
      <KhataLine
        entry={{
          id: "ext-7",
          customer: { id: "c1", name: "Rina" },
          type: "CREDIT",
          amount: 200,
          confidence: 0.4,
        }}
        onDismiss={onDismiss}
      />,
    );
    await fireEvent.press(screen.getByTestId("khata-dismiss"));
    // Asking first = the row only signals intent; the mutation has not run.
    expect(onDismiss).toHaveBeenCalledWith("ext-7");
    expect(api.gqlCalls).toEqual([]);
    await dismissExtraction(api, "ext-7");
    expect(api.gqlCalls).toEqual([
      { query: OPS.dismiss, variables: { id: "ext-7", kind: "KHATA" } },
    ]);
  });
  it("Confirm button on the row fires with the row id", async () => {
    const onConfirm = jest.fn();
    await render(
      <KhataLine
        entry={{
          id: "ext-9",
          customer: { id: "c1", name: "Rina" },
          type: "CREDIT",
          amount: 200,
          confidence: 0.4,
        }}
        onConfirm={onConfirm}
      />,
    );
    await fireEvent.press(screen.getByTestId("khata-confirm"));
    expect(onConfirm).toHaveBeenCalledWith("ext-9");
  });
});
