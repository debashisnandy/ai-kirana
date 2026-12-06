/**
 * W7 tests (BUG-B3-8). Responsibility: pin login Field errors (as well
 * as the Notice) and shop persistence on successful login.
 * Must never: hit the network (the lib/client module is mocked).
 */
import {
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react-native";
import React from "react";
import Login from "../../app/login";
import { SessionProvider } from "../../src/features/auth/session";
import { api } from "../../src/lib/client";
import { LanguageProvider } from "../../src/lib/i18n";
import {
  asyncStorage,
  createShopStore,
  MemoryStorage,
} from "../../src/lib/storage";

jest.mock("expo-router", () => ({
  useRouter: () => ({ push: jest.fn(), replace: jest.fn() }),
}));

jest.mock("../../src/lib/client", () => ({
  api: {
    healthz: jest.fn(async () => ({
      status: "ok",
      mock: false,
      gemini: "live",
    })),
    login: jest.fn(),
    gql: jest.fn(),
    uploadChunk: jest.fn(async () => ({ ok: true, status: 201 })),
  },
  tokenStore: {
    getToken: async () => null,
    setToken: async () => undefined,
    clearToken: async () => undefined,
  },
}));

const loginMock = api.login as jest.Mock;

function wrap(node: React.ReactNode): React.JSX.Element {
  return (
    <LanguageProvider storage={new MemoryStorage()}>
      <SessionProvider>{node}</SessionProvider>
    </LanguageProvider>
  );
}

async function fillAndSubmit(): Promise<void> {
  await fireEvent.changeText(screen.getByTestId("login-email"), "a@b.c");
  await fireEvent.changeText(screen.getByTestId("login-password"), "pw");
  await fireEvent.press(screen.getByTestId("login-submit"));
}

// Protects: a failed login is a Field error too, not only a Notice (§8.1).
// Pre-fix Field error was hard-coded undefined, so the text appeared once.
describe("BUG-B3-8 login field error", () => {
  beforeEach(() => jest.clearAllMocks());

  it("failed login shows the error on the field as well as the Notice", async () => {
    loginMock.mockRejectedValue(new Error("Wrong email or password."));
    await render(wrap(<Login />));
    await fillAndSubmit();
    await waitFor(
      () =>
        expect(screen.getAllByText("Wrong email or password.")).toHaveLength(2),
      { timeout: 10000 },
    );
  }, 15000);

  it("empty email shows the required message on the email field", async () => {
    await render(wrap(<Login />));
    await fireEvent.press(screen.getByTestId("login-submit"));
    await waitFor(() =>
      expect(screen.getAllByText("Enter your email or phone.")).toHaveLength(2),
    );
    expect(loginMock).not.toHaveBeenCalled();
  });
});

// Protects: the logged-in shop survives a restart (BUG-B3-8).
// Pre-fix the shop lived in memory only and was never persisted.
describe("BUG-B3-8 shop persistence on login", () => {
  beforeEach(() => jest.clearAllMocks());

  it("successful login persists id, name, timezone and language", async () => {
    loginMock.mockResolvedValue({
      token: "tok-1",
      expiresAt: "2026-12-11T16:18:23Z",
      shop: {
        id: "shop-1",
        name: "Mondal Store",
        timezone: "Asia/Kolkata",
        preferredLanguage: "bn-IN",
      },
    });
    await render(wrap(<Login />));
    await fillAndSubmit();
    await waitFor(async () => {
      await expect(createShopStore(asyncStorage).loadShop()).resolves.toEqual({
        id: "shop-1",
        name: "Mondal Store",
        timezone: "Asia/Kolkata",
        preferredLanguage: "bn-IN",
      });
    });
  });
});
