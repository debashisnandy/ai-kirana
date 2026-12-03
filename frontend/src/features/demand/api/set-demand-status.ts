import { useMutation, useQueryClient } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useSession } from "@/lib/session/session-context";
import type { DemandSignal } from "@/lib/types";

export interface StatusChange {
  id: string;
  status: DemandSignal["status"];
}

/**
 * Saves an item's status (Mark Ordered = FULFILLED, Undo = OPEN). The board
 * changes only after the server agrees. Callbacks belong to the hook, never to
 * mutate(): per-call callbacks are dropped when another call starts.
 */
export function useSetDemandStatus(
  onError: (error: Error, change: StatusChange) => void,
  onSuccess: (change: StatusChange) => void,
) {
  const { shop } = useSession();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, status }: StatusChange) =>
      gql(OPS.setDemandStatus, { id, status }),
    onSuccess: (_, change) => {
      queryClient.setQueriesData<DemandSignal[]>(
        { queryKey: ["demand", shop.id] },
        (rows) =>
          rows?.map((r) =>
            r.id === change.id ? { ...r, status: change.status } : r,
          ),
      );
      // The dashboard's To restock list shows open items only.
      void queryClient.invalidateQueries({ queryKey: ["dashboard", shop.id] });
      onSuccess(change);
    },
    onError,
  });
}
