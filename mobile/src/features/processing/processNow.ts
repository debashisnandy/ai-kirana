/**
 * Process Now. Responsibility: triggerProcessing for the shop-local today,
 * gated on the upload queue, with an honest toast tone per job state.
 * Must never: report success when the mutation fails or the job FAILED,
 * run while recorded chunks are still uploading, or fake a result when
 * the queue has pending chunks.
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

/**
 * Minimal upload-queue seam (guide §4 W5). Contract: `hasPending()` is
 * true while any chunk is queued or uploading. Production code depends
 * only on this shape, never on the concrete `UploadQueue` class, so W3
 * can wire the real queue without changing this module or its callers.
 * Errors: none. Side effects: none.
 */
export interface PendingUploadQueue {
  hasPending(): boolean;
}

/** Toast tones a Process Now outcome may use (Toast component parity). */
export type ProcessToastTone = "success" | "error" | "info";

/**
 * True when Process Now must stay disabled: the queue still holds chunks
 * the server has not stored, so processing now would miss their audio.
 * Contract: a missing queue (W3 not wired yet) is not pending.
 * Errors: none. Side effects: none.
 */
export function isProcessNowDisabled(
  queue: PendingUploadQueue | null | undefined,
): boolean {
  return queue?.hasPending() ?? false;
}

/**
 * Toast tone for a finished trigger's job state (R5). Contract:
 * `DONE` → success, `FAILED` → error, anything else → info. A `FAILED`
 * job therefore never reads as a success. Errors: none. Side effects:
 * none.
 */
export function toastToneForJobState(
  state: string | null | undefined,
): ProcessToastTone {
  if (state === "DONE") return "success";
  if (state === "FAILED") return "error";
  return "info";
}

/**
 * True only for `DONE`, the one state after which the dashboard, review
 * and dues figures may have changed. Errors: none. Side effects: none.
 */
export function shouldInvalidateAfterProcess(
  state: string | null | undefined,
): boolean {
  return state === "DONE";
}

let sharedQueue: PendingUploadQueue | null = null;

/**
 * Wire the app's upload queue into Process Now (W3 seam). W3 must call
 * this exactly once from its queue provider in `app/_layout.tsx` with
 * the single `UploadQueue` instance it creates, e.g.
 * `setProcessNowQueue(queue)`. Contract: passing `null` disconnects the
 * queue (tests, logout teardown). Until W3 calls this, no queue is
 * connected and Process Now is never blocked on pending chunks.
 * Errors: none. Side effects: replaces the shared queue reference.
 */
export function setProcessNowQueue(queue: PendingUploadQueue | null): void {
  sharedQueue = queue;
}

/**
 * The queue W3 connected via `setProcessNowQueue`, or `null` when no
 * queue exists yet. Errors: none. Side effects: none.
 */
export function getProcessNowQueue(): PendingUploadQueue | null {
  return sharedQueue;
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

/** Minimal toast surface `runProcessNow` reports through. */
export interface ProcessNowToast {
  show(message: string, tone?: ProcessToastTone): void;
}

/** Dependencies for one Process Now press (all injected for tests). */
export interface RunProcessNowDeps {
  api: ApiClient;
  shopId: string;
  date: string;
  /**
   * Queue to gate on. Omit to use the shared queue W3 connected via
   * `setProcessNowQueue`; pass `null` to force no gate.
   */
  queue?: PendingUploadQueue | null;
  /** Localised "chunks still uploading" message (key process.pendingUpload). */
  pendingMessage: string;
  /** Localised result message for a returned job (state + job message). */
  resultMessage: (result: TriggerResult) => string;
  /** Localised message for a transport/mutation failure. */
  failedMessage: (errorMessage: string) => string;
  toast: ProcessNowToast;
  /** Seeds the poll with the run the gateway just accepted. */
  onAccepted?: (job: TriggerResult["triggerProcessing"]) => void;
  /** Called only on DONE: invalidate dashboard, review and dues. */
  invalidateOnDone?: () => void;
}

/** What one Process Now press did, for callers and tests. */
export type RunProcessNowOutcome =
  | { kind: "pending" }
  | { kind: "completed"; result: TriggerResult; tone: ProcessToastTone }
  | { kind: "failed"; error: Error };

/**
 * Handle one Process Now press (guide §4 W5). Contract: while the queue
 * has pending chunks, no mutation is sent and an info toast explains
 * why (the press is the disabled action surfacing its reason); otherwise
 * the trigger runs and its toast tone follows `toastToneForJobState`,
 * with the job's own message in the text; `invalidateOnDone` runs only
 * on DONE. A rejected mutation becomes an error toast, never a success.
 * Errors: never throws; failures return `{ kind: "failed" }`.
 * Side effects: at most one GraphQL mutation, one toast, and the DONE
 * invalidation.
 */
export async function runProcessNow(
  deps: RunProcessNowDeps,
): Promise<RunProcessNowOutcome> {
  const queue = deps.queue === undefined ? getProcessNowQueue() : deps.queue;
  if (isProcessNowDisabled(queue)) {
    deps.toast.show(deps.pendingMessage, "info");
    return { kind: "pending" };
  }
  try {
    const result = await processNow(deps.api, deps.shopId, deps.date);
    deps.onAccepted?.(result.triggerProcessing);
    const tone = toastToneForJobState(result.triggerProcessing.state);
    deps.toast.show(deps.resultMessage(result), tone);
    if (shouldInvalidateAfterProcess(result.triggerProcessing.state)) {
      deps.invalidateOnDone?.();
    }
    return { kind: "completed", result, tone };
  } catch (e) {
    const error = e instanceof Error ? e : new Error(String(e));
    deps.toast.show(deps.failedMessage(error.message), "error");
    return { kind: "failed", error };
  }
}
