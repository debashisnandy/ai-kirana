import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { mockGql } from "@/testing/mock-gql";
import { renderPage } from "@/testing/render-page";
import { KhataRoute } from "./khata";

const row = (id: string, name: string, more: object = {}) => ({
  id,
  amount: 640,
  type: "CREDIT",
  excerpt: `said by ${name}`,
  confidence: 0.92,
  needsReview: false,
  confirmed: true,
  createdAt: "2026-11-30T09:12:00Z",
  customer: { name },
  items: [{ name: "Rice", quantity: "2 kg" }],
  ...more,
});
const unsure = { needsReview: true, confirmed: false, confidence: 0.42 };
const never = () => new Promise(() => {});
const replies = () => ({
  khataLedger: [row("a", "Asha"), row("b", "Bela", unsure)],
  markKhataPaid: {},
  confirmExtraction: true,
  dismissExtraction: true,
});
/** The ledger line holding this customer's spoken words. */
const line = async (name: string) =>
  (await screen.findByText(`said by ${name}`)).closest("li") as HTMLElement;
const dialog = () => document.querySelector("dialog") as HTMLElement;
const isOpen = () => dialog()?.hasAttribute("open");

describe("KhataRoute", () => {
  it("shows each entry with its spoken words, how sure, and the customer's dues", async () => {
    mockGql(replies());
    renderPage(<KhataRoute />);
    const text = (await line("Asha")).textContent;
    expect(text).toContain("Rice 2 kg");
    expect(text).toContain("₹640");
    expect(text).toContain("92% sure");
    expect(text).toContain("30/11"); // the day, in the ledger margin
    const dues = screen.getByRole("heading", { name: "Who owes what" })
      .parentElement as HTMLElement;
    expect(within(dues).getByText("Asha")).toBeTruthy();
    expect(dues.textContent).toContain("₹640 due");
    // An unconfirmed entry never counts in dues.
    expect(within(dues).queryByText("Bela")).toBeNull();
  });

  it("puts unsure entries in their own queue, with Confirm and Dismiss", async () => {
    mockGql(replies());
    renderPage(<KhataRoute />);
    const queue = (
      await screen.findByRole("heading", { name: /Needs your check/ })
    ).closest("section") as HTMLElement;
    expect(within(queue).getByText("said by Bela")).toBeTruthy();
    expect(within(queue).queryByText("said by Asha")).toBeNull();
    const bela = await line("Bela");
    expect(
      within(bela)
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["Confirm", "Dismiss"]);
    expect(within(await line("Asha")).getAllByRole("button")).toHaveLength(1);
  });

  it("confirms an unsure entry straight away", async () => {
    const calls = mockGql(replies());
    renderPage(<KhataRoute />);
    fireEvent.click(
      within(await line("Bela")).getByRole("button", { name: /Confirm/ }),
    );
    await waitFor(() =>
      expect(calls.at(-1)).toEqual({
        field: "confirmExtraction",
        variables: { id: "b", kind: "KHATA" },
      }),
    );
    expect(isOpen()).toBeFalsy();
  });

  it("asks before Mark Paid, sends nothing on Cancel, then stamps PAID once the server agrees", async () => {
    const calls = mockGql(replies());
    renderPage(<KhataRoute />);
    fireEvent.click(
      within(await line("Asha")).getByRole("button", { name: "Mark Paid" }),
    );
    expect(isOpen()).toBe(true);
    expect(dialog().textContent).toContain("Asha paid ₹640");
    fireEvent.click(within(dialog()).getByRole("button", { name: "Cancel" }));
    expect(isOpen()).toBe(false);
    expect(calls.map((c) => c.field)).toEqual(["khataLedger"]);

    fireEvent.click(
      within(await line("Asha")).getByRole("button", { name: "Mark Paid" }),
    );
    fireEvent.click(
      within(dialog()).getByRole("button", { name: "Mark Paid" }),
    );
    await waitFor(() =>
      expect(calls.at(-1)).toEqual({
        field: "markKhataPaid",
        variables: { khataEntryId: "a", amount: null },
      }),
    );
    await waitFor(() => expect(isOpen()).toBe(false));
    const asha = await line("Asha");
    await waitFor(() => expect(asha.textContent).toContain("Paid"));
    expect(
      within(asha).queryByRole("button", { name: "Mark Paid" }),
    ).toBeNull();
    // Motion #1: the stamp lands only because it was earned just now.
    expect(within(asha).getByText(/Paid/).closest("[data-enter]")).toBeTruthy();
    // Dues follow the payment (§6.4).
    expect(screen.getByText("Settled")).toBeTruthy();
  });

  it("shows a quiet PAID stamp for entries already paid at load", async () => {
    mockGql({ khataLedger: [row("a", "Asha", { paidAmount: 640 })] });
    renderPage(<KhataRoute />);
    const asha = await line("Asha");
    expect(asha.textContent).toContain("Paid");
    expect(asha.querySelector("[data-enter]")).toBeNull();
    expect(within(asha).queryByRole("button")).toBeNull();
  });

  it("keeps the row and says why when Mark Paid fails", async () => {
    mockGql({ ...replies(), markKhataPaid: new Error("down") });
    renderPage(<KhataRoute />);
    fireEvent.click(
      within(await line("Asha")).getByRole("button", { name: "Mark Paid" }),
    );
    fireEvent.click(
      within(dialog()).getByRole("button", { name: "Mark Paid" }),
    );
    await waitFor(() => expect(isOpen()).toBe(false));
    expect((await screen.findByRole("alert")).textContent).toContain(
      "Mark Paid failed: down",
    );
    expect(
      within(await line("Asha")).getByRole("button", { name: "Mark Paid" }),
    ).toBeTruthy();
  });

  it("asks before Dismiss, then the row leaves after the dialog closes", async () => {
    const calls = mockGql(replies());
    renderPage(<KhataRoute />);
    fireEvent.click(
      within(await line("Bela")).getByRole("button", { name: "Dismiss" }),
    );
    expect(dialog().textContent).toContain("A dismissed entry never counts");
    fireEvent.click(within(dialog()).getByRole("button", { name: "Dismiss" }));
    await waitFor(() =>
      expect(calls.at(-1)).toEqual({
        field: "dismissExtraction",
        variables: { id: "b", kind: "KHATA" },
      }),
    );
    await waitFor(() => expect(screen.queryByText("said by Bela")).toBeNull());
    expect(isOpen()).toBe(false);
    // The queue goes once it is empty.
    expect(
      screen.queryByRole("heading", { name: /Needs your check/ }),
    ).toBeNull();
  });

  it("shows a skeleton, never demo rows, while loading", () => {
    mockGql({ khataLedger: never });
    renderPage(<KhataRoute />);
    expect(
      screen.getByRole("status", { name: "Loading the khata book" }),
    ).toBeTruthy();
    expect(screen.queryByText(/Ramesh-da/)).toBeNull();
  });

  it("shows an empty ledger as empty", async () => {
    mockGql({ khataLedger: [] });
    renderPage(<KhataRoute />);
    expect(await screen.findByText(/No khata entries yet/)).toBeTruthy();
    expect(screen.getByText("No one owes anything right now.")).toBeTruthy();
    expect(screen.queryByText(/Ramesh-da/)).toBeNull();
  });

  it("says why loading failed, and that the rows are demo data", async () => {
    mockGql({ khataLedger: new Error("boom") });
    renderPage(<KhataRoute />);
    const note = await screen.findByText(/Could not load live khata: boom/);
    expect(note.textContent).toContain("Showing demo data");
    expect(screen.getAllByText(/Ramesh-da/).length).toBeGreaterThan(0);
  });

  describe("keyboard focus after an action (WCAG 2.4.3)", () => {
    const rows = () => ({
      khataLedger: [
        row("a", "Asha"),
        row("b", "Bela", unsure),
        row("c", "Chitra", unsure),
      ],
      markKhataPaid: {},
      confirmExtraction: true,
      dismissExtraction: true,
    });
    it("Mark Paid leaves focus on that row, now stamped", async () => {
      mockGql(rows());
      renderPage(<KhataRoute />);
      fireEvent.click(
        within(await line("Asha")).getByRole("button", { name: "Mark Paid" }),
      );
      fireEvent.click(
        within(dialog()).getByRole("button", { name: "Mark Paid" }),
      );
      await waitFor(() =>
        expect(document.activeElement).toBe(
          document.getElementById("khata-row-a"),
        ),
      );
    });
    it("Dismiss moves focus to the next entry in the queue", async () => {
      mockGql(rows());
      renderPage(<KhataRoute />);
      fireEvent.click(
        within(await line("Bela")).getByRole("button", { name: "Dismiss" }),
      );
      fireEvent.click(
        within(dialog()).getByRole("button", { name: "Dismiss" }),
      );
      await waitFor(() =>
        expect(document.activeElement).toBe(
          document.getElementById("khata-row-c"),
        ),
      );
    });
    it("confirming the last unsure entry follows it to All entries", async () => {
      mockGql({
        ...rows(),
        khataLedger: [row("a", "Asha"), row("b", "Bela", unsure)],
      });
      renderPage(<KhataRoute />);
      fireEvent.click(
        within(await line("Bela")).getByRole("button", { name: /Confirm/ }),
      );
      await waitFor(() =>
        expect(document.activeElement).toBe(
          document.getElementById("khata-row-b"),
        ),
      );
    });
    it("a failed Confirm gives focus back to its row", async () => {
      mockGql({ ...rows(), confirmExtraction: new Error("down") });
      renderPage(<KhataRoute />);
      fireEvent.click(
        within(await line("Bela")).getByRole("button", { name: /Confirm/ }),
      );
      await waitFor(() =>
        expect(document.activeElement).toBe(
          document.getElementById("khata-row-b"),
        ),
      );
    });
    it("names each action button with its customer", async () => {
      mockGql(rows());
      renderPage(<KhataRoute />);
      const button = within(await line("Asha")).getByRole("button", {
        name: "Mark Paid",
      });
      const who = document.getElementById(
        button.getAttribute("aria-describedby") ?? "",
      );
      expect(who?.textContent).toBe("Asha");
    });
  });

  it("a double click on Confirm sends one request, and the button waits", async () => {
    const calls = mockGql({ ...replies(), confirmExtraction: never });
    renderPage(<KhataRoute />);
    const button = within(await line("Bela")).getByRole("button", {
      name: /Confirm/,
    });
    fireEvent.click(button);
    fireEvent.click(button);
    await waitFor(() => expect(button.getAttribute("aria-busy")).toBe("true"));
    expect(calls.filter((c) => c.field === "confirmExtraction")).toHaveLength(
      1,
    );
  });

  it("keeps the dialog open while its request is on its way", async () => {
    mockGql({ ...replies(), markKhataPaid: never });
    renderPage(<KhataRoute />);
    fireEvent.click(
      within(await line("Asha")).getByRole("button", { name: "Mark Paid" }),
    );
    fireEvent.click(
      within(dialog()).getByRole("button", { name: "Mark Paid" }),
    );
    await waitFor(() =>
      expect(
        within(dialog())
          .getByRole("button", { name: "Cancel" })
          .hasAttribute("disabled"),
      ).toBe(true),
    );
    fireEvent(dialog(), new Event("cancel", { cancelable: true })); // Escape
    fireEvent.click(within(dialog()).getByRole("button", { name: "Close" }));
    expect(isOpen()).toBe(true);
  });

  it("offers no actions on demo rows", async () => {
    mockGql({ khataLedger: new Error("boom") });
    renderPage(<KhataRoute />);
    await screen.findByText(/Could not load live khata: boom/);
    expect(
      screen.queryAllByRole("button", { name: /Mark Paid|Confirm|Dismiss/ }),
    ).toHaveLength(0);
  });
});
