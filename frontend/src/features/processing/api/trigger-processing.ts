import { useEffect, useState } from "react";
import {
  useMutation,
  useMutationState,
  useQuery,
  useQueryClient,
  type MutationState,
} from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import { todayISO } from "@/lib/types";

export interface ProcessingJob {
  id?: string;
  state: string;
  stage?: string | null;
  message?: string | null;
}

export function isProcessing(job?: ProcessingJob | null) {
  return (
    job?.state === "RUNNING" &&
    job.stage !== "DONE" &&
    job.stage !== "FAILED_WAITING"
  );
}

/** Trigger a run and poll its shop day every three seconds while it is active. */
export function useTriggerProcessing() {
  const { t } = useLanguage();
  const { shop } = useSession();
  const date = todayISO(shop.timezone);
  const queryClient = useQueryClient();
  const mutationKey = ["process-now", shop.id, date];
  const { mutate } = useMutation({
    mutationKey,
    mutationFn: async () => {
      const reply = await gql<{ triggerProcessing?: ProcessingJob | null }>(
        OPS.trigger,
        { shopId: shop.id, date },
      );
      if (!reply?.triggerProcessing) throw new Error(t("common.emptyReply"));
      return reply.triggerProcessing;
    },
    onSuccess: (job) => {
      if (!isProcessing(job)) void queryClient.invalidateQueries();
    },
  });
  const last = useMutationState({
    filters: { mutationKey, exact: true },
    select: (m) => m.state as MutationState<ProcessingJob, Error, void>,
  }).at(-1);
  const [old] = useState(() =>
    last?.status === "success" && !isProcessing(last.data)
      ? last.submittedAt
      : 0,
  );
  const run = last?.submittedAt !== old ? last : undefined;
  const active = isProcessing(run?.data);
  const status = useQuery({
    queryKey: [
      "processing-status",
      shop.id,
      date,
      run?.data?.id,
      run?.submittedAt,
    ],
    queryFn: async () => {
      const reply = await gql<{ processingStatus?: ProcessingJob | null }>(
        OPS.processingStatus,
        { shopId: shop.id, date },
      );
      return reply?.processingStatus ?? run?.data;
    },
    enabled: (query) => active && isProcessing(query.state.data ?? run?.data),
    initialData: active ? run?.data : undefined,
    staleTime: Infinity,
    retry: false,
    refetchInterval: (query) =>
      isProcessing(query.state.data ?? run?.data) ? 3000 : false,
  });
  const data = status.data ?? run?.data;
  const finished = active && data?.state === "DONE";
  useEffect(() => {
    if (finished)
      void queryClient.invalidateQueries({
        predicate: (q) => q.queryKey[0] !== "processing-status",
      });
  }, [finished, queryClient]);
  return {
    trigger: () => {
      if (
        !isProcessing(data) &&
        !queryClient.isMutating({ mutationKey, exact: true })
      )
        mutate();
    },
    data,
    error: run?.error ?? status.error,
    isPending: run?.status === "pending" || isProcessing(data),
  };
}
