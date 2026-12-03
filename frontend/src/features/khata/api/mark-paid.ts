import { useMutation } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useUpdateLedger } from "./update-ledger";

/**
 * Waits for the server: a payment is never shown and then taken back.
 * onError belongs to the hook, not to mutate(): per-call callbacks are dropped when
 * another call starts, which would swallow the first row's failure.
 */
export function useMarkPaid(
  onError: (error: Error, id: string) => void,
  onSuccess?: (id: string) => void,
) {
  const updateLedger = useUpdateLedger();
  return useMutation({
    mutationFn: (id: string) =>
      gql(OPS.markPaid, { khataEntryId: id, amount: null }),
    // The caller hears first (its confirm dialog closes), then the row changes.
    onSuccess: (_, id) => {
      onSuccess?.(id);
      void updateLedger((rows) =>
        rows.map((r) =>
          // As the backend does: a paid entry is also a confirmed one.
          r.id === id
            ? { ...r, paidAmount: r.amount || 0, confirmed: true }
            : r,
        ),
      );
    },
    onError,
  });
}
