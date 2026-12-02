import { useMutation } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useUpdateLedger } from "./update-ledger";

/**
 * Waits for the server: a payment is never shown and then taken back.
 * onError belongs to the hook, not to mutate(): per-call callbacks are dropped when
 * another call starts, which would swallow the first row's failure.
 */
export function useMarkPaid(
  onError: (error: Error) => void,
  onSuccess?: () => void,
) {
  const updateLedger = useUpdateLedger();
  return useMutation({
    mutationFn: (id: string) =>
      gql(OPS.markPaid, { khataEntryId: id, amount: null }),
    onSuccess: (_, id) => {
      updateLedger((rows) =>
        rows.map((r) =>
          r.id === id ? { ...r, paidAmount: r.amount || 0 } : r,
        ),
      );
      onSuccess?.();
    },
    onError,
  });
}
