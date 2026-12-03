import { useState } from "react";
import {
  useMutation,
  useMutationState,
  useQueryClient,
  type MutationState,
} from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import { todayISO } from "@/lib/types";

export interface ProcessingJob {
  state: string;
  message?: string | null;
}
const PROCESSING = { mutationKey: ["process-now"] };

/** Runs today's audio through the pipeline. One blocking call: there is no progress. */
export function useTriggerProcessing() {
  const { t } = useLanguage();
  const { shop } = useSession();
  const queryClient = useQueryClient();
  const { mutate } = useMutation({
    ...PROCESSING,
    mutationFn: async () => {
      const r = await gql<{ triggerProcessing?: ProcessingJob | null } | null>(
        OPS.trigger,
        { shopId: shop.id, date: todayISO(shop.timezone) },
      );
      if (!r?.triggerProcessing) throw new Error(t("common.emptyReply"));
      return r.triggerProcessing;
    },
    // A run rewrites the day's khata, demand, feedback and reports.
    onSuccess: () => queryClient.invalidateQueries(),
  });
  function trigger() {
    // Asked directly: `isPending` is one render behind a fast double tap.
    if (!queryClient.isMutating(PROCESSING)) mutate();
  }
  // The run outlives the page: coming back while it is going must show it, and its
  // result. A run that was already over when the page opened is old news.
  const last = useMutationState({
    filters: PROCESSING,
    select: (m) => m.state as MutationState<ProcessingJob, Error, void>,
  }).at(-1);
  const [old] = useState(() =>
    last && last.status !== "pending" ? last.submittedAt : 0,
  );
  const run = last && last.submittedAt !== old ? last : undefined;
  return {
    trigger,
    data: run?.data,
    error: run?.error,
    isPending: run?.status === "pending",
  };
}
