/**
 * Key/value storage. Responsibility: the single Storage interface behind
 * which AsyncStorage (queue index, language, chunk seq) and SecureStore
 * (JWT) hide, so lib logic and tests never touch a native module.
 * Must never: store the JWT in plain AsyncStorage, or do network I/O.
 * Guide §1, §7.1; execution-plan §2.1 (I/O behind interfaces).
 */
import AsyncStorage from "@react-native-async-storage/async-storage";
import * as SecureStore from "expo-secure-store";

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

/** SecureStore-backed store for secrets (the JWT). Same interface. */
export const secureStorage: Storage = {
  get: (key) => SecureStore.getItemAsync(key),
  set: (key, value) => SecureStore.setItemAsync(key, value),
  remove: (key) => SecureStore.deleteItemAsync(key),
};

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
