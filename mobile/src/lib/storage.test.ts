/**
 * Storage tests: MemoryStorage + TokenStore contract (guide §7.1).
 * Must never: pass if a missing key returns anything but null.
 */
import { errorMessage } from "./errors";
import {
  asyncStorage,
  createShopStore,
  createTokenStore,
  MemoryStorage,
  nativeSecureStorage,
  secretStorageFor,
  SHOP_KEY,
  TOKEN_KEY,
} from "./storage";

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

// Protects: the logged-in shop survives a restart (BUG-B3-8); corrupt
// or missing data loads as null, never as a half-built shop.
// Pre-fix createShopStore did not exist, so nothing was persisted.
describe("ShopStore (BUG-B3-8)", () => {
  const shop = {
    id: "shop-1",
    name: "Mondal Store",
    timezone: "Asia/Kolkata",
    preferredLanguage: "bn-IN",
  };

  it("save then load round-trips id, name, timezone and language", async () => {
    const storage = new MemoryStorage();
    const store = createShopStore(storage);
    await expect(store.loadShop()).resolves.toBeNull();
    await store.saveShop(shop);
    await expect(storage.get(SHOP_KEY)).resolves.toContain("shop-1");
    await expect(store.loadShop()).resolves.toEqual(shop);
  });

  it("a shop without a timezone loads without one", async () => {
    const store = createShopStore(new MemoryStorage());
    await store.saveShop({
      id: "shop-2",
      name: "Other Store",
      preferredLanguage: "en-IN",
    });
    await expect(store.loadShop()).resolves.toEqual({
      id: "shop-2",
      name: "Other Store",
      preferredLanguage: "en-IN",
    });
  });

  it("corrupt saved data loads as null instead of throwing", async () => {
    const storage = new MemoryStorage();
    await storage.set(SHOP_KEY, "{not json");
    await expect(createShopStore(storage).loadShop()).resolves.toBeNull();
    await storage.set(SHOP_KEY, JSON.stringify({ id: 7, name: "x" }));
    await expect(createShopStore(storage).loadShop()).resolves.toBeNull();
  });

  it("clearShop removes the saved shop", async () => {
    const store = createShopStore(new MemoryStorage());
    await store.saveShop(shop);
    await store.clearShop();
    await expect(store.loadShop()).resolves.toBeNull();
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

// Protects: web login can store its token (expo-secure-store has no web
// implementation and throws), while native keeps the JWT in SecureStore.
describe("secretStorageFor (token backend per platform)", () => {
  it("uses SecureStore on iOS and Android", () => {
    expect(secretStorageFor("ios")).toBe(nativeSecureStorage);
    expect(secretStorageFor("android")).toBe(nativeSecureStorage);
  });
  it("uses AsyncStorage (localStorage) on web, never SecureStore", () => {
    expect(secretStorageFor("web")).toBe(asyncStorage);
  });
  it("a web token store round-trips the token", async () => {
    const tokens = createTokenStore(secretStorageFor("web"));
    await tokens.setToken("jwt-web");
    expect(await tokens.getToken()).toBe("jwt-web");
    await tokens.clearToken();
    expect(await tokens.getToken()).toBeNull();
  });
});
