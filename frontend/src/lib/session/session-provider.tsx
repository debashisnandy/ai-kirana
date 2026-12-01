import { useMemo, useRef, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { clearToken, getToken, setToken } from "@/lib/api";
import { MOCK_SHOP } from "@/lib/mock";
import {
  SessionActionsContext,
  SessionContext,
  type Session,
  type SessionActions,
} from "./session-context";
import { clearShop, readShop, toShop, writeShop } from "./stored-shop";

export function SessionProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [session, setSession] = useState<Session>(() => ({
    isAuthed: !!getToken(),
    shop: readShop(),
  }));
  // The session as of now, for replies that arrive after it changed.
  const latest = useRef(session);
  const actions = useMemo<SessionActions>(() => {
    const set = (next: Session) => {
      latest.current = next;
      setSession(next);
    };
    return {
      login(token, reply) {
        setToken(token);
        const shop = toShop(reply);
        // Never keep the previous account's shop for the new one.
        if (shop) writeShop(shop);
        else clearShop();
        set({ isAuthed: true, shop: shop ?? MOCK_SHOP });
      },
      logout() {
        clearToken();
        clearShop();
        // The next person to sign in must never see this shop's cached data.
        queryClient.clear();
        set({ isAuthed: false, shop: readShop() });
      },
      updateShop(shop) {
        const { isAuthed, shop: current } = latest.current;
        if (!isAuthed || current.id !== shop.id) return false;
        writeShop(shop);
        set({ isAuthed, shop });
        return true;
      },
    };
  }, [queryClient]);
  return (
    <SessionActionsContext.Provider value={actions}>
      <SessionContext.Provider value={session}>
        {children}
      </SessionContext.Provider>
    </SessionActionsContext.Provider>
  );
}
