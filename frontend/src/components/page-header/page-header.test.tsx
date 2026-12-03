import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PageHeader } from "./page-header";

describe("PageHeader", () => {
  it("gives the page its one h1, an optional sub line and an aside", () => {
    const { rerender } = render(<PageHeader title="Dashboard" />);
    expect(
      screen.getByRole("heading", { level: 1, name: "Dashboard" }),
    ).toBeTruthy();
    expect(document.querySelector("p")).toBeNull();
    rerender(
      <PageHeader title="Dashboard" sub="Today at a glance">
        <span>Stamp</span>
      </PageHeader>,
    );
    expect(screen.getByText("Today at a glance")).toBeTruthy();
    expect(screen.getByText("Stamp")).toBeTruthy();
  });
});
