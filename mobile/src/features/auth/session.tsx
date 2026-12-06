/**
 * Session context. Responsibility: hold the logged-in shop + recording
 * indicator state for the shell. Must never: fake a shop when logged out.
 */
import React, {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
} from "react";
import type { LoginResult } from "../../lib/api";
import { tokenStore } from "../../lib/client";

/** Shop summary kept after login. */
export type ShopInfo = LoginResult["shop"];

interface SessionCtx {
  shop: ShopInfo | null;
  setShop: (s: ShopInfo | null) => void;
  logout: () => Promise<void>;
  isRecording: boolean;
  setRecording: (v: boolean) => void;
  elapsedSec: number;
  setElapsedSec: (v: number) => void;
}

const Ctx = createContext<SessionCtx>({
  shop: null,
  setShop: () => {},
  logout: async () => {},
  isRecording: false,
  setRecording: () => {},
  elapsedSec: 0,
  setElapsedSec: () => {},
});

/** Session provider; logout clears the token but keeps the upload queue. */
export function SessionProvider({
  children,
}: {
  children: React.ReactNode;
}): React.JSX.Element {
  const [shop, setShop] = useState<ShopInfo | null>(null);
  const [isRecording, setRecording] = useState(false);
  const [elapsedSec, setElapsedSec] = useState(0);
  const logout = useCallback(async () => {
    await tokenStore.clearToken().catch(() => undefined);
    setShop(null);
  }, []);
  const value = useMemo(
    () => ({
      shop,
      setShop,
      logout,
      isRecording,
      setRecording,
      elapsedSec,
      setElapsedSec,
    }),
    [shop, logout, isRecording, elapsedSec],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

/** Access the session. */
export const useSession = (): SessionCtx => useContext(Ctx);
