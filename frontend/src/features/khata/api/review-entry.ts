import { useMutation } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useUpdateLedger } from "./update-ledger";

export interface Review {
  id: string;
  accept: boolean;
}

/** Confirm or dismiss an entry the pipeline was unsure about. */
export function useReviewEntry(
  onError: (error: Error, review: Review) => void,
  onSuccess?: (review: Review) => void,
) {
  const updateLedger = useUpdateLedger();
  return useMutation({
    mutationFn: ({ id, accept }: Review) =>
      gql(accept ? OPS.confirm : OPS.dismiss, { id, kind: "KHATA" }),
    // The caller hears first (its confirm dialog closes), then the row changes:
    // server confirms, dialog closes, then a dismissed row leaves (§6.5).
    onSuccess: (_, review) => {
      onSuccess?.(review);
      void updateLedger(
        (rows) =>
          review.accept
            ? rows.map((r) =>
                r.id === review.id
                  ? { ...r, needsReview: false, confirmed: true }
                  : r,
              )
            : rows.filter((r) => r.id !== review.id),
        { animate: !review.accept },
      );
    },
    onError,
  });
}
