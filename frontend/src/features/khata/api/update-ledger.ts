import { useCallback } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { withAsyncListTransition } from "@/components/ui/motion";
import { useSession } from "@/lib/session/session-context";
import type { KhataEntry } from "@/lib/types";
import { ledgerKey, type LedgerData } from "./get-ledger";

// A cache write reaches the DOM on a later task: wait for it before the view
// transition takes its "after" picture.
const nextRender = () => new Promise((r) => setTimeout(r, 32));

/** Applies a change the server has confirmed to the cached ledger. */
export function useUpdateLedger() {
  const { shop } = useSession();
  const queryClient = useQueryClient();
  return useCallback(
    async (
      update: (rows: KhataEntry[]) => KhataEntry[],
      { animate = false }: { animate?: boolean } = {},
    ) => {
      const queryKey = ledgerKey(shop.id);
      const wasLoading = queryClient.isFetching({ queryKey }) > 0;
      // A load that began before the change would overwrite it with older rows…
      await queryClient.cancelQueries({ queryKey });
      const write = () =>
        queryClient.setQueryData<LedgerData>(
          queryKey,
          (data) => data && { ...data, rows: update(data.rows) },
        );
      // Motion #2: rows below a removed one close the gap instead of jumping.
      if (animate)
        withAsyncListTransition(async () => {
          write();
          await nextRender();
        });
      else write();
      // …but what it was bringing is still wanted, so load again.
      if (wasLoading) void queryClient.invalidateQueries({ queryKey });
    },
    [queryClient, shop.id],
  );
}
