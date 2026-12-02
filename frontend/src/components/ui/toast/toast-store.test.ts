import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createToastStore } from "./toast-store";

describe("toast store", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());
  it("replaces the same id and keeps at most 3", () => {
    const store = createToastStore();
    store.show({ tone: "info", message: "a", id: "x" });
    store.show({ tone: "success", message: "b", id: "x" });
    store.show({ tone: "info", message: "c" });
    store.show({ tone: "info", message: "d" });
    store.show({ tone: "info", message: "e" });
    const list = store.getSnapshot();
    expect(list).toHaveLength(3);
    expect(list.some((t) => t.message === "b")).toBe(false);
  });
  it("auto-dismisses success after 4s but never errors", () => {
    const store = createToastStore();
    store.show({ tone: "success", message: "ok" });
    store.show({ tone: "error", message: "bad" });
    vi.advanceTimersByTime(4000);
    const list = store.getSnapshot();
    expect(list.find((t) => t.message === "ok")?.closing).toBe(true);
    expect(list.find((t) => t.message === "bad")?.closing).toBeUndefined();
  });
  it("pauses auto-dismiss while paused", () => {
    const store = createToastStore();
    const id = store.show({ tone: "info", message: "hold" });
    store.pause(id);
    vi.advanceTimersByTime(10000);
    expect(store.getSnapshot()[0].closing).toBeUndefined();
    store.resume(id);
    vi.advanceTimersByTime(4000);
    expect(store.getSnapshot()[0].closing).toBe(true);
  });
});
