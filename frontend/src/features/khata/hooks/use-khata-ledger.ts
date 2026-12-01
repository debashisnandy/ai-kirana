import { useCallback, useMemo, useState } from "react";
import { errorMessage } from "@/lib/errors";
import { computeCustomerDues } from "@/lib/helpers";
import { DEMO_LEDGER, useLedger } from "../api/get-ledger";
import { useMarkPaid } from "../api/mark-paid";
import { useReviewEntry } from "../api/review-entry";

/** Everything the khata page needs. The callbacks are stable, so rows can be memoized. */
export function useKhataLedger() {
  const { data, error } = useLedger();
  const [actionError, setActionError] = useState("");
  const { mutate: mutatePaid } = useMarkPaid((e) =>
    setActionError(`Mark Paid failed: ${errorMessage(e)}`),
  );
  const { mutate: mutateReview } = useReviewEntry((e, { accept }) =>
    setActionError(
      `${accept ? "Confirm" : "Dismiss"} failed: ${errorMessage(e)}`,
    ),
  );
  const { rows, isDemo } = data ?? DEMO_LEDGER;
  const dues = useMemo(() => computeCustomerDues(rows), [rows]);

  const markPaid = useCallback(
    (id: string) => {
      setActionError("");
      mutatePaid(id);
    },
    [mutatePaid],
  );
  const review = useCallback(
    (id: string, accept: boolean) => {
      setActionError("");
      mutateReview({ id, accept });
    },
    [mutateReview],
  );

  const loadError = error
    ? `Could not load live khata: ${errorMessage(error)}.`
    : "";
  return {
    rows,
    dues,
    error: actionError || loadError,
    isDemo,
    markPaid,
    review,
  };
}
