import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { LanguageProvider } from "@/lib/i18n";
import { NotFoundRoute } from "./not-found";

describe("NotFoundRoute", () => {
  it("shows a clear message with links to Home and Dashboard", () => {
    render(
      <LanguageProvider>
        <NotFoundRoute />
      </LanguageProvider>,
    );
    expect(
      screen.getByRole("heading", {
        level: 1,
        name: "This page does not exist",
      }),
    ).toBeTruthy();
    expect(
      screen.getByRole("link", { name: "Home" }).getAttribute("href"),
    ).toBe("/");
    expect(
      screen.getByRole("link", { name: "Dashboard" }).getAttribute("href"),
    ).toBe("/dashboard");
  });
});
