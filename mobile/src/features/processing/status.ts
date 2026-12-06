import { useEffect } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../lib/client";
import { OPS } from "../../lib/operations";
import type { TriggerResult } from "./processNow";

type Job = TriggerResult["triggerProcessing"];

export const processingKey = (shopId: string, date: string) =>
  ["processing-status", shopId, date] as const;

export function isProcessing(job?: Job | null): boolean {
  return (
    job?.state === "RUNNING" &&
    job.stage !== "DONE" &&
    job.stage !== "FAILED_WAITING"
  );
}

/** Shows progress across the shop tabs and stops polling a terminal job. */
export function useProcessingStatus(shopId: string, date: string) {
  const client = useQueryClient();
  const { data } = useQuery({
    queryKey: processingKey(shopId, date),
    queryFn: async ({ queryKey }) => {
      const reply = await api.gql<{ processingStatus: Job | null }>(
        OPS.processingStatus,
        { shopId, date },
      );
      return (
        reply.processingStatus ?? client.getQueryData<Job>(queryKey) ?? null
      );
    },
    enabled: (query) => isProcessing(query.state.data),
    staleTime: Infinity,
    retry: false,
    refetchInterval: (query) => (isProcessing(query.state.data) ? 3000 : false),
  });
  const finished = data?.state === "DONE";
  useEffect(() => {
    if (!finished) return;
    for (const key of ["dashboard", "review", "dues"]) {
      void client.invalidateQueries({ queryKey: [key] });
    }
  }, [finished, client]);
  return data;
}
