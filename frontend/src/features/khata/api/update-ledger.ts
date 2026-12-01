import { useCallback } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useSession } from "@/lib/session/session-context";
import type { KhataEntry } from "@/lib/types";
import { ledgerKey, type LedgerData } from "./get-ledger";

/** Applies a change the server has confirmed to the cached ledger. */
export function useUpdateLedger() {
  const { shop } = useSession();
  const queryClient = useQueryClient();
  return useCallback(
    async (update: (rows: KhataEntry[]) => KhataEntry[]) => {
      const queryKey = ledgerKey(shop.id);
      const wasLoading = queryClient.isFetching({ queryKey }) > 0;
      // A load that began before the change would overwrite it with older rows…
      await queryClient.cancelQueries({ queryKey });
      queryClient.setQueryData<LedgerData>(
        queryKey,
        (data) => data && { ...data, rows: update(data.rows) },
      );
      // …but what it was bringing is still wanted, so load again.
      if (wasLoading) void queryClient.invalidateQueries({ queryKey });
    },
    [queryClient, shop.id],
  );
}
