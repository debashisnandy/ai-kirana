/**
 * W7 tests (BUG-B3-6). Responsibility: pin KhataLine quantity-0 display
 * and non-numeric confidence handling.
 * Must never: hit the network.
 */
import { render, screen } from "@testing-library/react-native";
import React from "react";
import { KhataLine, type KhataEntry } from "./KhataLine";

function entry(over: Partial<KhataEntry>): KhataEntry {
  return {
    id: "e1",
    customer: { id: "c1", name: "Suresh" },
    type: "CREDIT",
    amount: 100,
    confidence: 0.9,
    ...over,
  };
}

// Protects: quantity 0 is real data and stays visible (BUG-B3-6).
// Pre-fix `i.quantity ? ...` dropped it, so "Rice 0" never rendered.
describe("BUG-B3-6 KhataLine quantity", () => {
  it("quantity 0 is still shown next to the item name", async () => {
    await render(
      <KhataLine entry={entry({ items: [{ name: "Rice", quantity: 0 }] })} />,
    );
    expect(screen.getByText("Rice 0")).toBeTruthy();
  });

  it("a missing quantity still shows just the item name", async () => {
    await render(<KhataLine entry={entry({ items: [{ name: "Rice" }] })} />);
    expect(screen.getByText("Rice")).toBeTruthy();
  });
});

// Protects: corrupt confidence reads as Needs Review, never clean (BUG-B3-6).
// Pre-fix needsReview(NaN) was false, so the sticker showed "0% sure" only.
describe("BUG-B3-6 KhataLine confidence", () => {
  it("NaN confidence shows 0% with the Needs Review sticker", async () => {
    await render(<KhataLine entry={entry({ confidence: Number.NaN })} />);
    expect(screen.getByText(/0% sure/)).toBeTruthy();
    expect(screen.getByText(/Needs Review/)).toBeTruthy();
  });

  it("non-numeric confidence is treated as 0 and needs review", async () => {
    await render(
      <KhataLine
        entry={entry({
          confidence: "high" as unknown as number,
        })}
      />,
    );
    expect(screen.getByText(/0% sure/)).toBeTruthy();
    expect(screen.getByText(/Needs Review/)).toBeTruthy();
  });

  it("a high numeric confidence does not need review", async () => {
    await render(<KhataLine entry={entry({ confidence: 0.9 })} />);
    expect(screen.getByText(/90% sure/)).toBeTruthy();
    expect(screen.queryByText(/Needs Review/)).toBeNull();
  });
});
