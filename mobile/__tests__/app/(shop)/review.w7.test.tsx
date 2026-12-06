import { example } from "../../../src/lib/v4-example.test-helper";
import { OPS } from "../../../src/lib/operations";
/**
 * W7 tests (BUG-B3-5). Responsibility: pin the dismiss dialog's
 * "amount unclear" wording for a null amount (R6).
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
import { SafeAreaProvider } from "react-native-safe-area-context";
import Review from "../../../app/(shop)/review";
import { SessionProvider } from "../../../src/features/auth/session";
import { api } from "../../../src/lib/client";
import { LanguageProvider } from "../../../src/lib/i18n";
import { MemoryStorage } from "../../../src/lib/storage";
import { ToastProvider } from "../../../src/components/ui/Toast";

jest.mock("expo-router", () => ({
  useRouter: () => ({ push: jest.fn(), replace: jest.fn() }),
  usePathname: () => "/review",
}));

jest.mock("../../../src/lib/client", () => ({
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
    getToken: async () => "tok-1",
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

function wrap(node: React.ReactNode): React.JSX.Element {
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
          <SessionProvider initialShop={SIGNED_IN_SHOP}>
            <ToastProvider>{node}</ToastProvider>
          </SessionProvider>
        </LanguageProvider>
      </QueryClientProvider>
    </SafeAreaProvider>
  );
}

// Protects: a null amount in the dismiss dialog says "amount unclear" (R6).
// Pre-fix it rendered String(amount ?? "") — a blank — so this failed.
describe("BUG-B3-5 dismiss dialog null amount", () => {
  beforeEach(() => {
    jest.clearAllMocks();
    gqlMock.mockResolvedValue({
      needsReview: [
        {
          id: "e1",
          customer: { id: "c1", name: "Suresh" },
          type: "CREDIT",
          amount: null,
          confidence: 0.5,
        },
      ],
    });
  });

  it("dismiss dialog shows 'amount unclear' for a null amount", async () => {
    await render(wrap(<Review />));
    await fireEvent.press(await screen.findByTestId("khata-dismiss"));
    await waitFor(() =>
      expect(screen.getByText(/Suresh, amount unclear/)).toBeTruthy(),
    );
    expect(screen.queryByText("₹0")).toBeNull();
  });

  it("dismiss dialog still shows a real amount", async () => {
    gqlMock.mockResolvedValue({
      needsReview: [
        {
          id: "e2",
          customer: { id: "c1", name: "Rina" },
          type: "CREDIT",
          amount: 200,
          confidence: 0.5,
        },
      ],
    });
    await render(wrap(<Review />));
    await fireEvent.press(await screen.findByTestId("khata-dismiss"));
    await waitFor(() => expect(screen.getByText(/Rina, 200/)).toBeTruthy());
  });
});

it("chooses a same-name customer and approves clear entries through v4", async () => {
  const { needsReview } = example<{
    response: { data: { needsReview: Record<string, unknown>[] } };
  }>("g03-needs-review").response.data;
  gqlMock.mockImplementation(async (query: string) => {
    if (query === OPS.selectCustomer)
      return example<{ response: { data: object } }>("g09-select-customer")
        .response.data;
    if (query === OPS.approveAllClear)
      return example<{ response: { data: object } }>("g08-approve-all-clear")
        .response.data;
    return {
      needsReview: [
        { ...needsReview[1], customer: null, spokenName: "শ্যাম" },
        {
          ...needsReview[0],
          id: "clear",
          customer: { name: "गुप्ता जी" },
          reviewReasons: [],
          amount: 50,
        },
      ],
    };
  });
  await render(wrap(<Review />));
  expect(await screen.findByText("Which শ্যাম?")).toBeTruthy();
  await fireEvent.press(
    screen.getByRole("button", { name: /Building 4 · ₹0/ }),
  );
  await waitFor(() =>
    expect(gqlMock).toHaveBeenCalledWith(OPS.selectCustomer, {
      entryId: "kh-shyam-300",
      customerId: "cus-shyam-b4",
    }),
  );
  await waitFor(() =>
    expect(
      screen.getByRole("button", { name: "Approve all clear" }).props
        .accessibilityState?.busy,
    ).toBeFalsy(),
  );
  await fireEvent.press(
    screen.getByRole("button", { name: "Approve all clear" }),
  );
  expect(gqlMock).toHaveBeenCalledWith(OPS.approveAllClear, {
    shopId: "shop-1",
  });
});
