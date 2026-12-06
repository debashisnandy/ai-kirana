/**
 * Typed app config. Responsibility: the ONLY reader of
 * `Constants.expoConfig.extra` (populated once by app.config.ts).
 * Must never: read process.env, or be imported before app.config is loaded.
 */
import Constants from "expo-constants";
import { Platform } from "react-native";
import type { GallaExtra, IdentityExtra } from "../../app.config";
import { clampChunkSec } from "./helpers";

/** Immutable runtime config for the data layer. */
export interface AppConfig {
  apiUrl: string;
  /** Base device id (EXPO_PUBLIC_GALLA_DEVICE_ID, default "mobile-1"). */
  deviceId: string;
  /**
   * True when EXPO_PUBLIC_GALLA_DEVICE_ID was set: send deviceId as-is.
   * Otherwise each install derives its own stored id from it
   * (lib/deviceId), so installs never share a chunk sequence.
   */
  deviceIdFixed: boolean;
  chunkSeconds: number;
  /** Identity Platform sign-in settings (empty strings when not set). */
  identity: IdentityExtra;
}

/** Emulator project of the local stack (docker-compose identity-emulator). */
export const EMULATOR_PROJECT = "demo-galla";

const NO_IDENTITY: IdentityExtra = {
  firebaseApiKey: "",
  firebaseNativeApiKey: "",
  firebaseAuthDomain: "",
  firebaseProjectId: "",
  emulatorUrl: "",
  googleWebClientId: "",
  googleIosUrlScheme: "",
  devGoogleEmail: "",
};

const extra = (Constants.expoConfig?.extra ?? {}) as Partial<GallaExtra>;

/** Backend port of the local docker-compose stack. */
const LOCAL_BACKEND_PORT = 8080;

/**
 * Default backend URL when EXPO_PUBLIC_GALLA_API_URL is not set.
 * Inputs: platform OS and, on web, the page's hostname. Output: URL.
 * Android emulator reaches the host as 10.0.2.2; the iOS simulator
 * shares the host's network, so localhost; the web build talks to the
 * backend on the host that served the page (localhost or a LAN IP).
 * A physical phone needs EXPO_PUBLIC_GALLA_API_URL (the host's LAN IP).
 * Pure; side effects: none.
 */
export function defaultApiUrl(os: string, webHostname?: string): string {
  if (os === "android") return `http://10.0.2.2:${LOCAL_BACKEND_PORT}`;
  if (os === "web" && webHostname)
    return `http://${webHostname}:${LOCAL_BACKEND_PORT}`;
  return `http://localhost:${LOCAL_BACKEND_PORT}`;
}

/** Page hostname on web; undefined on native. */
function webHostname(): string | undefined {
  const loc = (globalThis as { location?: { hostname?: string } }).location;
  return loc?.hostname || undefined;
}

/**
 * Singleton config; defaults mirror app.config.ts and .env.example.
 * chunkSeconds is clamped to 30–60 here (guide §7.3) so an invalid
 * EXPO_PUBLIC_CHUNK_SECONDS can never reach the recorder (BUG-B1-2).
 */
const hostname = Platform.OS === "web" ? webHostname() : undefined;
const stagingHostname = extra.stagingApiUrl
  ? new URL(extra.stagingApiUrl).hostname.replace(/^api-staging\./, "")
  : undefined;
const stagingUrl =
  stagingHostname && hostname === `m-staging.${stagingHostname}`
    ? extra.stagingApiUrl
    : undefined;

export const config: AppConfig = {
  apiUrl: stagingUrl || extra.apiUrl || defaultApiUrl(Platform.OS, hostname),
  deviceId: extra.deviceId || "mobile-1",
  deviceIdFixed: !!extra.deviceId,
  chunkSeconds: clampChunkSec(extra.chunkSeconds ?? 30),
  identity: { ...NO_IDENTITY, ...(extra.identity ?? {}) },
};
