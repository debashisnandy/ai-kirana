/**
 * B3 fix tests (BUG-B3-1, BUG-B3-2). Responsibility: pin the two P2
 * screen-wiring rules — Today FAILED Retry runs Process Now
 * (triggerProcessing, guide §8.2), and login applies the shop language
 * only when the user has not already chosen one (guide §8.1/§6).
 * Must never: hit the network (the lib/client module is mocked).
 */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react-native";
import React from "react";
import { Text } from "react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";
import Today from "../../../app/(shop)/index";
import Login from "../../../app/login";
import { IdentityProvider } from "../../features/auth/identity/IdentityProvider";
import { SessionProvider } from "../../features/auth/session";
import { api } from "../../lib/client";
import { LanguageProvider, useLanguage } from "../../lib/i18n";
import { OPS } from "../../lib/operations";
import { MemoryStorage } from "../../lib/storage";
import { ToastProvider } from "./Toast";

jest.mock("expo-router", () => ({
  useRouter: () => ({ push: jest.fn(), replace: jest.fn() }),
}));

jest.mock("../../lib/client", () => ({
  api: {
    healthz: jest.fn(async () => ({
      status: "ok",
      mock: false,
      gemini: "live",
    })),
    signInWithGoogle: jest.fn(),
    registerShop: jest.fn(),
    gql: jest.fn(),
    uploadChunk: jest.fn(async () => ({
      ok: true,
      status: 201,
      duplicate: false,
    })),
  },
  tokenStore: {
    getToken: async () => null,
    setToken: async () => undefined,
    clearToken: async () => undefined,
  },
}));

const gqlMock = api.gql as jest.Mock;
const loginMock = api.signInWithGoogle as jest.Mock;
/** Google sign-in that succeeds at once (no popup, no SDK). */
const fakeGoogle = {
  signIn: async () => ({ idToken: "google-id-token" }),
  signInWithPassword: async () => ({ idToken: "firebase-id-token" }),
  signOut: async () => undefined,
};

const dashData = {
  dashboard: {
    totalKhataGivenToday: 100,
    totalRecoveredToday: 50,
    openDuesCount: 2,
    needsReviewCount: 1,
    improvementScore: null,
    topDemand: [],
    latestFeedback: [],
    lastJob: { state: "FAILED" },
  },
};

function LangProbe(): React.JSX.Element {
  const { lang } = useLanguage();
  return <Text testID="probe-lang">{lang}</Text>;
}

function ShopDefaultProbe(): React.JSX.Element {
  const { lang, applyShopLanguage } = useLanguage();
  return (
    <>
      <Text testID="probe-lang">{lang}</Text>
      <Text
        testID="apply-shop-default"
        onPress={() => void applyShopLanguage("bn-IN")}
      >
        apply
      </Text>
    </>
  );
}

/** The signed-in shop the Today tests show (v3: there is no default shop). */
const SIGNED_IN_SHOP = {
  id: "shop-1",
  name: "Mondal Store",
  preferredLanguage: "bn-IN",
  timezone: "Asia/Kolkata",
};

function wrap(
  node: React.ReactNode,
  storage: MemoryStorage,
  shop: typeof SIGNED_IN_SHOP | null = null,
): React.JSX.Element {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false, networkMode: "always" } },
  });
  return (
    <SafeAreaProvider
      initialMetrics={{
        insets: { top: 0, bottom: 0, left: 0, right: 0 },
        frame: { x: 0, y: 0, width: 390, height: 844 },
      }}
    >
      <QueryClientProvider client={qc}>
        <LanguageProvider storage={storage}>
          <IdentityProvider identity={fakeGoogle}>
            <SessionProvider initialShop={shop}>
              <ToastProvider>{node}</ToastProvider>
            </SessionProvider>
          </IdentityProvider>
        </LanguageProvider>
      </QueryClientProvider>
    </SafeAreaProvider>
  );
}

// Protects: FAILED Retry runs Process Now, not a dashboard refetch (§8.2).
describe("BUG-B3-1 Today FAILED retry", () => {
  beforeEach(() => {
    jest.clearAllMocks();
    gqlMock.mockImplementation(async (query: string) => {
      if (query === OPS.dashboard) return dashData;
      if (query === OPS.trigger)
        return {
          triggerProcessing: { id: "j2", state: "DONE", message: "ok" },
        };
      throw new Error(`unexpected query: ${query}`);
    });
  });

  it("Retry sends triggerProcessing(shopId, shop-local date)", async () => {
    await render(wrap(<Today />, new MemoryStorage(), SIGNED_IN_SHOP));
    await fireEvent.press(await screen.findByTestId("failed-job-retry"));
    await waitFor(() =>
      expect(
        gqlMock.mock.calls.some((c: unknown[]) => c[0] === OPS.trigger),
      ).toBe(true),
    );
    const triggerCall = gqlMock.mock.calls.find(
      (c: unknown[]) => c[0] === OPS.trigger,
    );
    expect(triggerCall?.[1]).toEqual({
      shopId: "shop-1",
      date: expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/),
    });
  });

  // Protects: a failed retry is visible, never a fake success (§8.2/§11.2).
  it("trigger failure shows the process-failed error", async () => {
    gqlMock.mockImplementation(async (query: string) => {
      if (query === OPS.dashboard) return dashData;
      throw new Error("server down");
    });
    await render(wrap(<Today />, new MemoryStorage(), SIGNED_IN_SHOP));
    await fireEvent.press(await screen.findByTestId("failed-job-retry"));
    await waitFor(() =>
      expect(screen.getByText(/Process Now failed: server down/)).toBeTruthy(),
    );
  });
});

// Protects: shop language is a default, not an overwrite (§8.1/§6).
describe("BUG-B3-2 login language default", () => {
  beforeEach(() => {
    jest.clearAllMocks();
    loginMock.mockResolvedValue({
      status: "SIGNED_IN",
      email: "owner@example.test",
      displayName: null,
      auth: {
        token: "tok-1",
        expiresAt: "2026-12-11T16:18:23Z",
        shop: {
          id: "shop-1",
          name: "Mondal Store",
          preferredLanguage: "bn-IN",
        },
      },
    });
  });

  it("applies shop.preferredLanguage when the user has not chosen", async () => {
    const storage = new MemoryStorage();
    await render(
      wrap(
        <>
          <Login />
          <LangProbe />
        </>,
        storage,
      ),
    );
    await fireEvent.press(screen.getByTestId("login-google"));
    await waitFor(() =>
      expect(screen.getByTestId("probe-lang").props.children).toBe("bn-IN"),
    );
  });

  it("keeps the language the user already chose on the login screen", async () => {
    const storage = new MemoryStorage();
    await render(
      wrap(
        <>
          <Login />
          <LangProbe />
        </>,
        storage,
      ),
    );
    await fireEvent.press(screen.getByTestId("language-select"));
    await fireEvent.press(await screen.findByText("हिन्दी (Hindi)"));
    await waitFor(() =>
      expect(screen.getByTestId("probe-lang").props.children).toBe("hi-IN"),
    );
    await fireEvent.press(screen.getByTestId("login-google"));
    await waitFor(() => expect(loginMock).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(screen.getByTestId("probe-lang").props.children).toBe("hi-IN"),
    );
    await expect(storage.get("vbk_lang")).resolves.toBe("hi-IN");
  });

  // Protects: a choice from a previous session (flag persisted) wins (§8.1).
  it("keeps a previous session's chosen language after restart", async () => {
    const storage = new MemoryStorage();
    await storage.set("vbk_lang", "hi-IN");
    await storage.set("vbk_lang_chosen", "1");
    await render(wrap(<ShopDefaultProbe />, storage));
    await waitFor(() =>
      expect(screen.getByTestId("probe-lang").props.children).toBe("hi-IN"),
    );
    await fireEvent.press(screen.getByTestId("apply-shop-default"));
    await waitFor(() =>
      expect(screen.getByTestId("probe-lang").props.children).toBe("hi-IN"),
    );
    await expect(storage.get("vbk_lang")).resolves.toBe("hi-IN");
  });
});
