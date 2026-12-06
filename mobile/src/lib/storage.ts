/**
 * Key/value storage. Responsibility: the single Storage interface behind
 * which AsyncStorage (queue index, language, chunk seq) and SecureStore
 * (JWT) hide, so lib logic and tests never touch a native module.
 * Must never: store the JWT in plain AsyncStorage on native (web has
 * no SecureStore; see secretStorageFor), or do network I/O.
 * Guide §1, §7.1; execution-plan §2.1 (I/O behind interfaces).
 */
import AsyncStorage from "@react-native-async-storage/async-storage";
import * as SecureStore from "expo-secure-store";
import { Platform } from "react-native";

/**
 * Async string store. Contract: get returns null for a missing key;
 * set overwrites; remove of a missing key is a no-op. Errors from the
 * backing store propagate (callers decide); never fake a value.
 */
export interface Storage {
  get(key: string): Promise<string | null>;
  set(key: string, value: string): Promise<void>;
  remove(key: string): Promise<void>;
}

/** AsyncStorage-backed store for non-secret values. */
export const asyncStorage: Storage = {
  get: (key) => AsyncStorage.getItem(key),
  set: (key, value) => AsyncStorage.setItem(key, value),
  remove: (key) => AsyncStorage.removeItem(key),
};

/** SecureStore-backed store (Keychain / Keystore) for native secrets. */
export const nativeSecureStorage: Storage = {
  get: (key) => SecureStore.getItemAsync(key),
  set: (key, value) => SecureStore.setItemAsync(key, value),
  remove: (key) => SecureStore.deleteItemAsync(key),
};

/**
 * Secret store for a platform. Input: Platform.OS. Output: SecureStore
 * on iOS/Android; on web, AsyncStorage (window.localStorage) because
 * expo-secure-store has no web implementation and every call throws.
 * The web dashboard keeps the same `vbk_token` in localStorage, so the
 * web build is no less protected than the existing web app. Pure.
 */
export function secretStorageFor(os: string): Storage {
  return os === "web" ? asyncStorage : nativeSecureStorage;
}

/** Secret store (the JWT) for the running platform. Same interface. */
export const secureStorage: Storage = secretStorageFor(Platform.OS);

/** In-memory store for tests and the web token fallback. */
export class MemoryStorage implements Storage {
  private readonly map = new Map<string, string>();

  /** Stored value or null. Side effects: none. */
  async get(key: string): Promise<string | null> {
    return this.map.get(key) ?? null;
  }

  /** Store value. Side effects: mutates this instance only. */
  async set(key: string, value: string): Promise<void> {
    this.map.set(key, value);
  }

  /** Delete key if present. Side effects: mutates this instance only. */
  async remove(key: string): Promise<void> {
    this.map.delete(key);
  }
}

/** Storage key for the JWT (web parity: vbk_token). */
export const TOKEN_KEY = "vbk_token";

/**
 * Token store over any Storage. Contract: getToken returns null when
 * logged out; clearToken removes the key. Errors propagate.
 */
export interface TokenStore {
  getToken(): Promise<string | null>;
  setToken(token: string): Promise<void>;
  clearToken(): Promise<void>;
}

/** Build a TokenStore on the given backend (SecureStore on device). */
export function createTokenStore(storage: Storage): TokenStore {
  return {
    getToken: () => storage.get(TOKEN_KEY),
    setToken: (token) => storage.set(TOKEN_KEY, token),
    clearToken: () => storage.remove(TOKEN_KEY),
  };
}

/** Storage key for the logged-in shop (non-secret, AsyncStorage). */
export const SHOP_KEY = "vbk_shop";

/**
 * Shop summary persisted across app restarts (BUG-B3-8).
 * `timezone` is present only when the login payload carried one.
 */
export interface PersistedShop {
  id: string;
  name: string;
  preferredLanguage: string;
  timezone?: string;
}

/**
 * Shop store over any Storage. Contract: loadShop returns null for a
 * missing or corrupt value (never a half-built shop, never throws on
 * bad JSON); saveShop overwrites; clearShop removes. Storage backend
 * errors propagate. Side effects: writes under {@link SHOP_KEY} only.
 */
export interface ShopStore {
  saveShop(shop: PersistedShop): Promise<void>;
  loadShop(): Promise<PersistedShop | null>;
  clearShop(): Promise<void>;
}

/** Build a ShopStore on the given backend (AsyncStorage in the app). */
export function createShopStore(storage: Storage): ShopStore {
  return {
    async saveShop(shop: PersistedShop): Promise<void> {
      const saved: PersistedShop = {
        id: shop.id,
        name: shop.name,
        preferredLanguage: shop.preferredLanguage,
        ...(shop.timezone ? { timezone: shop.timezone } : {}),
      };
      await storage.set(SHOP_KEY, JSON.stringify(saved));
    },
    async loadShop(): Promise<PersistedShop | null> {
      const raw = await storage.get(SHOP_KEY);
      if (!raw) return null;
      try {
        const parsed = JSON.parse(raw) as Partial<PersistedShop> | null;
        if (
          !parsed ||
          typeof parsed.id !== "string" ||
          !parsed.id ||
          typeof parsed.name !== "string" ||
          typeof parsed.preferredLanguage !== "string"
        )
          return null;
        return {
          id: parsed.id,
          name: parsed.name,
          preferredLanguage: parsed.preferredLanguage,
          ...(typeof parsed.timezone === "string" && parsed.timezone
            ? { timezone: parsed.timezone }
            : {}),
        };
      } catch {
        return null;
      }
    },
    clearShop: () => storage.remove(SHOP_KEY),
  };
}
