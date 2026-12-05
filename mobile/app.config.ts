/**
 * Expo config. Responsibility: read EXPO_PUBLIC_* env vars ONCE and expose
 * them via `extra` for src/lib/config.ts.
 * Must never: contain business logic, read env elsewhere, or embed secrets
 * (only EXPO_PUBLIC_* values are client-safe).
 */
import type { ExpoConfig } from "expo/config";

/** Typed shape of `extra`; src/lib/config.ts is the only consumer. */
export interface GallaExtra {
  apiUrl: string;
  shopId: string;
  deviceId: string;
  chunkSeconds: number;
}

const extra: GallaExtra = {
  apiUrl: process.env.EXPO_PUBLIC_GALLA_API_URL ?? "http://10.0.2.2:8080",
  shopId: process.env.EXPO_PUBLIC_GALLA_SHOP_ID ?? "shop-1",
  deviceId: process.env.EXPO_PUBLIC_GALLA_DEVICE_ID ?? "mobile-1",
  chunkSeconds: Number(process.env.EXPO_PUBLIC_CHUNK_SECONDS ?? 30),
};

const config: ExpoConfig = {
  name: "Galla",
  slug: "voice-book-keeper",
  scheme: "galla",
  version: "1.0.0",
  orientation: "portrait",
  newArchEnabled: true,
  plugins: ["expo-router", "expo-font", "expo-audio", "expo-secure-store"],
  experiments: { typedRoutes: true },
  extra,
};

export default config;
