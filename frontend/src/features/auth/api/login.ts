import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError, gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSessionActions } from "@/lib/session/session-context";
import type { Shop } from "@/lib/types";

interface LoginResponse {
  login?: { token?: string; shop?: Shop } | null;
}
export interface Credentials {
  email: string;
  password: string;
}

const LOGIN = { mutationKey: ["login"] };

export function useLogin() {
  const { t } = useLanguage();
  const session = useSessionActions();
  const queryClient = useQueryClient();
  const { mutate, ...state } = useMutation({
    ...LOGIN,
    mutationFn: async (credentials: Credentials) => {
      const r = await gql<LoginResponse | null>(OPS.login, {
        ...credentials,
      });
      if (!r?.login?.token)
        throw new ApiError(t("login.noToken"), "UNAUTHENTICATED");
      return { token: r.login.token, shop: r.login.shop };
    },
    onSuccess: ({ token, shop }) => session.login(token, shop),
  });
  function login(credentials: Credentials) {
    // Asked directly: `isPending` is one render behind a fast double tap.
    if (!queryClient.isMutating(LOGIN)) mutate(credentials);
  }
  return { ...state, login };
}
