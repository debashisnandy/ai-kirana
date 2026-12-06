/**
 * Expo config. Responsibility: read EXPO_PUBLIC_* env vars ONCE and expose
 * them via `extra` for src/lib/config.ts.
 * Must never: contain business logic, read env elsewhere, or embed secrets
 * (only EXPO_PUBLIC_* values are client-safe).
 */
import type { ExpoConfig } from "expo/config";

/** Typed shape of `extra`; src/lib/config.ts is the only consumer. */
export interface GallaExtra {
  /** Empty = pick the per-platform default in src/lib/config.ts. */
  apiUrl: string;
  shopId: string;
  deviceId: string;
  chunkSeconds: number;
}

const extra: GallaExtra = {
  apiUrl: process.env.EXPO_PUBLIC_GALLA_API_URL ?? "",
  shopId: process.env.EXPO_PUBLIC_GALLA_SHOP_ID ?? "shop-1",
  // Empty = a per-install id derived from "mobile-1" (src/lib/deviceId.ts).
  deviceId: process.env.EXPO_PUBLIC_GALLA_DEVICE_ID ?? "",
  chunkSeconds: Number(process.env.EXPO_PUBLIC_CHUNK_SECONDS ?? 30),
};

const config: ExpoConfig = {
  name: "Galla",
  slug: "voice-book-keeper",
  scheme: "galla",
  version: "1.0.0",
  orientation: "portrait",
  ios: {
    bundleIdentifier: "store.galla.voicebookkeeper",
    supportsTablet: false,
  },
  android: {
    package: "store.galla.voicebookkeeper",
    // Microphone only. Debug builds allow the plain-http local backend.
    permissions: ["android.permission.RECORD_AUDIO"],
  },
  web: { bundler: "metro", output: "single" },
  plugins: [
    "expo-router",
    "expo-font",
    [
      "expo-audio",
      {
        microphonePermission:
          "Galla records the shop counter so khata entries can be written for you to approve.",
        recordAudioAndroid: true,
        // No background recording or playback (README known limits).
        enableBackgroundRecording: false,
        enableBackgroundPlayback: false,
      },
    ],
    "expo-secure-store",
  ],
  experiments: { typedRoutes: true },
  extra,
};

export default config;
