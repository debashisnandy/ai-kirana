/**
 * Process Now. Responsibility: triggerProcessing for the shop-local today.
 * Must never: report success when the mutation fails.
 */
import type { ApiClient } from "../../lib/api";
import { OPS } from "../../lib/operations";

/** Trigger result (contract example 04 shape). */
export interface TriggerResult {
  triggerProcessing: {
    id: string;
    state: string;
    stage?: string;
    message?: string;
  };
}

/** Run triggerProcessing(shopId, today). Throws ApiError on failure. */
export async function processNow(
  api: ApiClient,
  shopId: string,
  date: string,
): Promise<TriggerResult> {
  return api.gql<TriggerResult>(OPS.trigger, { shopId, date });
}

/** FAILED-job banner rule (guide §8.2): only state FAILED shows retry. */
export function isFailedJob(state: string | null | undefined): boolean {
  return state === "FAILED";
}
