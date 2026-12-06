/**
 * Process Now W5 tests (guide §4 W5, BUG-B3-3). Responsibility: pin the
 * pending-queue gate, the per-state toast tone, and DONE invalidation.
 * Must never: hit the network (FakeApiClient only).
 */
import { FakeApiClient } from "../../testing/fakes";
import { OPS } from "../../lib/operations";
import {
  getProcessNowQueue,
  isProcessNowDisabled,
  runProcessNow,
  setProcessNowQueue,
  shouldInvalidateAfterProcess,
  toastToneForJobState,
  type PendingUploadQueue,
  type ProcessToastTone,
  type TriggerResult,
} from "./processNow";

function fakeQueue(pending: boolean): PendingUploadQueue {
  return { hasPending: () => pending };
}

function fakeToast(): {
  calls: { message: string; tone?: ProcessToastTone }[];
  show: (message: string, tone?: ProcessToastTone) => void;
} {
  const calls: { message: string; tone?: ProcessToastTone }[] = [];
  return {
    calls,
    show: (message, tone) => {
      calls.push({ message, tone });
    },
  };
}

function apiReturning(result: TriggerResult): FakeApiClient {
  const api = new FakeApiClient();
  api.gqlResult = result;
  return api;
}

const baseDeps = {
  shopId: "shop-1",
  date: "2026-12-06",
  pendingMessage: "Chunks are still uploading",
  resultMessage: (r: TriggerResult) =>
    `Processing ${r.triggerProcessing.state}: ${r.triggerProcessing.message ?? ""}`,
  failedMessage: (error: string) => `Process Now failed: ${error}`,
};

afterEach(() => {
  setProcessNowQueue(null);
});

describe("Process Now pending gate (W5)", () => {
  it("is disabled while the queue has pending chunks", () => {
    expect(isProcessNowDisabled(fakeQueue(true))).toBe(true);
    expect(isProcessNowDisabled(fakeQueue(false))).toBe(false);
  });

  it("is not disabled when no queue is connected yet", () => {
    expect(isProcessNowDisabled(null)).toBe(false);
    expect(isProcessNowDisabled(undefined)).toBe(false);
  });

  it("pressing while pending shows an info toast and sends no mutation", async () => {
    const api = apiReturning({
      triggerProcessing: { id: "j1", state: "DONE", message: "ok" },
    });
    const toast = fakeToast();
    const outcome = await runProcessNow({
      ...baseDeps,
      api,
      queue: fakeQueue(true),
      toast,
    });
    expect(outcome.kind).toBe("pending");
    expect(api.gqlCalls).toEqual([]);
    expect(toast.calls).toEqual([
      { message: "Chunks are still uploading", tone: "info" },
    ]);
  });

  it("uses the shared queue W3 connects when no queue is passed", async () => {
    setProcessNowQueue(fakeQueue(true));
    expect(getProcessNowQueue()?.hasPending()).toBe(true);
    const api = apiReturning({
      triggerProcessing: { id: "j1", state: "DONE", message: "ok" },
    });
    const toast = fakeToast();
    const outcome = await runProcessNow({ ...baseDeps, api, toast });
    expect(outcome.kind).toBe("pending");
    expect(api.gqlCalls).toEqual([]);
  });
});

describe("Process Now toast tone (W5, R5)", () => {
  it("maps DONE to success, FAILED to error, anything else to info", () => {
    expect(toastToneForJobState("DONE")).toBe("success");
    expect(toastToneForJobState("FAILED")).toBe("error");
    expect(toastToneForJobState("RUNNING")).toBe("info");
    expect(toastToneForJobState(null)).toBe("info");
  });

  it("FAILED shows an error toast with the job message, never success", async () => {
    const api = apiReturning({
      triggerProcessing: {
        id: "j2",
        state: "FAILED",
        message: "STT unavailable",
      },
    });
    const toast = fakeToast();
    const invalidateOnDone = jest.fn();
    const outcome = await runProcessNow({
      ...baseDeps,
      api,
      queue: fakeQueue(false),
      toast,
      invalidateOnDone,
    });
    expect(outcome).toEqual({
      kind: "completed",
      result: {
        triggerProcessing: {
          id: "j2",
          state: "FAILED",
          message: "STT unavailable",
        },
      },
      tone: "error",
    });
    expect(toast.calls).toEqual([
      { message: "Processing FAILED: STT unavailable", tone: "error" },
    ]);
    expect(invalidateOnDone).not.toHaveBeenCalled();
    expect(api.gqlCalls).toEqual([
      {
        query: OPS.trigger,
        variables: { shopId: "shop-1", date: "2026-12-06" },
      },
    ]);
  });

  it("a non-DONE non-FAILED state shows an info toast", async () => {
    const api = apiReturning({
      triggerProcessing: { id: "j3", state: "RUNNING", message: "working" },
    });
    const toast = fakeToast();
    const outcome = await runProcessNow({
      ...baseDeps,
      api,
      queue: fakeQueue(false),
      toast,
    });
    expect(outcome.kind).toBe("completed");
    expect(toast.calls).toEqual([
      { message: "Processing RUNNING: working", tone: "info" },
    ]);
  });

  it("a failed mutation shows an error toast, never success", async () => {
    const api = new FakeApiClient();
    api.gqlError = new Error("server down");
    const toast = fakeToast();
    const outcome = await runProcessNow({
      ...baseDeps,
      api,
      queue: fakeQueue(false),
      toast,
    });
    expect(outcome.kind).toBe("failed");
    expect(toast.calls).toEqual([
      { message: "Process Now failed: server down", tone: "error" },
    ]);
  });
});

describe("Process Now DONE invalidation (W5)", () => {
  it("DONE shows success and invalidates dashboard, review and dues", async () => {
    const api = apiReturning({
      triggerProcessing: { id: "j4", state: "DONE", message: "ok" },
    });
    const toast = fakeToast();
    const invalidateOnDone = jest.fn();
    const outcome = await runProcessNow({
      ...baseDeps,
      api,
      queue: fakeQueue(false),
      toast,
      invalidateOnDone,
    });
    expect(outcome.kind).toBe("completed");
    expect(toast.calls).toEqual([
      { message: "Processing DONE: ok", tone: "success" },
    ]);
    expect(invalidateOnDone).toHaveBeenCalledTimes(1);
  });

  it("only DONE invalidates", () => {
    expect(shouldInvalidateAfterProcess("DONE")).toBe(true);
    expect(shouldInvalidateAfterProcess("FAILED")).toBe(false);
    expect(shouldInvalidateAfterProcess("RUNNING")).toBe(false);
    expect(shouldInvalidateAfterProcess(undefined)).toBe(false);
  });
});
