import { describe, expect, it, vi } from "vitest";
import { afterExit, withListTransition } from "./motion";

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
