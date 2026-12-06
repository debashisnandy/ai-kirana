import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DICTS, UI_LANGUAGES } from "@/lib/i18n";
import { pipelineCopy } from "@/lib/pipeline-copy";
import type { EvidenceSpan } from "@/lib/types";
import { EvidenceCard } from "@/features/khata/components/evidence-card";
import { mockGql } from "@/testing/mock-gql";
import { renderPage } from "@/testing/render-page";
import { example } from "@/testing/v4-example";
import { CustomersRoute } from "./customers";
import { KhataRoute } from "./khata";
import { ReportsRoute } from "./reports";
import { TranscriptsRoute } from "./transcripts";

const data = <T,>(name: string) =>
  example<{ response: { data: T } }>(name).response.data;

describe("dashboard pipeline data", () => {
  it("shows review reasons and balance candidates and sends owner decisions", async () => {
    const { needsReview } = data<{ needsReview: Record<string, unknown>[] }>(
      "g03-needs-review",
    );
    const calls = mockGql({
      khataLedger: [
        { ...needsReview[0], customer: { name: "गुप्ता जी" }, needsReview: true },
        {
          ...needsReview[1],
          customer: null,
          spokenName: "শ্যাম",
          needsReview: true,
        },
        {
          ...needsReview[0],
          id: "clear",
          reviewReasons: [],
          candidates: [],
          needsReview: true,
        },
      ],
      selectCustomer: data<Record<string, unknown>>("g09-select-customer")
        .selectCustomer,
      approveAllClear: data<Record<string, unknown>>("g08-approve-all-clear")
        .approveAllClear,
      addCustomerLabel: data<Record<string, unknown>>("g11-add-customer-label")
        .addCustomerLabel,
    });
    renderPage(<KhataRoute />);
    expect(await screen.findByText("Unclear amount")).toBeTruthy();
    expect(screen.getByText("Which customer?")).toBeTruthy();
    expect(screen.getByText("Which শ্যাম?")).toBeTruthy();
    expect(
      screen.getAllByText("गुप्ता जी का 50 पैसा pending है").length,
    ).toBeGreaterThan(0);
    expect(screen.getAllByText(/L0001/).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole("button", { name: /Building 4 · ₹0/ }));
    await waitFor(() =>
      expect(calls).toContainEqual({
        field: "selectCustomer",
        variables: { entryId: "kh-shyam-300", customerId: "cus-shyam-b4" },
      }),
    );
    fireEvent.click(screen.getAllByRole("button", { name: "Add label" })[0]);
    fireEvent.change(screen.getByLabelText("Label"), {
      target: { value: "Gate 2" },
    });
    fireEvent.click(screen.getAllByRole("button", { name: "Save" }).at(-1)!);
    await waitFor(() =>
      expect(calls).toContainEqual({
        field: "addCustomerLabel",
        variables: { customerId: "cus-shyam-b4", label: "Gate 2" },
      }),
    );
    fireEvent.click(screen.getByRole("button", { name: "Approve all clear" }));
    await waitFor(() =>
      expect(calls).toContainEqual({
        field: "approveAllClear",
        variables: { shopId: "shop-9" },
      }),
    );
  });

  it("keeps an unresolved low-confidence record pending", async () => {
    const { needsReview } = data<{ needsReview: Record<string, unknown>[] }>(
      "g03-needs-review",
    );
    mockGql({
      khataLedger: [
        {
          ...needsReview[0],
          customer: { name: "Gupta" },
          amount: 50,
          needsReview: true,
          reviewReasons: ["LOW_CONFIDENCE", "MISSING_CONFIRMING_LINE"],
        },
      ],
    });
    renderPage(<KhataRoute />);
    expect(await screen.findByText("Low confidence")).toBeTruthy();
    expect(screen.getByText("No confirming line")).toBeTruthy();
    expect(
      (screen.getByRole("button", { name: "Confirm" }) as HTMLButtonElement)
        .disabled,
    ).toBe(true);
    expect(screen.getByRole("button", { name: "Dismiss" })).toBeTruthy();
  });

  it("seeks to the first cited second and stops at the last cited second", async () => {
    const { needsReview } = data<{ needsReview: { evidence: EvidenceSpan }[] }>(
      "g03-needs-review",
    );
    const evidence = needsReview[0].evidence;
    const audio = Object.assign(new EventTarget(), {
      src: "",
      currentTime: 0,
      play: vi.fn().mockResolvedValue(undefined),
      pause: vi.fn(),
      load: vi.fn(),
      removeAttribute: vi.fn(),
    });
    const Audio = vi.fn(function () {
      return audio;
    });
    vi.stubGlobal("Audio", Audio);
    try {
      renderPage(<EvidenceCard evidence={evidence} refresh={vi.fn()} />);
      expect(Audio).not.toHaveBeenCalled();
      fireEvent.click(screen.getByRole("button", { name: "Play audio" }));
      expect(audio.src).toBe(`${evidence.audioUrl}#t=0.4,3.1`);
      fireEvent(audio as unknown as HTMLElement, new Event("loadedmetadata"));
      expect(audio.currentTime).toBe(0.4);
      audio.currentTime = 3.09;
      fireEvent(audio as unknown as HTMLElement, new Event("timeupdate"));
      expect(audio.pause).not.toHaveBeenCalled();
      audio.currentTime = 3.1;
      fireEvent(audio as unknown as HTMLElement, new Event("timeupdate"));
      expect(audio.pause).toHaveBeenCalledTimes(1);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("loads and updates the customer book from public operations", async () => {
    const { customers } = data<Record<string, unknown>>("g05-customers");
    const calls = mockGql({
      customers,
      addCustomer:
        data<Record<string, unknown>>("g10-add-customer").addCustomer,
      addCustomerLabel: data<Record<string, unknown>>("g11-add-customer-label")
        .addCustomerLabel,
    });
    renderPage(<CustomersRoute />);
    expect(await screen.findByText("₹500")).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Name", { exact: true }), {
      target: { value: "শ্যাম" },
    });
    fireEvent.change(screen.getByLabelText("Label (optional)"), {
      target: { value: "Doodhwala" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add customer" }));
    await waitFor(() =>
      expect(calls).toContainEqual({
        field: "addCustomer",
        variables: { shopId: "shop-9", name: "শ্যাম", label: "Doodhwala" },
      }),
    );
    fireEvent.click(screen.getAllByRole("button", { name: "Add label" })[1]);
    fireEvent.change(screen.getByLabelText("Label", { exact: true }), {
      target: { value: "Gate 2" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(calls).toContainEqual({
        field: "addCustomerLabel",
        variables: { customerId: "cus-shyam-b4", label: "Gate 2" },
      }),
    );
  });

  it("shows the label and labeller for a redacted transcript", async () => {
    const { transcripts } = data<Record<string, unknown>>(
      "g04-transcript-lines",
    );
    mockGql({ transcripts });
    renderPage(<TranscriptsRoute />);
    const removed = await screen.findByText("[personal, removed]");
    expect(removed.closest("li")?.getAttribute("data-removed")).toBe("true");
    expect(screen.getByText(/L0004 · Personal · Decisions API/)).toBeTruthy();
    expect(
      screen.getByText("শ্যামবাবু বলেছে 300 টাকা দুদিন পর দেবে"),
    ).toBeTruthy();
  });

  it("renders the day × hour counts and labels the weekly estimates", async () => {
    const { heatmap } = data<Record<string, unknown>>("g06-heatmap");
    mockGql({ heatmap, report: { periodStart: "2026-11-30", payload: {} } });
    renderPage(<ReportsRoute />);
    expect(
      await screen.findByText("Top unmet demand · pepsodent (1)"),
    ).toBeTruthy();
    expect(screen.getByRole("columnheader", { name: "18:00" })).toBeTruthy();
    expect(screen.getAllByRole("rowheader")).toHaveLength(7);
    expect(screen.getAllByRole("cell")).toHaveLength(7 * 24);
    fireEvent.click(screen.getByRole("tab", { name: "Weekly" }));
    expect(screen.getByText("Estimated from conversations")).toBeTruthy();
  });

  it.each(UI_LANGUAGES.map(({ code }) => code))(
    "has P21 copy in %s",
    (lang) => {
      expect(Object.keys(pipelineCopy[lang])).toEqual(
        Object.keys(pipelineCopy["en-IN"]),
      );
      for (const [key, value] of Object.entries(pipelineCopy[lang]))
        expect(DICTS[lang][key]).toBe(value);
    },
  );
});
