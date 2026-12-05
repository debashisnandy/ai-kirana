/**
 * Storage tests: MemoryStorage + TokenStore contract (guide §7.1).
 * Must never: pass if a missing key returns anything but null.
 */
import { errorMessage } from "./errors";
import { createTokenStore, MemoryStorage, TOKEN_KEY } from "./storage";

// Protects: missing key → null; set overwrites; remove is a safe no-op.
describe("MemoryStorage", () => {
  it.each([
    [
      "missing key returns null",
      async (s: MemoryStorage) => {
        await expect(s.get("nope")).resolves.toBeNull();
      },
    ],
    [
      "set then get round-trips",
      async (s: MemoryStorage) => {
        await s.set("k", "v");
        await expect(s.get("k")).resolves.toBe("v");
        await s.set("k", "v2");
        await expect(s.get("k")).resolves.toBe("v2");
      },
    ],
    [
      "remove deletes; removing again is a no-op",
      async (s: MemoryStorage) => {
        await s.set("k", "v");
        await s.remove("k");
        await expect(s.get("k")).resolves.toBeNull();
        await s.remove("k");
      },
    ],
  ])("%s", async (_name, run) => {
    await run(new MemoryStorage());
  });
});

// Protects: token lives under vbk_token; clear returns to logged-out null.
describe("TokenStore", () => {
  it("stores, reads and clears the token under vbk_token", async () => {
    const storage = new MemoryStorage();
    const tokens = createTokenStore(storage);
    await expect(tokens.getToken()).resolves.toBeNull();
    await tokens.setToken("tok-1");
    await expect(storage.get(TOKEN_KEY)).resolves.toBe("tok-1");
    await expect(tokens.getToken()).resolves.toBe("tok-1");
    await tokens.clearToken();
    await expect(tokens.getToken()).resolves.toBeNull();
  });
});

// Protects: errorMessage shows Error text, else the fallback.
describe("errorMessage", () => {
  it.each([
    [new Error("boom"), "fallback", "boom"],
    ["nope", "fallback", "fallback"],
    [null, "fallback", "fallback"],
  ])("errorMessage(%j) → %s", (input, fallback, want) => {
    expect(errorMessage(input, fallback)).toBe(want);
  });
});
