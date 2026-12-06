/**
 * Today "Today's khata" card tests (guide §4 W6, R7). Responsibility:
 * pin that the empty sentence appears only when both dashboard figures
 * are 0, and that the figures plus Review link appear otherwise.
 * Must never: hit the network (the lib/client module is mocked).
 */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import React from "react";
import { SafeAreaProvider } from "react-native-safe-area-context";
import Today, { shouldShowNoKhataToday } from "../../../app/(shop)/index";
import { SessionProvider } from "../auth/session";
import { api } from "../../lib/client";
import { LanguageProvider } from "../../lib/i18n";
import { OPS } from "../../lib/operations";
import { MemoryStorage } from "../../lib/storage";
import { ToastProvider } from "../../components/ui/Toast";

const mockPush = jest.fn();

jest.mock("expo-router", () => ({
  useRouter: () => ({ push: mockPush, replace: jest.fn() }),
}));

jest.mock("../../lib/client", () => ({
  api: {
    healthz: jest.fn(async () => ({
      status: "ok",
      mock: false,
      gemini: "live",
    })),
    login: jest.fn(),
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

/** The signed-in shop these screens show (v3: there is no default shop). */
const SIGNED_IN_SHOP = {
  id: "shop-1",
  name: "Mondal Store",
  preferredLanguage: "bn-IN",
  timezone: "Asia/Kolkata",
};

function dashData(totalKhataGivenToday: number, needsReviewCount: number) {
  return {
    dashboard: {
      totalKhataGivenToday,
      totalRecoveredToday: 0,
      openDuesCount: 0,
      needsReviewCount,
      improvementScore: null,
      topDemand: [],
      latestFeedback: [],
      lastJob: null,
    },
  };
}

function wrap(
  node: React.ReactNode,
  shop: typeof SIGNED_IN_SHOP | null = SIGNED_IN_SHOP,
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
        <LanguageProvider storage={new MemoryStorage()}>
          <SessionProvider initialShop={shop}>
            <ToastProvider>{node}</ToastProvider>
          </SessionProvider>
        </LanguageProvider>
      </QueryClientProvider>
    </SafeAreaProvider>
  );
}

function mockDashboard(total: number, review: number): void {
  gqlMock.mockImplementation(async (query: string) => {
    if (query === OPS.dashboard) return dashData(total, review);
    throw new Error(`unexpected query: ${query}`);
  });
}

beforeEach(() => {
  jest.clearAllMocks();
});

describe("Today's khata empty rule (W6, R7)", () => {
  it("empty sentence only when both figures are 0", () => {
    expect(shouldShowNoKhataToday(0, 0)).toBe(true);
    expect(shouldShowNoKhataToday(500, 0)).toBe(false);
    expect(shouldShowNoKhataToday(0, 2)).toBe(false);
    expect(shouldShowNoKhataToday(500, 2)).toBe(false);
  });

  it("shows the empty sentence when both are 0", async () => {
    mockDashboard(0, 0);
    await render(wrap(<Today />));
    expect(await screen.findByTestId("today-khata-empty")).toBeTruthy();
    expect(screen.getByText("No khata entries yet today.")).toBeTruthy();
    expect(screen.queryByTestId("today-khata-credit")).toBeNull();
    expect(screen.queryByTestId("today-khata-review-link")).toBeNull();
  });

  it("shows credit given and the Review link when review is waiting", async () => {
    mockDashboard(1500, 3);
    await render(wrap(<Today />));
    expect(await screen.findByTestId("today-khata-credit")).toBeTruthy();
    expect(screen.getByText(/Credit ₹1,500/)).toBeTruthy();
    expect(screen.queryByTestId("today-khata-empty")).toBeNull();
    await fireEvent.press(screen.getByTestId("today-khata-review-link"));
    expect(mockPush).toHaveBeenCalledWith("/(shop)/review");
  });

  it("shows credit given without a Review link when nothing waits", async () => {
    mockDashboard(500, 0);
    await render(wrap(<Today />));
    expect(await screen.findByTestId("today-khata-credit")).toBeTruthy();
    expect(screen.getByText(/Credit ₹500/)).toBeTruthy();
    expect(screen.queryByTestId("today-khata-empty")).toBeNull();
    expect(screen.queryByTestId("today-khata-review-link")).toBeNull();
  });

  it("shows the Review link, not the empty sentence, when only review waits", async () => {
    mockDashboard(0, 2);
    await render(wrap(<Today />));
    expect(await screen.findByTestId("today-khata-review-link")).toBeTruthy();
    expect(screen.queryByTestId("today-khata-empty")).toBeNull();
  });
});

// Protects (v3): with no signed-in shop (signing out) Today asks the server for nothing; it
// never falls back to a default shop such as "shop-1".
describe("Today without a signed-in shop", () => {
  it("sends no dashboard query", async () => {
    mockDashboard(0, 0);
    await render(wrap(<Today />, null));
    // Let effects and any started query settle.
    await act(async () => {
      await new Promise((r) => setTimeout(r, 0));
    });
    expect(gqlMock).not.toHaveBeenCalled();
  });
});
