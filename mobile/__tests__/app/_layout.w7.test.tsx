/**
 * W7 tests (BUG-B1-3, BUG-B3-8 restore, §5.3 healthz re-check).
 * Responsibility: pin that a font failure still renders the app with
 * the splash hidden and the error logged, that the saved shop is
 * restored while the token is valid, and that returning to the
 * foreground invalidates the healthz query.
 * Must never: hit the network (client, fonts and router are mocked).
 */
import type { QueryClient } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react-native";
import { useFonts } from "expo-font";
import * as SplashScreen from "expo-splash-screen";
import React from "react";
import { AppState } from "react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";
import RootLayout from "../../app/_layout";
import { tokenStore } from "../../src/lib/client";
import { asyncStorage, createShopStore } from "../../src/lib/storage";

const { setShopMock } = jest.requireMock("../../src/features/auth/session") as {
  setShopMock: jest.Mock;
};

let mockCapturedClient: QueryClient | null = null;
let appStateHandler: ((state: string) => void) | null = null;

jest.mock("@tanstack/react-query", () => {
  const actual = jest.requireActual("@tanstack/react-query");
  const ReactActual = jest.requireActual("react");
  return {
    ...actual,
    QueryClientProvider: (props: {
      client: QueryClient;
      children: React.ReactNode;
    }) => {
      mockCapturedClient = props.client;
      return ReactActual.createElement(
        actual.QueryClientProvider,
        props,
        props.children,
      );
    },
  };
});

jest.mock("expo-font", () => ({ useFonts: jest.fn() }));

jest.mock("expo-splash-screen", () => ({
  preventAutoHideAsync: jest.fn(async () => undefined),
  hideAsync: jest.fn(async () => undefined),
}));

jest.mock("expo-router", () => {
  const ReactActual = jest.requireActual("react");
  const { View } = jest.requireActual("react-native");
  return {
    useRouter: () => ({ replace: jest.fn(), push: jest.fn() }),
    usePathname: () => "/login",
    Stack: (props: Record<string, unknown>) =>
      ReactActual.createElement(View, { ...props, testID: "app-stack" }),
  };
});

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
    getToken: jest.fn(async () => null),
    setToken: jest.fn(async () => undefined),
    clearToken: jest.fn(async () => undefined),
  },
}));

jest.mock("../../src/features/auth/session", () => {
  const ReactActual = jest.requireActual("react");
  const setShop = jest.fn();
  return {
    __esModule: true,
    setShopMock: setShop,
    SessionProvider: ({ children }: { children: React.ReactNode }) =>
      ReactActual.createElement(ReactActual.Fragment, null, children),
    useSession: () => ({
      shop: null,
      setShop,
      logout: async () => undefined,
      isRecording: false,
      setRecording: () => undefined,
      elapsedSec: 0,
      setElapsedSec: () => undefined,
    }),
  };
});

const useFontsMock = useFonts as jest.Mock;
const getTokenMock = tokenStore.getToken as jest.Mock;
const hideMock = SplashScreen.hideAsync as jest.Mock;

beforeEach(() => {
  jest.clearAllMocks();
  mockCapturedClient = null;
  appStateHandler = null;
  const addListener = jest.spyOn(
    AppState,
    "addEventListener",
  ) as unknown as jest.Mock;
  addListener.mockImplementation(
    (event: string, handler: (state: string) => void) => {
      if (event === "change") appStateHandler = handler;
      return { remove: jest.fn() };
    },
  );
  getTokenMock.mockResolvedValue(null);
});

// Protects: font failure never leaves a permanent blank screen (BUG-B1-3).
// Pre-fix the root returned only an error message and never the app.
describe("BUG-B1-3 font load failure", () => {
  it("hides the splash, logs the error and renders the app", async () => {
    const errSpy = jest
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    useFontsMock.mockReturnValue([false, new Error("font boom")]);
    await render(
      <SafeAreaProvider
        initialMetrics={{
          insets: { top: 0, bottom: 0, left: 0, right: 0 },
          frame: { x: 0, y: 0, width: 390, height: 844 },
        }}
      >
        <RootLayout />
      </SafeAreaProvider>,
    );
    await waitFor(() => expect(screen.getByTestId("app-stack")).toBeTruthy());
    expect(hideMock).toHaveBeenCalled();
    expect(errSpy).toHaveBeenCalled();
    errSpy.mockRestore();
  });

  it("renders the app when fonts load normally", async () => {
    useFontsMock.mockReturnValue([true, null]);
    await render(
      <SafeAreaProvider
        initialMetrics={{
          insets: { top: 0, bottom: 0, left: 0, right: 0 },
          frame: { x: 0, y: 0, width: 390, height: 844 },
        }}
      >
        <RootLayout />
      </SafeAreaProvider>,
    );
    await waitFor(() => expect(screen.getByTestId("app-stack")).toBeTruthy());
  });

  it("renders nothing while fonts are still loading", async () => {
    useFontsMock.mockReturnValue([false, null]);
    await render(
      <SafeAreaProvider
        initialMetrics={{
          insets: { top: 0, bottom: 0, left: 0, right: 0 },
          frame: { x: 0, y: 0, width: 390, height: 844 },
        }}
      >
        <RootLayout />
      </SafeAreaProvider>,
    );
    expect(screen.queryByTestId("app-stack")).toBeNull();
  });
});

// Protects: foregrounding the app re-checks /healthz (§5.3 design).
describe("healthz re-check on foreground", () => {
  it("AppState active invalidates the healthz query only", async () => {
    useFontsMock.mockReturnValue([true, null]);
    await render(
      <SafeAreaProvider
        initialMetrics={{
          insets: { top: 0, bottom: 0, left: 0, right: 0 },
          frame: { x: 0, y: 0, width: 390, height: 844 },
        }}
      >
        <RootLayout />
      </SafeAreaProvider>,
    );
    await waitFor(() => expect(mockCapturedClient).not.toBeNull());
    const spy = jest.spyOn(mockCapturedClient!, "invalidateQueries");
    await act(() => appStateHandler?.("background"));
    expect(spy).not.toHaveBeenCalled();
    await act(() => appStateHandler?.("active"));
    expect(spy).toHaveBeenCalledWith({ queryKey: ["healthz"] });
  });
});

// Protects: the saved shop is restored on restart while the token lives.
// Pre-fix nothing read the persisted shop back into the session.
describe("BUG-B3-8 shop restore on restart", () => {
  it("restores the persisted shop when a token exists", async () => {
    useFontsMock.mockReturnValue([true, null]);
    getTokenMock.mockResolvedValue("tok-1");
    await createShopStore(asyncStorage).saveShop({
      id: "shop-1",
      name: "Mondal Store",
      timezone: "Asia/Kolkata",
      preferredLanguage: "bn-IN",
    });
    await render(
      <SafeAreaProvider
        initialMetrics={{
          insets: { top: 0, bottom: 0, left: 0, right: 0 },
          frame: { x: 0, y: 0, width: 390, height: 844 },
        }}
      >
        <RootLayout />
      </SafeAreaProvider>,
    );
    await waitFor(() =>
      expect(setShopMock).toHaveBeenCalledWith({
        id: "shop-1",
        name: "Mondal Store",
        timezone: "Asia/Kolkata",
        preferredLanguage: "bn-IN",
      }),
    );
  });

  it("does not restore a shop when logged out", async () => {
    useFontsMock.mockReturnValue([true, null]);
    getTokenMock.mockResolvedValue(null);
    await render(
      <SafeAreaProvider
        initialMetrics={{
          insets: { top: 0, bottom: 0, left: 0, right: 0 },
          frame: { x: 0, y: 0, width: 390, height: 844 },
        }}
      >
        <RootLayout />
      </SafeAreaProvider>,
    );
    await waitFor(() => expect(getTokenMock).toHaveBeenCalled());
    expect(setShopMock).not.toHaveBeenCalledWith(
      expect.objectContaining({ id: "shop-1" }),
    );
  });
});
