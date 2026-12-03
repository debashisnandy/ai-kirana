import { describe, expect, it, vi } from "vitest";
import {
  afterExit,
  withAsyncListTransition,
  withListTransition,
} from "./motion";

describe("withListTransition", () => {
  it("runs the update at once without view transitions", () => {
    const update = vi.fn();
    withListTransition(update);
    expect(update).toHaveBeenCalledOnce();
  });
});
describe("afterExit", () => {
  it("resolves at once for an element with no animations", async () => {
    const el = { getAnimations: () => [] } as unknown as Element;
    await expect(afterExit(el)).resolves.toBeDefined();
  });
});

describe("withAsyncListTransition", () => {
  it("runs the update directly without view-transition support", () => {
    let ran = false;
    withAsyncListTransition(async () => {
      ran = true;
    });
    expect(ran).toBe(true);
  });
  it("hands the update to startViewTransition when supported", () => {
    const seen: unknown[] = [];
    vi.stubGlobal("document", {
      startViewTransition: (cb: () => Promise<unknown>) => seen.push(cb),
    });
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    const update = async () => {};
    withAsyncListTransition(update);
    expect(seen).toEqual([update]);
    vi.unstubAllGlobals();
  });
  it("skips the transition when reduced motion is on", () => {
    const seen: unknown[] = [];
    vi.stubGlobal("document", {
      startViewTransition: (cb: () => Promise<unknown>) => seen.push(cb),
    });
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    let ran = false;
    withAsyncListTransition(async () => {
      ran = true;
    });
    expect(seen).toEqual([]);
    expect(ran).toBe(true);
    vi.unstubAllGlobals();
  });
});
