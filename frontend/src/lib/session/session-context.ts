import { createContext, useContext } from "react";
import type { Shop } from "@/lib/types";

export interface Session {
  isAuthed: boolean;
  shop: Shop;
}
export interface SessionActions {
  login: (token: string, shop: unknown) => void;
  logout: () => void;
  /** False when the reply belongs to a session that has since ended. */
  updateShop: (shop: Shop) => boolean;
}

// Two contexts: calling an action never re-renders on a session change.
export const SessionContext = createContext<Session | null>(null);
export const SessionActionsContext = createContext<SessionActions | null>(null);

export function useSession(): Session {
  const value = useContext(SessionContext);
  if (!value) throw new Error("useSession needs a <SessionProvider>");
  return value;
}
export function useSessionActions(): SessionActions {
  const value = useContext(SessionActionsContext);
  if (!value) throw new Error("useSessionActions needs a <SessionProvider>");
  return value;
}

/**
 * Lightweight auth check for public routes (landing page) that do not mount SessionProvider.
 * Reads SessionContext when present, otherwise checks the stored token.
 */
export function useIsAuthed(): boolean {
  const value = useContext(SessionContext);
  if (value) return value.isAuthed;
  try {
    return Boolean(localStorage.getItem("vbk_token"));
  } catch {
    return false;
  }
}
