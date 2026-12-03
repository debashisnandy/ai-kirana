import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { readShop } from "@/lib/session/stored-shop";
import { mockGql } from "@/testing/mock-gql";
import { useMutation } from "@tanstack/react-query";
import { renderPage, TEST_SHOP } from "@/testing/render-page";
import { LoginRoute } from "./login";

const open = () => {
  const view = renderPage(<LoginRoute />);
  localStorage.removeItem("vbk_token");
  return view;
};
const button = () =>
  screen.getByRole<HTMLButtonElement>("button", { name: /Login|Logging in/ });
const fill = (label: RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const WRONG = /Wrong email\/password/;

describe("LoginRoute", () => {
  it("sends what was typed and stores the session", async () => {
    const shop = { ...TEST_SHOP, id: "shop-2" };
    const calls = mockGql({ login: { token: "tok", shop } });
    open();
    fill(/Email/, "rina@store");
    fill(/Password/, "secret");
    fireEvent.click(button());
    await waitFor(() => expect(localStorage.getItem("vbk_token")).toBe("tok"));
    expect(calls).toEqual([
      {
        field: "login",
        variables: { email: "rina@store", password: "secret" },
      },
    ]);
    expect(readShop()).toEqual(shop);
  });
  it.each([
    ["wrong password", { login: new Error("invalid credentials") }],
    ["no token", { login: { token: "", shop: TEST_SHOP } }],
    ["null login", { login: null }],
    ["no data", { "*": null }],
  ])("refuses on %s", async (_, replies) => {
    mockGql(replies);
    open();
    fireEvent.click(button());
    await screen.findByText(WRONG);
    expect(localStorage.getItem("vbk_token")).toBeNull();
    expect(button().getAttribute("aria-busy")).toBeNull();
  });
  it("tells an unreachable server from a wrong password", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("down")));
    open();
    fireEvent.click(button());
    await screen.findByText(/Cannot reach the server/);
    expect(screen.queryByText(WRONG)).toBeNull();
  });
  it("sends one request for a double tap and shows that it is busy", async () => {
    let finish = (_: unknown) => {};
    const calls = mockGql({ login: () => new Promise((r) => (finish = r)) });
    open();
    fireEvent.click(button());
    fireEvent.click(button());
    // Busy, not disabled: the button keeps focus.
    await waitFor(() =>
      expect(button().getAttribute("aria-busy")).toBe("true"),
    );
    expect(button().textContent).toBe("Logging in…");
    expect(calls).toHaveLength(1);
    finish({ token: "tok", shop: TEST_SHOP });
    await waitFor(() => expect(localStorage.getItem("vbk_token")).toBe("tok"));
  });
  it("clears the last error when trying again", async () => {
    const replies: Record<string, unknown> = { login: new Error("no") };
    mockGql(replies);
    open();
    fireEvent.click(button());
    await screen.findByText(WRONG);
    replies.login = () => new Promise(() => {});
    fireEvent.click(button());
    await waitFor(() => expect(screen.queryByText(WRONG)).toBeNull());
  });
  it("doesn't reload the page", () => {
    mockGql({ login: null });
    open();
    const form = button().closest("form");
    expect(form && fireEvent.submit(form)).toBe(false);
  });
  it("isn't held up by some other request", async () => {
    const calls = mockGql({ login: { token: "tok", shop: TEST_SHOP } });
    function Other() {
      const { mutate } = useMutation({
        mutationFn: () => new Promise(() => {}),
      });
      return (
        <button type="button" onClick={() => mutate()}>
          Other
        </button>
      );
    }
    renderPage(
      <>
        <LoginRoute />
        <Other />
      </>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Other" }));
    fireEvent.click(screen.getByRole("button", { name: "Login" }));
    await waitFor(() => expect(calls).toHaveLength(1));
  });
  it("asks for blank fields in the app's own words, and sends nothing", async () => {
    const calls = mockGql({});
    renderPage(<LoginRoute />);
    fireEvent.change(screen.getByLabelText("Password"), {
      target: { value: "" },
    });
    fireEvent.click(button());
    expect(screen.getByText("Enter your password.")).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByLabelText("Password"));
    expect(calls).toHaveLength(0);
  });
});
