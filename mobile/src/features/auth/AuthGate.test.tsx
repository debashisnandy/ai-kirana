/**
 * Auth gate tests. Protects: after a successful login the owner stays
 * on the shop tabs (pre-fix the one-shot token gate bounced them back
 * to Login), logout and a rejected token return to Login.
 * Must never: hit the network (client and router are mocked).
 */
import { act, render, waitFor } from "@testing-library/react-native";
import React, { useEffect } from "react";
import { AuthGate } from "./AuthGate";
import { SessionProvider, useSession, type ShopInfo } from "./session";
import { emitUnauthenticated } from "../../lib/authEvents";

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

async function mount(path: string) {
  mockPath = path;
  const view = await render(
    <SessionProvider>
      <Probe />
      <AuthGate />
    </SessionProvider>,
  );
  return view;
}

beforeEach(() => {
  mockReplace.mockClear();
  session = null;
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
        <AuthGate />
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
