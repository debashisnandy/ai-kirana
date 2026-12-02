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
    const rowEl = screen.getByText("₹640 due");
    expect(rowEl.style.getPropertyValue("view-transition-name")).toBe("row-42");
  });
});
