import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { IdentityError } from "@/lib/identity/identity";
import { readShop } from "@/lib/session/stored-shop";
import {
  failingIdentity,
  fakeIdentity,
  setTestIdentity,
} from "@/testing/fake-identity";
import { gqlError, mockGql } from "@/testing/mock-gql";
import { TEST_SHOP } from "@/testing/render-page";
import { TestProvider } from "@/testing/test-provider";
import { AuthRoute } from "./auth";

const NEW_SHOP = {
  id: "shop-84ca420b4596",
  name: "Das Store",
  ownerName: "Asha Das",
  preferredLanguage: "bn-IN",
  timezone: "Asia/Kolkata",
};
const SIGNED_IN = {
  status: "SIGNED_IN",
  email: "rina@example.test",
  displayName: "Rina Das",
  auth: { token: "tok-9", shop: TEST_SHOP },
};
const NEEDS_REGISTRATION = {
  status: "NEEDS_REGISTRATION",
  email: "asha@example.test",
  displayName: "Asha Das",
  auth: null,
};

beforeEach(() => {
  window.history.replaceState(null, "", "/auth");
});

/** The signed-out page, with `identity` as Google sign-in. */
function open(identity = fakeIdentity()) {
  setTestIdentity(identity);
  render(<AuthRoute />, { wrapper: TestProvider });
  return identity;
}
const google = () =>
  screen.getByRole<HTMLButtonElement>("button", {
    name: /Continue with Google/,
  });
const emailSignIn = () =>
  screen.getByRole<HTMLButtonElement>("button", { name: "Sign in with email" });
const fill = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
async function toRegister(
  calls = mockGql({ signInWithGoogle: NEEDS_REGISTRATION }),
) {
  const identity = open();
  fireEvent.click(google());
  await screen.findByRole("heading", { name: "Set up your shop" });
  return { identity, calls };
}
const create = () =>
  fireEvent.click(screen.getByRole("button", { name: "Create my shop" }));

describe("AuthRoute: Continue with Google", () => {
  it("offers Google beside empty email and password fields", () => {
    mockGql({});
    open();
    expect(google()).toBeTruthy();
    const email = screen.getByLabelText<HTMLInputElement>("Email");
    const password = screen.getByLabelText<HTMLInputElement>("Password");
    expect(email.value).toBe("");
    expect(password.value).toBe("");
    expect(email.autocomplete).toBe("username");
    expect(password.autocomplete).toBe("current-password");
    expect(password.type).toBe("password");
    expect(document.body.textContent).not.toMatch(
      /demo1234|owner@mondal|Mondal Store/,
    );
  });
  it("sends Google's token to signInWithGoogle, stores the session and navigates to next", async () => {
    window.history.replaceState(null, "", "/auth?next=%2Fdashboard%2Fkhata");
    const calls = mockGql({ signInWithGoogle: SIGNED_IN });
    const identity = open(fakeIdentity("id-tok-A"));
    fireEvent.click(google());
    await waitFor(() =>
      expect(localStorage.getItem("vbk_token")).toBe("tok-9"),
    );
    await waitFor(() =>
      expect(window.location.pathname).toBe("/dashboard/khata"),
    );
    expect(identity.signIn).toHaveBeenCalledTimes(1);
    expect(calls).toEqual([
      { field: "signInWithGoogle", variables: { idToken: "id-tok-A" } },
    ]);
    expect(readShop()).toEqual(TEST_SHOP);
  });
  it("sends one request for a double tap and shows that it is busy", async () => {
    let finish = (_: unknown) => {};
    const calls = mockGql({
      signInWithGoogle: () => new Promise((r) => (finish = r)),
    });
    const identity = open();
    fireEvent.click(google());
    fireEvent.click(google());
    await waitFor(() =>
      expect(google().getAttribute("aria-busy")).toBe("true"),
    );
    expect(identity.signIn).toHaveBeenCalledTimes(1);
    expect(calls).toHaveLength(1);
    finish(SIGNED_IN);
    await waitFor(() =>
      expect(localStorage.getItem("vbk_token")).toBe("tok-9"),
    );
  });
  it("shows nothing when the owner closes the Google window", async () => {
    const calls = mockGql({});
    const identity = open(failingIdentity("CANCELLED"));
    fireEvent.click(google());
    await waitFor(() => expect(identity.signIn).toHaveBeenCalled());
    await waitFor(() => expect(google().getAttribute("aria-busy")).toBeNull());
    expect(screen.queryByRole("alert")).toBeNull();
    expect(document.body.textContent).not.toMatch(/failed|blocked|not/i);
    expect(calls).toEqual([]);
  });
  it.each([
    ["POPUP_BLOCKED", /blocked the Google window/],
    ["NOT_CONFIGURED", /not set up for this site/],
    ["NETWORK", /Cannot reach the server/],
    ["FAILED", /Sign-in failed/],
  ] as const)("explains %s from Google", async (code, text) => {
    mockGql({});
    open(failingIdentity(code));
    fireEvent.click(google());
    await screen.findByText(text);
  });
  it.each([
    [
      "refused token",
      gqlError("invalid ID token", "UNAUTHENTICATED"),
      /not accepted/,
    ],
    ["server error", gqlError("boom", "INTERNAL"), /Sign-in failed/],
    [
      "no token",
      { ...SIGNED_IN, auth: { token: "", shop: TEST_SHOP } },
      /not accepted/,
    ],
    ["null reply", null, /not accepted/],
  ])(
    "refuses on %s, stores nothing and ends the Google session",
    async (_, reply, text) => {
      mockGql({ signInWithGoogle: reply });
      const identity = open();
      fireEvent.click(google());
      await screen.findByText(text);
      expect(localStorage.getItem("vbk_token")).toBeNull();
      expect(identity.signOut).toHaveBeenCalled();
    },
  );
  it("tells an unreachable server from a refused sign-in", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("down")));
    open();
    fireEvent.click(google());
    await screen.findByText(/Cannot reach the server/);
    expect(screen.queryByText(/not accepted/)).toBeNull();
  });
});

describe("AuthRoute: Sign in with email", () => {
  const email = "judge@example.test";
  const password = " fixture-password ";
  function submit() {
    fill("Email", email);
    fill("Password", password);
    fireEvent.click(emailSignIn());
  }

  it("lets users check an entered password without submitting", () => {
    const identity = open();
    fill("Password", password);
    const input = screen.getByLabelText<HTMLInputElement>("Password");
    const toggle = screen.getByRole("button", { name: "Show password" });
    fireEvent.click(toggle);
    expect(input.type).toBe("text");
    expect(input.value).toBe(password);
    expect(toggle.getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(toggle);
    expect(input.type).toBe("password");
    expect(identity.signInWithPassword).not.toHaveBeenCalled();
  });

  it("sends only the Identity Platform token to the API and stores the session", async () => {
    const calls = mockGql({
      signInWithPassword: { token: "judge-session-token", shop: TEST_SHOP },
    });
    const identity = open(fakeIdentity("password-id-token"));
    submit();
    await waitFor(() =>
      expect(localStorage.getItem("vbk_token")).toBe("judge-session-token"),
    );
    await waitFor(() => expect(window.location.pathname).toBe("/dashboard"));
    expect(identity.signInWithPassword).toHaveBeenCalledExactlyOnceWith(
      email,
      password,
    );
    expect(calls).toEqual([
      {
        field: "signInWithPassword",
        variables: { idToken: "password-id-token" },
      },
    ]);
    expect(readShop()).toEqual(TEST_SHOP);
  });

  it("does not start a competing Google or password sign-in while pending", async () => {
    let finish = (_: unknown) => {};
    const calls = mockGql({
      signInWithPassword: () => new Promise((r) => (finish = r)),
    });
    const identity = open();
    submit();
    fireEvent.click(google());
    fireEvent.click(emailSignIn());
    expect(identity.signIn).not.toHaveBeenCalled();
    expect(identity.signInWithPassword).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(calls).toHaveLength(1));
    finish({ token: "judge-session-token", shop: TEST_SHOP });
    await waitFor(() =>
      expect(localStorage.getItem("vbk_token")).toBe("judge-session-token"),
    );
  });

  it("shows one message for invalid credentials and makes no API call", async () => {
    const calls = mockGql({});
    const identity = open();
    identity.signInWithPassword.mockRejectedValue(
      new IdentityError("INVALID_CREDENTIALS"),
    );
    submit();
    expect((await screen.findByRole("alert")).textContent).toMatch(
      /check your email and password/i,
    );
    expect(calls).toEqual([]);
    expect(localStorage.getItem("vbk_token")).toBeNull();
  });

  it.each([
    ["access denied", gqlError("refused", "UNAUTHENTICATED")],
    ["no shop", { token: "token-without-shop" }],
  ])(
    "rejects %s, clears Firebase and never offers shop registration",
    async (_, reply) => {
      mockGql({ signInWithPassword: reply });
      const identity = open();
      submit();
      expect((await screen.findByRole("alert")).textContent).toMatch(
        /account could not sign in/i,
      );
      expect(identity.signOut).toHaveBeenCalledTimes(1);
      expect(localStorage.getItem("vbk_token")).toBeNull();
      expect(
        screen.queryByRole("heading", { name: "Set up your shop" }),
      ).toBeNull();
    },
  );
});

describe("AuthRoute: Set up your shop", () => {
  it("asks a new Google account for its shop, owner name prefilled, nothing stored", async () => {
    await toRegister();
    expect(screen.getByText(/asha@example\.test/)).toBeTruthy();
    expect(screen.getByLabelText<HTMLInputElement>("Owner Name").value).toBe(
      "Asha Das",
    );
    expect(screen.getByLabelText<HTMLInputElement>("Shop Name").value).toBe("");
    expect(screen.getByLabelText<HTMLInputElement>("Timezone").value).toBe(
      "Asia/Kolkata",
    );
    const langs = [
      ...screen.getByLabelText<HTMLSelectElement>("Preferred Language").options,
    ].map((o) => o.value);
    expect(langs).toEqual(["bn-IN", "hi-IN", "en-IN"]);
    expect(localStorage.getItem("vbk_token")).toBeNull();
  });
  it("sends registerShop with trimmed values and opens the new shop", async () => {
    const calls = mockGql({
      signInWithGoogle: NEEDS_REGISTRATION,
      registerShop: { token: "tok-new", shop: NEW_SHOP },
    });
    await toRegister(calls);
    fill("Shop Name", "  Das Store  ");
    fill("Owner Name", " Asha Das ");
    fireEvent.change(screen.getByLabelText("Preferred Language"), {
      target: { value: "bn-IN" },
    });
    fill("Timezone", " Asia/Kolkata ");
    create();
    await waitFor(() =>
      expect(localStorage.getItem("vbk_token")).toBe("tok-new"),
    );
    await waitFor(() => expect(window.location.pathname).toBe("/dashboard"));
    expect(calls[1]).toEqual({
      field: "registerShop",
      variables: {
        idToken: "google-id-token-1",
        input: {
          shopName: "Das Store",
          ownerName: "Asha Das",
          preferredLanguage: "bn-IN",
          timezone: "Asia/Kolkata",
        },
      },
    });
    expect(readShop()).toEqual(NEW_SHOP);
    expect(localStorage.getItem("vbk_lang")).toBe("bn-IN");
  });
  it.each([
    ["an empty shop name", "Shop Name", "   ", "Fill this in."],
    ["an empty owner name", "Owner Name", "", "Fill this in."],
    [
      "a long shop name",
      "Shop Name",
      "ক".repeat(81),
      "Use at most 80 characters.",
    ],
    [
      "an unknown timezone",
      "Timezone",
      "Mars/Olympus",
      /does not know this time zone/,
    ],
  ])("shows %s and sends nothing", async (_, label, value, message) => {
    const { calls } = await toRegister();
    fill("Shop Name", "Das Store");
    fill(label, value);
    create();
    expect(screen.getByText(message)).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByLabelText(label));
    expect(calls.map((c) => c.field)).toEqual(["signInWithGoogle"]);
  });
  it("accepts 80 characters (counted as letters, like the server)", async () => {
    const calls = mockGql({
      signInWithGoogle: NEEDS_REGISTRATION,
      registerShop: () => new Promise(() => {}),
    });
    await toRegister(calls);
    fill("Shop Name", "ক".repeat(80));
    create();
    await waitFor(() => expect(calls).toHaveLength(2));
  });
  it.each([
    [
      "BAD_USER_INPUT",
      gqlError("shopName: required", "BAD_USER_INPUT"),
      /Check the shop details\. shopName: required/,
    ],
    [
      "UNAUTHENTICATED",
      gqlError("invalid ID token", "UNAUTHENTICATED"),
      /sign-in has expired/,
    ],
    [
      "INTERNAL",
      gqlError("disk full", "INTERNAL"),
      /The shop was NOT created\. disk full/,
    ],
  ])(
    "shows a %s error from registerShop and keeps the form",
    async (_, reply, text) => {
      const calls = mockGql({
        signInWithGoogle: NEEDS_REGISTRATION,
        registerShop: reply,
      });
      await toRegister(calls);
      fill("Shop Name", "Das Store");
      create();
      await screen.findByText(text);
      expect(localStorage.getItem("vbk_token")).toBeNull();
      expect(screen.getByLabelText<HTMLInputElement>("Shop Name").value).toBe(
        "Das Store",
      );
    },
  );
  it("goes back to Google sign-in and ends that Google session", async () => {
    const { identity } = await toRegister();
    fireEvent.click(
      screen.getByRole("button", { name: "Use another Google account" }),
    );
    expect(google()).toBeTruthy();
    expect(identity.signOut).toHaveBeenCalledTimes(1);
  });
  it("is translated (Bengali)", async () => {
    localStorage.setItem("vbk_lang", "bn-IN");
    mockGql({ signInWithGoogle: NEEDS_REGISTRATION });
    open();
    fireEvent.click(
      screen.getByRole("button", { name: "Google দিয়ে চালিয়ে যান" }),
    );
    await screen.findByRole("heading", { name: "আপনার দোকান তৈরি করুন" });
  });
});
