import { useCallback, useRef, useState } from "react";
import { useToast } from "@/components/ui/toast/toast-context";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";
import type { DemandSignal } from "@/lib/types";
import {
  useSetDemandStatus,
  type StatusChange,
} from "../api/set-demand-status";

const without = (set: ReadonlySet<string>, id: string) => {
  const next = new Set(set);
  next.delete(id);
  return next;
};

/**
 * Mark Ordered and its Undo. Saved through setDemandStatus, so the board shows
 * only what the server agreed to. One request per item at a time.
 */
export function useDemandActions(rows: DemandSignal[]) {
  const toast = useToast();
  const { t } = useLanguage();
  // Names for the toasts, read when the answer arrives.
  const names = useRef(new Map<string, string>());
  names.current = new Map(rows.map((r) => [r.id, r.itemName]));
  const inFlight = useRef(new Set<string>());
  const [busyIds, setBusyIds] = useState<ReadonlySet<string>>(new Set());
  // The last change the server accepted, so the page can move focus with the item.
  const [settled, setSettled] = useState<{
    id: string;
    status: StatusChange["status"];
  } | null>(null);
  const finish = (id: string) => {
    inFlight.current.delete(id);
    setBusyIds((old) => without(old, id));
  };
  const send = useRef<(change: StatusChange) => void>(() => {});
  const { mutate } = useSetDemandStatus(
    (e, { id, status }) => {
      finish(id);
      toast.error(
        t(status === "FULFILLED" ? "demand.markFailed" : "demand.undoFailed", {
          error: errorMessage(e),
        }),
      );
    },
    ({ id, status }) => {
      finish(id);
      setSettled({ id, status });
      const item = names.current.get(id) ?? "";
      if (status === "FULFILLED")
        toast.show({
          id: `demand-${id}`,
          tone: "success",
          message: t("demand.markedOrdered", { item }),
          action: {
            label: t("demand.undo"),
            onClick: () => send.current({ id, status: "OPEN" }),
          },
        });
      else
        toast.show({
          id: `demand-${id}`,
          tone: "info",
          message: t("demand.reopened", { item }),
        });
    },
  );
  send.current = (change: StatusChange) => {
    if (inFlight.current.has(change.id)) return;
    inFlight.current.add(change.id);
    setBusyIds((old) => new Set(old).add(change.id));
    mutate(change);
  };
  const markOrdered = useCallback(
    (id: string) => send.current({ id, status: "FULFILLED" }),
    [],
  );
  return { busyIds, markOrdered, settled };
}
