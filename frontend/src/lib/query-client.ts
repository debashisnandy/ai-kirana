import { QueryClient } from "@tanstack/react-query";

/**
 * Errors surface at once (QA P1-5), so nothing is retried silently. Pages refetch
 * when they are opened, and never while the owner is in the middle of reading one.
 * networkMode "always": the backend is often on the same machine, so a request is
 * attempted (and its error shown) even when the browser reports being offline.
 */
export const createQueryClient = () =>
  new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        refetchOnWindowFocus: false,
        refetchOnReconnect: false,
        networkMode: "always",
      },
      mutations: { retry: false, networkMode: "always" },
    },
  });
