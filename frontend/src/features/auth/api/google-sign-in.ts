import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError, gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { IdentityError } from "@/lib/identity/identity";
import { useIdentity } from "@/lib/identity/identity-context";
import { useSessionActions } from "@/lib/session/session-context";

/** A Google account the backend does not know yet (NEEDS_REGISTRATION). */
export interface Registration {
  /** Identity Platform ID token, valid about an hour; sent again with registerShop. */
  idToken: string;
  email: string;
  displayName: string;
}

/** What "Set up your shop" sends (contract RegisterShopInput). */
export interface ShopInput {
  shopName: string;
  ownerName: string;
  preferredLanguage: string;
  timezone: string;
}

interface AuthReply {
  token?: string;
  shop?: unknown;
}
interface SignInReply {
  signInWithGoogle?: {
    status?: string;
    email?: string;
    displayName?: string | null;
    auth?: AuthReply | null;
  } | null;
}
interface RegisterReply {
  registerShop?: AuthReply | null;
}

type Outcome =
  | { kind: "signedIn"; token: string; shop: unknown }
  | { kind: "register"; registration: Registration };

const GOOGLE = { mutationKey: ["google-sign-in"] };
const REGISTER = { mutationKey: ["register-shop"] };

/**
 * "Continue with Google": Google popup → signInWithGoogle. SIGNED_IN stores the session;
 * NEEDS_REGISTRATION calls `onNeedsRegistration` and stores nothing. A failure after Google
 * signed in ends the Google session too, so the next try starts clean.
 */
export function useGoogleSignIn(
  onNeedsRegistration: (registration: Registration) => void,
) {
  const { t } = useLanguage();
  const identity = useIdentity();
  const session = useSessionActions();
  const queryClient = useQueryClient();
  const { mutate, ...state } = useMutation({
    ...GOOGLE,
    mutationFn: async (): Promise<Outcome> => {
      const { idToken } = await identity.signIn();
      const r = await gql<SignInReply | null>(OPS.signInWithGoogle, {
        idToken,
      });
      const res = r?.signInWithGoogle;
      if (res?.status === "SIGNED_IN" && res.auth?.token)
        return { kind: "signedIn", token: res.auth.token, shop: res.auth.shop };
      if (res?.status === "NEEDS_REGISTRATION")
        return {
          kind: "register",
          registration: {
            idToken,
            email: res.email ?? "",
            displayName: res.displayName ?? "",
          },
        };
      throw new ApiError(t("login.noToken"), "UNAUTHENTICATED");
    },
    onSuccess: (outcome) =>
      outcome.kind === "signedIn"
        ? session.login(outcome.token, outcome.shop)
        : onNeedsRegistration(outcome.registration),
    onError: (e) => {
      if (!(e instanceof IdentityError)) return identity.signOut();
    },
  });
  function start() {
    // Asked directly: `isPending` is one render behind a fast double tap.
    if (!queryClient.isMutating(GOOGLE)) mutate();
  }
  return { ...state, start, isRunning: () => !!queryClient.isMutating(GOOGLE) };
}

/** registerShop → the new shop's session. Sets the UI to the chosen language. */
export function useRegisterShop() {
  const { t, setLang } = useLanguage();
  const session = useSessionActions();
  const queryClient = useQueryClient();
  const { mutate, ...state } = useMutation({
    ...REGISTER,
    mutationFn: async (v: { idToken: string; input: ShopInput }) => {
      const r = await gql<RegisterReply | null>(OPS.registerShop, { ...v });
      const auth = r?.registerShop;
      if (!auth?.token)
        throw new ApiError(t("login.noToken"), "UNAUTHENTICATED");
      return { token: auth.token, shop: auth.shop };
    },
    onSuccess: ({ token, shop }, { input }) => {
      setLang(input.preferredLanguage);
      session.login(token, shop);
    },
  });
  function register(idToken: string, input: ShopInput) {
    if (!queryClient.isMutating(REGISTER)) mutate({ idToken, input });
  }
  return { ...state, register };
}
