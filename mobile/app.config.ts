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
  stagingApiUrl?: string;
  deviceId: string;
  chunkSeconds: number;
  /** Identity Platform sign-in settings; public values, never secrets. */
  identity: IdentityExtra;
}

/** Identity Platform settings ("" = not set). */
export interface IdentityExtra {
  firebaseApiKey: string;
  /** Optional API key for native Firebase SDK requests. */
  firebaseNativeApiKey?: string;
  firebaseAuthDomain: string;
  firebaseProjectId: string;
  /** Local stack only: Firebase Auth emulator, e.g. http://localhost:9099. */
  emulatorUrl: string;
  /** Native: OAuth "Web" client id (Google returns an ID token for it). */
  googleWebClientId: string;
  /** iOS: reversed iOS client id, e.g. com.googleusercontent.apps.123-abc. */
  googleIosUrlScheme: string;
  /** Native + emulator: the fake Google account to sign in as. */
  devGoogleEmail: string;
}

const env = (name: string): string => (process.env[name] ?? "").trim();

const extra: GallaExtra = {
  apiUrl:
    (process.env.EXPO_PUBLIC_API_URL ||
      process.env.EXPO_PUBLIC_GALLA_API_URL) ??
    "",
  stagingApiUrl: process.env.EXPO_PUBLIC_STAGING_API_URL,
  // Empty = a per-install id derived from "mobile-1" (src/lib/deviceId.ts).
  deviceId: process.env.EXPO_PUBLIC_GALLA_DEVICE_ID ?? "",
  chunkSeconds: Number(process.env.EXPO_PUBLIC_CHUNK_SECONDS ?? 30),
  identity: {
    firebaseApiKey: env("EXPO_PUBLIC_FIREBASE_API_KEY"),
    firebaseNativeApiKey: env("EXPO_PUBLIC_FIREBASE_NATIVE_API_KEY"),
    firebaseAuthDomain: env("EXPO_PUBLIC_FIREBASE_AUTH_DOMAIN"),
    firebaseProjectId: env("EXPO_PUBLIC_FIREBASE_PROJECT_ID"),
    emulatorUrl: env("EXPO_PUBLIC_IDENTITY_EMULATOR_URL"),
    googleWebClientId: env("EXPO_PUBLIC_GOOGLE_WEB_CLIENT_ID"),
    googleIosUrlScheme: env("EXPO_PUBLIC_GOOGLE_IOS_URL_SCHEME"),
    devGoogleEmail: env("EXPO_PUBLIC_DEV_GOOGLE_EMAIL"),
  },
};

/**
 * Native Google Sign-In config plugin, without Firebase config files: it only adds the iOS URL
 * scheme (the reversed iOS client id), so it is used only when that is set. Android needs no
 * plugin (autolinking). Changing it needs a new dev build.
 */
const googleSignInPlugins: [string, { iosUrlScheme: string }][] = extra.identity
  .googleIosUrlScheme
  ? [
      [
        "@react-native-google-signin/google-signin",
        { iosUrlScheme: extra.identity.googleIosUrlScheme },
      ],
    ]
  : [];

const config: ExpoConfig = {
  name: "Galla AI",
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
    // Native start screen: the binding red of the in-app splash (src/features/auth/Splash.tsx),
    // so the hand-over is seamless. A literal because Expo's config loader cannot import
    // src/design/tokens.ts; Splash.test.tsx pins it to color.binding. No image: the in-app
    // splash shows the logo.
    ["expo-splash-screen", { backgroundColor: "#c8102e" }],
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
    ...googleSignInPlugins,
  ],
  experiments: { typedRoutes: true },
  extra,
};

export default config;
