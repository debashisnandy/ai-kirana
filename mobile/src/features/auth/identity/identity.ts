/**
 * Owner sign-in through Identity Platform. Password sign-in uses the Firebase JS SDK on
 * every platform. Google sign-in uses:
 *   - web: Firebase JS SDK popup (signInWithPopup);
 *   - android/ios: native Google Sign-In → Google ID token → Firebase signInWithCredential;
 *   - with the local emulator, native signs in with the emulator's fake Google credential.
 * The backend exchanges the Identity Platform ID token for an app session.
 * Must never: keep or log a token, show an error for a cancelled sign-in, or load the
 * Firebase / Google SDKs before the first sign-in (tests inject them).
 */
import type { IdentityExtra } from "../../../../app.config";
import { EMULATOR_PROJECT } from "../../../lib/config";

/** Authenticates an owner and returns an Identity Platform ID token. */
export interface IdentitySignIn {
  /** Opens Google sign-in. Rejects with IdentityError only. */
  signIn(): Promise<{ idToken: string }>;
  signInWithPassword(
    email: string,
    password: string,
  ): Promise<{ idToken: string }>;
  /** Ends the Google and Firebase sessions. Never rejects. */
  signOut(): Promise<void>;
}

/**
 * Why sign-in did not finish: CANCELLED (show nothing), POPUP_BLOCKED (web),
 * PLAY_SERVICES (Android: Google Play services missing or old), NOT_CONFIGURED,
 * INVALID_CREDENTIALS, NETWORK, FAILED.
 */
export type IdentityErrorCode =
  | "CANCELLED"
  | "POPUP_BLOCKED"
  | "PLAY_SERVICES"
  | "NOT_CONFIGURED"
  | "INVALID_CREDENTIALS"
  | "NETWORK"
  | "FAILED";

/** A failed sign-in. The message is the code only: SDK text can name the project. */
export class IdentityError extends Error {
  code: IdentityErrorCode;
  constructor(code: IdentityErrorCode) {
    super(`Sign-in: ${code}`);
    this.name = "IdentityError";
    this.code = code;
  }
}

const CODES: Record<string, IdentityErrorCode> = {
  // Firebase Auth
  "auth/popup-closed-by-user": "CANCELLED",
  "auth/cancelled-popup-request": "CANCELLED",
  "auth/user-cancelled": "CANCELLED",
  "auth/popup-blocked": "POPUP_BLOCKED",
  "auth/network-request-failed": "NETWORK",
  "auth/invalid-api-key": "NOT_CONFIGURED",
  "auth/app-not-authorized": "NOT_CONFIGURED",
  "auth/configuration-not-found": "NOT_CONFIGURED",
  "auth/operation-not-allowed": "NOT_CONFIGURED",
  "auth/unauthorized-domain": "NOT_CONFIGURED",
  "auth/invalid-credential": "NOT_CONFIGURED",
  // @react-native-google-signin (statusCodes values)
  SIGN_IN_CANCELLED: "CANCELLED",
  IN_PROGRESS: "CANCELLED",
  PLAY_SERVICES_NOT_AVAILABLE: "PLAY_SERVICES",
  DEVELOPER_ERROR: "NOT_CONFIGURED",
  "10": "NOT_CONFIGURED",
  "7": "NETWORK",
  "12501": "CANCELLED",
};

/** Maps anything a sign-in attempt threw to an IdentityError. */
export function toIdentityError(e: unknown): IdentityError {
  if (e instanceof IdentityError) return e;
  const code = (e as { code?: unknown } | null)?.code;
  const key = typeof code === "number" ? String(code) : code;
  return new IdentityError((typeof key === "string" && CODES[key]) || "FAILED");
}

function toPasswordError(e: unknown): IdentityError {
  switch ((e as { code?: unknown } | null)?.code) {
    case "auth/invalid-credential":
    case "auth/invalid-email":
    case "auth/wrong-password":
    case "auth/user-not-found":
    case "auth/user-disabled":
      return new IdentityError("INVALID_CREDENTIALS");
    default:
      return toIdentityError(e);
  }
}

type AppModule = typeof import("firebase/app");
type AuthModule = typeof import("firebase/auth");
/** The part of the Firebase SDK used here; injected in tests. */
export type FirebaseModules = Pick<AppModule, "initializeApp" | "getApps"> &
  Pick<
    AuthModule,
    | "getAuth"
    | "initializeAuth"
    | "inMemoryPersistence"
    | "GoogleAuthProvider"
    | "signInWithPopup"
    | "signInWithCredential"
    | "signInWithEmailAndPassword"
    | "connectAuthEmulator"
    | "signOut"
  >;

/** The part of @react-native-google-signin used here; injected in tests. */
export interface NativeGoogle {
  configure(options: { webClientId: string }): void;
  hasPlayServices(options: {
    showPlayServicesUpdateDialog: boolean;
  }): Promise<boolean>;
  signIn(): Promise<
    | { type: "success"; data: { idToken: string | null } }
    | { type: "cancelled"; data: null }
  >;
  signOut(): Promise<unknown>;
}

/** Loads the Firebase SDK on first use. */
export async function loadFirebase(): Promise<FirebaseModules> {
  const [app, auth] = await Promise.all([
    import("firebase/app"),
    import("firebase/auth"),
  ]);
  return {
    initializeApp: app.initializeApp,
    getApps: app.getApps,
    getAuth: auth.getAuth,
    initializeAuth: auth.initializeAuth,
    inMemoryPersistence: auth.inMemoryPersistence,
    GoogleAuthProvider: auth.GoogleAuthProvider,
    signInWithPopup: auth.signInWithPopup,
    signInWithCredential: auth.signInWithCredential,
    signInWithEmailAndPassword: auth.signInWithEmailAndPassword,
    connectAuthEmulator: auth.connectAuthEmulator,
    signOut: auth.signOut,
  };
}

/** Loads the native Google Sign-In module on first use (absent from old dev builds). */
export async function loadNativeGoogle(): Promise<NativeGoogle> {
  const m = await import("@react-native-google-signin/google-signin");
  return m.GoogleSignin as unknown as NativeGoogle;
}

export interface IdentityDeps {
  /** Platform.OS: "web" uses the popup, anything else the native module. */
  os: string;
  config: IdentityExtra;
  loadFirebase?: () => Promise<FirebaseModules>;
  loadNativeGoogle?: () => Promise<NativeGoogle>;
}

const APP_NAME = "galla";
const DEV_EMAIL = "dev-owner@example.test";

/**
 * Firebase settings, or null when Identity Platform is not configured. With only the
 * emulator set, local placeholders are used (the emulator checks neither).
 */
export function firebaseSettings(
  c: IdentityExtra,
  native = false,
): {
  apiKey: string;
  authDomain: string;
  projectId?: string;
  emulatorUrl?: string;
} | null {
  if (c.emulatorUrl) {
    if (!/^https?:\/\/[^/\s]+\/?$/.test(c.emulatorUrl)) return null;
    const project = c.firebaseProjectId || EMULATOR_PROJECT;
    return {
      apiKey: c.firebaseApiKey || "local-emulator-key",
      authDomain: c.firebaseAuthDomain || `${project}.firebaseapp.com`,
      projectId: project,
      emulatorUrl: c.emulatorUrl.replace(/\/$/, ""),
    };
  }
  const apiKey = (native && c.firebaseNativeApiKey) || c.firebaseApiKey;
  if (!apiKey || !c.firebaseAuthDomain) return null;
  return {
    apiKey,
    authDomain: c.firebaseAuthDomain,
    ...(c.firebaseProjectId ? { projectId: c.firebaseProjectId } : {}),
  };
}

/**
 * The emulator's fake Google credential for `email` (an unsigned token the emulator
 * accepts; the same subject per email as scripts/dev-signup.sh, so both reach one account).
 */
export function emulatorGoogleToken(email: string): string {
  const sub =
    "dev-" +
    [...email.toLowerCase()]
      .map((c) => (/[a-z0-9]/.test(c) ? c : "-"))
      .join("")
      .slice(0, 60);
  return JSON.stringify({ sub, email, email_verified: true });
}

/** Identity Platform for this platform. The SDKs load on first sign-in. */
export function createIdentity(deps: IdentityDeps): IdentitySignIn {
  const native = deps.os !== "web";
  const settings = firebaseSettings(deps.config, native);
  const load = deps.loadFirebase ?? loadFirebase;
  const loadGoogle = deps.loadNativeGoogle ?? loadNativeGoogle;
  type Ready = {
    m: FirebaseModules;
    auth: ReturnType<FirebaseModules["getAuth"]>;
  };
  let ready: Promise<Ready> | null = null;
  let google: NativeGoogle | null = null;

  const setUp = (s: NonNullable<typeof settings>) =>
    (ready ??= (async () => {
      const m = await load();
      const existing = m.getApps().find((a) => a.name === APP_NAME);
      const app =
        existing ??
        m.initializeApp(
          {
            apiKey: s.apiKey,
            authDomain: s.authDomain,
            ...(s.projectId ? { projectId: s.projectId } : {}),
          },
          APP_NAME,
        );
      // Native: the token is used once, so nothing is persisted on the phone.
      const auth =
        native && !existing
          ? m.initializeAuth(app, { persistence: m.inMemoryPersistence })
          : m.getAuth(app);
      if (s.emulatorUrl)
        m.connectAuthEmulator(auth, s.emulatorUrl, { disableWarnings: true });
      return { m, auth };
    })().catch((e: unknown) => {
      ready = null;
      throw e;
    }));

  async function googleIdToken(): Promise<string> {
    const {
      googleWebClientId: webClientId,
      emulatorUrl,
      devGoogleEmail,
    } = deps.config;
    if (emulatorUrl) return emulatorGoogleToken(devGoogleEmail || DEV_EMAIL);
    if (!webClientId) throw new IdentityError("NOT_CONFIGURED");
    google ??= await loadGoogle();
    google.configure({ webClientId });
    if (deps.os === "android")
      await google.hasPlayServices({ showPlayServicesUpdateDialog: true });
    const res = await google.signIn();
    if (res.type !== "success") throw new IdentityError("CANCELLED");
    if (!res.data.idToken) throw new IdentityError("NOT_CONFIGURED");
    return res.data.idToken;
  }

  return {
    async signIn() {
      if (!settings) throw new IdentityError("NOT_CONFIGURED");
      try {
        if (!native) {
          const { m, auth } = await setUp(settings);
          const provider = new m.GoogleAuthProvider();
          // Always offer the account picker: a shared counter phone may hold another account.
          provider.setCustomParameters({ prompt: "select_account" });
          const r = await m.signInWithPopup(auth, provider);
          return { idToken: await r.user.getIdToken() };
        }
        const googleToken = await googleIdToken();
        const { m, auth } = await setUp(settings);
        const r = await m.signInWithCredential(
          auth,
          m.GoogleAuthProvider.credential(googleToken),
        );
        return { idToken: await r.user.getIdToken() };
      } catch (e) {
        throw toIdentityError(e);
      }
    },
    async signInWithPassword(email, password) {
      if (!settings) throw new IdentityError("NOT_CONFIGURED");
      try {
        const { m, auth } = await setUp(settings);
        const { user } = await m.signInWithEmailAndPassword(
          auth,
          email,
          password,
        );
        return { idToken: await user.getIdToken() };
      } catch (e) {
        throw toPasswordError(e);
      }
    },
    async signOut() {
      const g = google;
      await Promise.all([
        (async () => {
          if (!ready) return;
          const { m, auth } = await ready;
          await m.signOut(auth);
        })().catch(() => undefined),
        // Next time the account picker shows again instead of reusing this account.
        g?.signOut().catch(() => undefined),
      ]);
    },
  };
}
