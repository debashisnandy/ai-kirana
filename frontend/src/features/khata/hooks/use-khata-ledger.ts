import { showLocalExamples } from "@/lib/api-config";
import { useCallback, useMemo, useRef, useState } from "react";
import { useToast } from "@/components/ui/toast/toast-context";
import { errorMessage } from "@/lib/errors";
import { computeCustomerDues } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import { DEMO_LEDGER, useLedger } from "../api/get-ledger";
import { useMarkPaid } from "../api/mark-paid";
import { useReviewEntry } from "../api/review-entry";

/** An action waiting for the owner to confirm it in a dialog. */
export interface AskedAction {
  kind: "paid" | "dismiss";
  id: string;
}

/** The last action the server accepted, so the page can put focus somewhere sensible. */
export interface SettledAction {
  kind: "paid" | "confirm" | "dismiss";
  id: string;
}

const without = (set: ReadonlySet<string>, id: string) => {
  const next = new Set(set);
  next.delete(id);
  return next;
};

/**
 * Everything the khata page needs. Action results go to toasts; load errors stay
 * inline. Rows are:
 * - loading: none (the page shows a skeleton), never demo rows;
 * - live: the shop's own rows, an empty ledger included;
 * - failed before any live answer: demo rows, flagged `isDemo`.
 */
export function useKhataLedger() {
  const toast = useToast();
  const { t } = useLanguage();
  const { data, error } = useLedger();
  const [actionError, setActionError] = useState("");
  const [asked, setAsked] = useState<AskedAction | null>(null);
  // Rows the owner marked paid in this visit: only these get the stamp's entrance.
  const [justPaid, setJustPaid] = useState<ReadonlySet<string>>(new Set());
  const [settled, setSettled] = useState<SettledAction | null>(null);
  // A failed Confirm: its button was disabled while it waited, which drops focus.
  const [failedConfirm, setFailedConfirm] = useState<{ id: string } | null>(
    null,
  );
  // Rows with a request on its way. A ref answers at once, so a double click sends
  // one request; the state drives the busy buttons.
  const inFlight = useRef(new Set<string>());
  const [busyIds, setBusyIds] = useState<ReadonlySet<string>>(new Set());
  const start = (id: string) => {
    if (inFlight.current.has(id)) return false;
    inFlight.current.add(id);
    setBusyIds((old) => new Set(old).add(id));
    return true;
  };
  const finish = (id: string) => {
    inFlight.current.delete(id);
    setBusyIds((old) => without(old, id));
    // Close the dialog only if it is still about this row: the owner may have
    // opened another one meanwhile.
    setAsked((a) => (a?.id === id ? null : a));
  };
  const { mutate: mutatePaid } = useMarkPaid(
    (e, id) => {
      finish(id);
      const message = t("khata.markPaidFailed", { error: errorMessage(e) });
      setActionError(message);
      toast.error(message);
    },
    (id) => {
      finish(id);
      setJustPaid((old) => new Set(old).add(id));
      setSettled({ kind: "paid", id });
      toast.success(t("khata.markedPaid"));
    },
  );
  const { mutate: mutateReview } = useReviewEntry(
    (e, { id, accept }) => {
      finish(id);
      if (accept) setFailedConfirm({ id });
      const message = t(
        accept ? "khata.confirmFailed" : "khata.dismissFailed",
        { error: errorMessage(e) },
      );
      setActionError(message);
      toast.error(message);
    },
    ({ id, accept }) => {
      finish(id);
      setSettled({ kind: accept ? "confirm" : "dismiss", id });
      toast.success(t(accept ? "khata.confirmed" : "khata.dismissed"));
    },
  );
  const { rows, isDemo } =
    data ??
    (error && showLocalExamples ? DEMO_LEDGER : { rows: [], isDemo: false });
  const dues = useMemo(() => computeCustomerDues(rows), [rows]);

  // `start` only touches refs and state setters, so these stay stable.
  const markPaid = useCallback(
    (id: string) => {
      if (!start(id)) return;
      setActionError("");
      mutatePaid(id);
    },
    [mutatePaid],
  );
  const review = useCallback(
    (id: string, accept: boolean) => {
      if (!start(id)) return;
      setActionError("");
      mutateReview({ id, accept });
    },
    [mutateReview],
  );
  // Mark Paid and Dismiss are confirmed in a dialog first (§4.4).
  const ask = useCallback((action: AskedAction) => setAsked(action), []);
  const cancelAsk = useCallback(() => setAsked(null), []);
  const confirmAsked = useCallback(() => {
    if (!asked) return;
    if (asked.kind === "paid") markPaid(asked.id);
    else review(asked.id, false);
  }, [asked, markPaid, review]);

  const loadError = error
    ? t("khata.loadFailed", { error: errorMessage(error) })
    : "";
  return {
    rows,
    dues,
    isLoading: !data && !error,
    error: actionError || loadError,
    loadError,
    isDemo,
    justPaid,
    markPaid,
    review,
    asked,
    askedRow: asked ? rows.find((r) => r.id === asked.id) : undefined,
    ask,
    cancelAsk,
    confirmAsked,
    /** The dialog's row has a request on its way. */
    isActing: !!asked && busyIds.has(asked.id),
    busyIds,
    settled,
    failedConfirm,
  };
}
