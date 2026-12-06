import {
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, clearToken, getToken, setToken } from "@/lib/api";
import { IdentityContext } from "@/lib/identity/identity-context";
import { MOCK_SHOP } from "@/lib/mock";
import {
  SessionActionsContext,
  SessionContext,
  type Session,
  type SessionActions,
} from "./session-context";
import { clearShop, readShop, toShop, writeShop } from "./stored-shop";

/** True for a reply that says the session is over (token refused, account or shop gone). */
export const endsSession = (e: unknown): boolean =>
  e instanceof ApiError && (e.code === "UNAUTHENTICATED" || e.status === 401);

export function SessionProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  // Logout also ends the Firebase session when the identity provider is available.
  const identity = useContext(IdentityContext);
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
        // Clear the app session immediately while Firebase signs out.
        void identity?.signOut();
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
  }, [queryClient, identity]);

  // The server refused this session (the account, its shop or the agent access was removed):
  // sign out so the owner lands on the sign-in page instead of an error on every page.
  // Sign-in calls also fail with UNAUTHENTICATED, but nobody is signed in then.
  useEffect(() => {
    const check = (error: unknown) => {
      if (endsSession(error) && latest.current.isAuthed) actions.logout();
    };
    const stopQueries = queryClient.getQueryCache().subscribe((e) => {
      if (e.type === "updated" && e.action.type === "error")
        check(e.action.error);
    });
    const stopMutations = queryClient.getMutationCache().subscribe((e) => {
      if (e.type === "updated" && e.action.type === "error")
        check(e.action.error);
    });
    return () => {
      stopQueries();
      stopMutations();
    };
  }, [queryClient, actions]);

  return (
    <SessionActionsContext.Provider value={actions}>
      <SessionContext.Provider value={session}>
        {children}
      </SessionContext.Provider>
    </SessionActionsContext.Provider>
  );
}
