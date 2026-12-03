import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Ledger } from "./ledger";
describe("Ledger", () => {
  it("renders rows and names them for view transitions", () => {
    render(
      <Ledger label="Entries">
        <Ledger.Row entryId="42">₹640 due</Ledger.Row>
      </Ledger>,
    );
    const rowEl = screen.getByText("₹640 due").closest("li") as HTMLElement;
    expect(rowEl.style.getPropertyValue("view-transition-name")).toBe("row-42");
    expect(rowEl.style.getPropertyValue("view-transition-class")).toBe("row");
  });
  it("is a named list whose head row is hidden from screen readers", () => {
    render(
      <Ledger label="Entries">
        <Ledger.Head margin="Time">Customer</Ledger.Head>
        <Ledger.Row entryId="1" margin="2:42">
          Ramesh-da
        </Ledger.Row>
      </Ledger>,
    );
    const list = screen.getByRole("list", { name: "Entries" });
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    expect(list.textContent).toContain("2:42");
    expect(
      screen.getByText("Customer").closest("li")?.getAttribute("aria-hidden"),
    ).toBe("true");
  });
});
