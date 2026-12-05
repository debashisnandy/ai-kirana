/**
 * Typed app config. Responsibility: the ONLY reader of
 * `Constants.expoConfig.extra` (populated once by app.config.ts).
 * Must never: read process.env, or be imported before app.config is loaded.
 */
import Constants from "expo-constants";
import type { GallaExtra } from "../../app.config";

/** Immutable runtime config for the data layer. */
export interface AppConfig {
  apiUrl: string;
  shopId: string;
  deviceId: string;
  chunkSeconds: number;
}

const extra = (Constants.expoConfig?.extra ?? {}) as Partial<GallaExtra>;

/** Singleton config; defaults mirror app.config.ts and .env.example. */
export const config: AppConfig = {
  apiUrl: extra.apiUrl ?? "http://10.0.2.2:8080",
  shopId: extra.shopId ?? "shop-1",
  deviceId: extra.deviceId ?? "mobile-1",
  chunkSeconds: extra.chunkSeconds ?? 30,
};
