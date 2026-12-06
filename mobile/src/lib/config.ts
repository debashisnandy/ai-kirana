/**
 * Typed app config. Responsibility: the ONLY reader of
 * `Constants.expoConfig.extra` (populated once by app.config.ts).
 * Must never: read process.env, or be imported before app.config is loaded.
 */
import Constants from "expo-constants";
import type { GallaExtra } from "../../app.config";
import { clampChunkSec } from "./helpers";

/** Immutable runtime config for the data layer. */
export interface AppConfig {
  apiUrl: string;
  shopId: string;
  deviceId: string;
  chunkSeconds: number;
}

const extra = (Constants.expoConfig?.extra ?? {}) as Partial<GallaExtra>;

/**
 * Singleton config; defaults mirror app.config.ts and .env.example.
 * chunkSeconds is clamped to 30–60 here (guide §7.3) so an invalid
 * EXPO_PUBLIC_CHUNK_SECONDS can never reach the recorder (BUG-B1-2).
 */
export const config: AppConfig = {
  apiUrl: extra.apiUrl ?? "http://10.0.2.2:8080",
  shopId: extra.shopId ?? "shop-1",
  deviceId: extra.deviceId ?? "mobile-1",
  chunkSeconds: clampChunkSec(extra.chunkSeconds ?? 30),
};
