/**
 * Auth gate tests. Protects: after a successful login the owner stays
 * on the shop tabs (pre-fix the one-shot token gate bounced them back
 * to Login), logout and a rejected token return to Login.
 * Must never: hit the network (client and router are mocked).
 */
import { act, render, screen, waitFor } from "@testing-library/react-native";
import React, { useEffect } from "react";
import { AuthGate } from "./AuthGate";
import { SessionProvider, useSession, type ShopInfo } from "./session";
import { emitUnauthenticated } from "../../lib/authEvents";
import { tokenStore } from "../../lib/client";
import { asyncStorage, createShopStore } from "../../lib/storage";

const mockReplace = jest.fn();
let mockPath = "/login";
jest.mock("expo-router", () => ({
  useRouter: () => ({ replace: mockReplace, push: jest.fn() }),
  usePathname: () => mockPath,
}));

jest.mock("../../lib/client", () => ({
  tokenStore: {
    getToken: jest.fn(async () => null),
    setToken: jest.fn(async () => undefined),
    clearToken: jest.fn(async () => undefined),
  },
}));

const SHOP: ShopInfo = {
  id: "shop-1",
  name: "Mondal Store",
  preferredLanguage: "bn-IN",
  timezone: "Asia/Kolkata",
};

let session: ReturnType<typeof useSession> | null = null;
function Probe(): null {
  const current = useSession();
  useEffect(() => {
    session = current;
  });
  return null;
}

/** Mounts the gate; minSplashMs 0 unless a test is about the splash. */
async function mount(path: string, minSplashMs = 0) {
  mockPath = path;
  const view = await render(
    <SessionProvider>
      <Probe />
      <AuthGate minSplashMs={minSplashMs} />
    </SessionProvider>,
  );
  return view;
}

beforeEach(async () => {
  mockReplace.mockClear();
  session = null;
  await createShopStore(asyncStorage).clearShop();
});

describe("AuthGate", () => {
  it("logged out on a shop route goes to Login", async () => {
    await mount("/");
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/login"));
  });

  it("after login it moves to the shop tabs and does not bounce back", async () => {
    const view = await mount("/login");
    await waitFor(() => expect(session).not.toBeNull());
    await act(async () => session!.setShop(SHOP));
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/(shop)"));
    mockReplace.mockClear();
    mockPath = "/";
    await view.rerender(
      <SessionProvider>
        <Probe />
        <AuthGate minSplashMs={0} />
      </SessionProvider>,
    );
    await act(async () => session!.setShop(SHOP));
    expect(mockReplace).not.toHaveBeenCalledWith("/login");
  });

  it("a rejected token (401) drops the shop and returns to Login", async () => {
    await mount("/");
    await waitFor(() => expect(session).not.toBeNull());
    await act(async () => session!.setShop(SHOP));
    mockReplace.mockClear();
    await act(async () => emitUnauthenticated());
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/login"));
    expect(session!.shop).toBeNull();
  });

  it("logout returns to Login", async () => {
    await mount("/");
    await waitFor(() => expect(session).not.toBeNull());
    await act(async () => session!.setShop(SHOP));
    mockReplace.mockClear();
    await act(async () => session!.logout());
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/login"));
  });
});

// Protects (v3 P8 splash): the start screen shows while sign-in is checked, for at least the
// hold time; the route is decided underneath it (Login when signed out, the shop tabs when a
// token and a saved shop exist); once gone it never comes back.
describe("AuthGate start splash", () => {
  const splash = () => screen.queryByTestId("splash");

  it("shows the splash at start, labelled as checking sign-in", async () => {
    await mount("/", 60_000);
    expect(splash()).not.toBeNull();
    expect(screen.getByLabelText("Checking your sign-in…")).toBeTruthy();
    expect(screen.getByText("Voice Book Keeper")).toBeTruthy();
  });

  it("routes to Login underneath, and hides only after the hold", async () => {
    await mount("/", 400);
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/login"));
    expect(splash()).not.toBeNull();
    await waitFor(() => expect(splash()).toBeNull(), { timeout: 3000 });
  });

  it("a stored token and saved shop open the shop tabs (signed in)", async () => {
    (tokenStore.getToken as jest.Mock).mockResolvedValueOnce("tok-1");
    await createShopStore(asyncStorage).saveShop(SHOP);
    await mount("/login");
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/(shop)"));
    expect(mockReplace).not.toHaveBeenCalledWith("/login");
    expect(session!.shop).toEqual(SHOP);
  });

  it("a saved shop without a token is signed out", async () => {
    await createShopStore(asyncStorage).saveShop(SHOP);
    await mount("/");
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/login"));
    expect(session!.shop).toBeNull();
  });

  it("does not come back after logout", async () => {
    await mount("/");
    await waitFor(() => expect(splash()).toBeNull());
    await act(async () => session!.setShop(SHOP));
    await act(async () => session!.logout());
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/login"));
    expect(splash()).toBeNull();
  });
});
