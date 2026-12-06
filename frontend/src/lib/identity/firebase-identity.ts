import {
  IdentityError,
  toIdentityError,
  type IdentityConfig,
  type IdentitySignIn,
} from "./identity";

type AppModule = typeof import("firebase/app");
type AuthModule = typeof import("firebase/auth");
/** The part of the Firebase SDK this module uses; injected in tests. */
export type FirebaseModules = Pick<AppModule, "initializeApp" | "getApps"> &
  Pick<
    AuthModule,
    | "getAuth"
    | "GoogleAuthProvider"
    | "signInWithPopup"
    | "signInWithEmailAndPassword"
    | "connectAuthEmulator"
    | "signOut"
  >;

/** Loads the SDK on first use, so it stays out of the pages' bundle. */
export async function loadFirebase(): Promise<FirebaseModules> {
  const [app, auth] = await Promise.all([
    import("firebase/app"),
    import("firebase/auth"),
  ]);
  return {
    initializeApp: app.initializeApp,
    getApps: app.getApps,
    getAuth: auth.getAuth,
    GoogleAuthProvider: auth.GoogleAuthProvider,
    signInWithPopup: auth.signInWithPopup,
    signInWithEmailAndPassword: auth.signInWithEmailAndPassword,
    connectAuthEmulator: auth.connectAuthEmulator,
    signOut: auth.signOut,
  };
}

const APP_NAME = "galla";

/**
 * `config` null → every sign-in fails with
 * NOT_CONFIGURED and the SDK is never loaded. The SDK is set up once; a failed load is retried
 * on the next attempt.
 */
export function createFirebaseIdentity(
  config: IdentityConfig | null,
  load: () => Promise<FirebaseModules> = loadFirebase,
): IdentitySignIn {
  type Ready = {
    m: FirebaseModules;
    auth: ReturnType<FirebaseModules["getAuth"]>;
  };
  let ready: Promise<Ready> | null = null;
  const setUp = (cfg: IdentityConfig) =>
    (ready ??= (async () => {
      const m = await load();
      const app =
        m.getApps().find((a) => a.name === APP_NAME) ??
        m.initializeApp(
          {
            apiKey: cfg.apiKey,
            authDomain: cfg.authDomain,
            ...(cfg.projectId ? { projectId: cfg.projectId } : {}),
          },
          APP_NAME,
        );
      const auth = m.getAuth(app);
      if (cfg.emulatorUrl)
        m.connectAuthEmulator(auth, cfg.emulatorUrl, { disableWarnings: true });
      return { m, auth };
    })().catch((e: unknown) => {
      ready = null;
      throw e;
    }));

  return {
    async signIn() {
      if (!config) throw new IdentityError("NOT_CONFIGURED");
      try {
        const { m, auth } = await setUp(config);
        const provider = new m.GoogleAuthProvider();
        // Always offer the account picker: a shared counter PC may hold someone else's.
        provider.setCustomParameters({ prompt: "select_account" });
        const result = await m.signInWithPopup(auth, provider);
        return { idToken: await result.user.getIdToken() };
      } catch (e) {
        throw toIdentityError(e);
      }
    },
    async signInWithPassword(email, password) {
      if (!config) throw new IdentityError("NOT_CONFIGURED");
      try {
        const { m, auth } = await setUp(config);
        const result = await m.signInWithEmailAndPassword(
          auth,
          email,
          password,
        );
        return { idToken: await result.user.getIdToken() };
      } catch (e) {
        throw toIdentityError(e);
      }
    },
    async signOut() {
      if (!ready) return;
      try {
        const { m, auth } = await ready;
        await m.signOut(auth);
      } catch {
        // The app has already cleared or refused its own session.
      }
    },
  };
}
