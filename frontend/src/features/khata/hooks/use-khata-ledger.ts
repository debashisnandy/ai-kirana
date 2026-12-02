import { useCallback, useMemo, useState } from "react";
import { useToast } from "@/components/ui/toast/toast-context";
import { errorMessage } from "@/lib/errors";
import { computeCustomerDues } from "@/lib/helpers";
import { DEMO_LEDGER, useLedger } from "../api/get-ledger";
import { useMarkPaid } from "../api/mark-paid";
import { useReviewEntry } from "../api/review-entry";

/** Everything the khata page needs. Action results go to toasts; load errors stay inline. */
export function useKhataLedger() {
  const toast = useToast();
  const { data, error } = useLedger();
  const [actionError, setActionError] = useState("");
  const { mutate: mutatePaid } = useMarkPaid(
    (e) => {
      const message = `Mark Paid failed: ${errorMessage(e)}`;
      setActionError(message);
      toast.error(message);
    },
    () => toast.success("Marked paid"),
  );
  const { mutate: mutateReview } = useReviewEntry(
    (e, { accept }) => {
      const message = `${accept ? "Confirm" : "Dismiss"} failed: ${errorMessage(e)}`;
      setActionError(message);
      toast.error(message);
    },
    ({ accept }) => toast.success(accept ? "Entry confirmed" : "Entry dismissed"),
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
    loadError,
    isDemo,
    markPaid,
    review,
  };
}
