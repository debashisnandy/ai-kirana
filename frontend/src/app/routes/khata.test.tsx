import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { mockGql } from "@/testing/mock-gql";
import { renderPage } from "@/testing/render-page";
import { KhataRoute } from "./khata";

const row = (id: string, name: string, needsReview = false) => ({
  id,
  amount: 640,
  type: "CREDIT",
  excerpt: `said by ${name}`,
  confidence: 0.92,
  needsReview,
  confirmed: !needsReview,
  customer: { name },
  items: [{ name: "Rice", quantity: "2 kg" }],
});
const replies = {
  khataLedger: [row("a", "Asha"), row("b", "Bela", true)],
  markKhataPaid: {},
  confirmExtraction: true,
  dismissExtraction: true,
};
const card = async (name: string) =>
  (await screen.findByText(`“said by ${name}”`)).parentElement ?? document.body;

describe("KhataRoute", () => {
  it.each([
    ["Asha", /Mark Paid/, "markKhataPaid", { khataEntryId: "a", amount: null }],
    ["Bela", /Confirm/, "confirmExtraction", { id: "b", kind: "KHATA" }],
    ["Bela", /Dismiss/, "dismissExtraction", { id: "b", kind: "KHATA" }],
  ])("%s: %s calls %s", async (name, button, field, variables) => {
    const calls = mockGql(replies);
    renderPage(<KhataRoute />);
    fireEvent.click(
      within(await card(name)).getByRole("button", { name: button }),
    );
    await waitFor(() => expect(calls.at(-1)).toEqual({ field, variables }));
  });
  it("offers Mark Paid or a review, never both", async () => {
    mockGql(replies);
    renderPage(<KhataRoute />);
    expect(within(await card("Asha")).getAllByRole("button")).toHaveLength(1);
    expect(within(await card("Bela")).getAllByRole("button")).toHaveLength(2);
  });
  it("shows the entry and the customer's dues", async () => {
    mockGql(replies);
    renderPage(<KhataRoute />);
    const text = (await card("Asha")).textContent;
    expect(text).toContain("Rice 2 kg");
    expect(text).toContain("₹640");
    expect(text).toContain("92% sure");
    expect(screen.getByText(/₹640 due/)).toBeTruthy();
  });
  it("says why loading failed, and that the rows are demo data", async () => {
    mockGql({ khataLedger: new Error("boom") });
    renderPage(<KhataRoute />);
    const note = await screen.findByText(/Could not load live khata: boom/);
    expect(note.textContent).toContain("Showing demo data");
  });
});
