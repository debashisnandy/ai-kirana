/** Authenticates through Identity Platform and returns a token to exchange for an app session. */
export interface IdentitySignIn {
  /** Opens the Google popup. Rejects with IdentityError only. */
  signIn(): Promise<{ idToken: string }>;
  signInWithPassword(
    email: string,
    password: string,
  ): Promise<{ idToken: string }>;
  /** Ends the Firebase session. Never rejects. */
  signOut(): Promise<void>;
}

/**
 * Why sign-in did not finish:
 * CANCELLED — the owner closed the popup (show nothing);
 * POPUP_BLOCKED — the browser blocked the popup;
 * NOT_CONFIGURED — the build has no Firebase settings;
 * NETWORK — the identity service could not be reached;
 * INVALID_CREDENTIALS — the identity service refused the email and password;
 * FAILED — anything else.
 */
export type IdentityErrorCode =
  | "CANCELLED"
  | "POPUP_BLOCKED"
  | "NOT_CONFIGURED"
  | "NETWORK"
  | "INVALID_CREDENTIALS"
  | "FAILED";

export class IdentityError extends Error {
  code: IdentityErrorCode;
  constructor(code: IdentityErrorCode) {
    // A code, never Firebase's text: it can carry the project's details.
    super(`Sign-in: ${code}`);
    this.name = "IdentityError";
    this.code = code;
  }
}

const FIREBASE_CODES: Record<string, IdentityErrorCode> = {
  "auth/popup-closed-by-user": "CANCELLED",
  "auth/cancelled-popup-request": "CANCELLED",
  "auth/user-cancelled": "CANCELLED",
  "auth/popup-blocked": "POPUP_BLOCKED",
  "auth/network-request-failed": "NETWORK",
  "auth/invalid-api-key": "NOT_CONFIGURED",
  "auth/configuration-not-found": "NOT_CONFIGURED",
  "auth/operation-not-allowed": "NOT_CONFIGURED",
  "auth/unauthorized-domain": "NOT_CONFIGURED",
  "auth/invalid-credential": "INVALID_CREDENTIALS",
  "auth/invalid-email": "INVALID_CREDENTIALS",
  "auth/user-disabled": "INVALID_CREDENTIALS",
  "auth/user-not-found": "INVALID_CREDENTIALS",
  "auth/wrong-password": "INVALID_CREDENTIALS",
};

/** Maps anything a sign-in attempt threw to an IdentityError. */
export function toIdentityError(e: unknown): IdentityError {
  if (e instanceof IdentityError) return e;
  const code = (e as { code?: unknown } | null)?.code;
  return new IdentityError(
    (typeof code === "string" && FIREBASE_CODES[code]) || "FAILED",
  );
}

/** Public Firebase web settings (not secrets: they ship in every page). */
export interface IdentityConfig {
  apiKey: string;
  authDomain: string;
  projectId?: string;
  /** Firebase Auth emulator, e.g. http://localhost:9099 (local stack only). */
  emulatorUrl?: string;
}

export interface IdentityEnv {
  VITE_FIREBASE_API_KEY?: string;
  VITE_FIREBASE_AUTH_DOMAIN?: string;
  VITE_FIREBASE_PROJECT_ID?: string;
  VITE_IDENTITY_EMULATOR_URL?: string;
}

/** Local emulator project (docker-compose identity-emulator). */
export const EMULATOR_PROJECT = "demo-galla";

/**
 * The settings from the build environment, or null when Identity Platform is not configured.
 * With only the emulator URL set, local placeholders are used (the emulator checks neither).
 */
export function identityConfig(env: IdentityEnv): IdentityConfig | null {
  const clean = (v?: string) => v?.trim() || undefined;
  const emulatorUrl = clean(env.VITE_IDENTITY_EMULATOR_URL);
  const projectId = clean(env.VITE_FIREBASE_PROJECT_ID);
  const apiKey = clean(env.VITE_FIREBASE_API_KEY);
  const authDomain = clean(env.VITE_FIREBASE_AUTH_DOMAIN);
  if (emulatorUrl) {
    if (!/^https?:\/\/[^/\s]+\/?$/.test(emulatorUrl)) return null;
    const project = projectId ?? EMULATOR_PROJECT;
    return {
      apiKey: apiKey ?? "local-emulator-key",
      authDomain: authDomain ?? `${project}.firebaseapp.com`,
      projectId: project,
      emulatorUrl: emulatorUrl.replace(/\/$/, ""),
    };
  }
  if (!apiKey || !authDomain) return null;
  return { apiKey, authDomain, ...(projectId ? { projectId } : {}) };
}
