/**
 * Identity tests (execution-plan v3 P8). Protects: the platform picks the right Google
 * sign-in (web popup / native module), the emulator path, and the error mapping.
 * Must never: load the real Firebase SDK or the native module (both are injected fakes).
 */
import type { IdentityExtra } from "../../../../app.config";
import {
  createIdentity,
  emulatorGoogleToken,
  firebaseSettings,
  IdentityError,
  toIdentityError,
  type FirebaseModules,
  type NativeGoogle,
} from "./identity";

const NONE: IdentityExtra = {
  firebaseApiKey: "",
  firebaseAuthDomain: "",
  firebaseProjectId: "",
  emulatorUrl: "",
  googleWebClientId: "",
  googleIosUrlScheme: "",
  devGoogleEmail: "",
};
const CLOUD: IdentityExtra = {
  ...NONE,
  firebaseApiKey: "k",
  firebaseAuthDomain: "p.firebaseapp.com",
  firebaseProjectId: "p",
  googleWebClientId: "web-client.apps.googleusercontent.com",
};
const EMULATOR: IdentityExtra = {
  ...NONE,
  emulatorUrl: "http://10.0.2.2:9099",
};

function fakeFirebase() {
  const provider = { setCustomParameters: jest.fn() };
  const auth = { name: "auth" };
  const user = { getIdToken: jest.fn(async () => "firebase-id-token") };
  const GoogleAuthProvider = Object.assign(
    jest.fn(() => provider),
    { credential: jest.fn((idToken: string) => ({ idToken })) },
  );
  const sdk = {
    getApps: jest.fn(() => [] as { name: string }[]),
    initializeApp: jest.fn((_c: unknown, name: string) => ({ name })),
    getAuth: jest.fn(() => auth),
    initializeAuth: jest.fn(() => auth),
    inMemoryPersistence: { type: "NONE" },
    GoogleAuthProvider,
    signInWithPopup: jest.fn(async () => ({ user })),
    signInWithCredential: jest.fn(async () => ({ user })),
    signInWithEmailAndPassword: jest.fn(async () => ({ user })),
    connectAuthEmulator: jest.fn(),
    signOut: jest.fn(async () => undefined),
  };
  return { sdk, auth, provider, modules: sdk as unknown as FirebaseModules };
}
function fakeGoogle(
  signIn: NativeGoogle["signIn"] = async () => ({
    type: "success",
    data: { idToken: "google-id-token" },
  }),
) {
  return {
    configure: jest.fn(),
    hasPlayServices: jest.fn(async () => true),
    signIn: jest.fn(signIn),
    signOut: jest.fn(async () => null),
  };
}

describe("platform selection", () => {
  it.each(["web", "android", "ios"])(
    "%s uses Firebase password sign-in with the platform's API key",
    async (os) => {
      const { sdk, auth, modules } = fakeFirebase();
      const loadNativeGoogle = jest.fn();
      const id = createIdentity({
        os,
        config: {
          ...CLOUD,
          googleWebClientId: "",
          firebaseNativeApiKey: "native-key",
        },
        loadFirebase: async () => modules,
        loadNativeGoogle,
      });
      await expect(
        id.signInWithPassword("judge@example.test", "test fixture"),
      ).resolves.toEqual({
        idToken: "firebase-id-token",
      });
      expect(sdk.initializeApp).toHaveBeenCalledWith(
        expect.objectContaining({
          apiKey: os === "web" ? CLOUD.firebaseApiKey : "native-key",
        }),
        "galla",
      );
      expect(sdk.signInWithEmailAndPassword).toHaveBeenCalledWith(
        auth,
        "judge@example.test",
        "test fixture",
      );
      expect(loadNativeGoogle).not.toHaveBeenCalled();
    },
  );

  // Protects: web uses the Firebase popup and never loads the native module.
  it("web → Firebase popup with the account picker", async () => {
    const { sdk, provider, auth, modules } = fakeFirebase();
    const loadNativeGoogle = jest.fn();
    const id = createIdentity({
      os: "web",
      config: CLOUD,
      loadFirebase: async () => modules,
      loadNativeGoogle,
    });
    await expect(id.signIn()).resolves.toEqual({
      idToken: "firebase-id-token",
    });
    expect(sdk.signInWithPopup).toHaveBeenCalledWith(auth, provider);
    expect(provider.setCustomParameters).toHaveBeenCalledWith({
      prompt: "select_account",
    });
    expect(sdk.getAuth).toHaveBeenCalled();
    expect(loadNativeGoogle).not.toHaveBeenCalled();
  });

  // Protects: android/ios use native Google Sign-In, then Firebase with that credential.
  it.each(["android", "ios"])(
    "%s → native Google Sign-In → Firebase credential",
    async (os) => {
      const { sdk, auth, modules } = fakeFirebase();
      const google = fakeGoogle();
      const id = createIdentity({
        os,
        config: CLOUD,
        loadFirebase: async () => modules,
        loadNativeGoogle: async () => google,
      });
      await expect(id.signIn()).resolves.toEqual({
        idToken: "firebase-id-token",
      });
      expect(google.configure).toHaveBeenCalledWith({
        webClientId: CLOUD.googleWebClientId,
      });
      expect(google.hasPlayServices).toHaveBeenCalledTimes(
        os === "android" ? 1 : 0,
      );
      expect(sdk.GoogleAuthProvider.credential).toHaveBeenCalledWith(
        "google-id-token",
      );
      expect(sdk.signInWithCredential).toHaveBeenCalledWith(auth, {
        idToken: "google-id-token",
      });
      // Nothing persisted on the phone: in-memory auth.
      expect(sdk.initializeAuth).toHaveBeenCalledWith(
        { name: "galla" },
        { persistence: sdk.inMemoryPersistence },
      );
      expect(sdk.signInWithPopup).not.toHaveBeenCalled();
    },
  );

  // Protects: native against the emulator signs in with its fake credential, no Google.
  it("native + emulator → fake Google credential, emulator connected", async () => {
    const { sdk, auth, modules } = fakeFirebase();
    const loadNativeGoogle = jest.fn();
    const id = createIdentity({
      os: "android",
      config: { ...EMULATOR, devGoogleEmail: "Asha@Example.test" },
      loadFirebase: async () => modules,
      loadNativeGoogle,
    });
    await id.signIn();
    expect(loadNativeGoogle).not.toHaveBeenCalled();
    expect(sdk.connectAuthEmulator).toHaveBeenCalledWith(
      auth,
      "http://10.0.2.2:9099",
      { disableWarnings: true },
    );
    expect(sdk.GoogleAuthProvider.credential).toHaveBeenCalledWith(
      emulatorGoogleToken("Asha@Example.test"),
    );
  });
});

describe("failures", () => {
  it("treats Firebase invalid credentials as a sign-in refusal", async () => {
    const { sdk, modules } = fakeFirebase();
    sdk.signInWithEmailAndPassword.mockRejectedValueOnce({
      code: "auth/invalid-credential",
    });
    const id = createIdentity({
      os: "web",
      config: CLOUD,
      loadFirebase: async () => modules,
    });
    await expect(
      id.signInWithPassword("judge@example.test", "test fixture"),
    ).rejects.toMatchObject({
      code: "INVALID_CREDENTIALS",
    });
  });

  // Protects: without settings nothing is loaded and the owner is told.
  it("not configured → NOT_CONFIGURED, no SDK loaded", async () => {
    const loadFirebase = jest.fn();
    const id = createIdentity({ os: "web", config: NONE, loadFirebase });
    await expect(id.signIn()).rejects.toMatchObject({ code: "NOT_CONFIGURED" });
    expect(loadFirebase).not.toHaveBeenCalled();
  });

  it("native without a web client id → NOT_CONFIGURED", async () => {
    const { modules } = fakeFirebase();
    const id = createIdentity({
      os: "android",
      config: { ...CLOUD, googleWebClientId: "" },
      loadFirebase: async () => modules,
      loadNativeGoogle: async () => fakeGoogle(),
    });
    await expect(id.signIn()).rejects.toMatchObject({ code: "NOT_CONFIGURED" });
  });

  // Protects: a cancelled native sign-in is CANCELLED (shown as nothing).
  it.each([
    ["cancelled response", async () => ({ type: "cancelled", data: null })],
    [
      "SIGN_IN_CANCELLED error",
      async () => {
        throw { code: "SIGN_IN_CANCELLED" };
      },
    ],
  ] as const)("native %s → CANCELLED", async (_, signIn) => {
    const { modules } = fakeFirebase();
    const id = createIdentity({
      os: "ios",
      config: CLOUD,
      loadFirebase: async () => modules,
      loadNativeGoogle: async () =>
        fakeGoogle(signIn as unknown as NativeGoogle["signIn"]),
    });
    await expect(id.signIn()).rejects.toMatchObject({ code: "CANCELLED" });
  });

  // Protects: missing Play services is its own error (shown translated).
  it("android without Play services → PLAY_SERVICES", async () => {
    const { modules } = fakeFirebase();
    const google = fakeGoogle();
    google.hasPlayServices.mockRejectedValue({
      code: "PLAY_SERVICES_NOT_AVAILABLE",
    });
    const id = createIdentity({
      os: "android",
      config: CLOUD,
      loadFirebase: async () => modules,
      loadNativeGoogle: async () => google,
    });
    await expect(id.signIn()).rejects.toMatchObject({ code: "PLAY_SERVICES" });
    expect(google.signIn).not.toHaveBeenCalled();
  });

  it("a Google reply without an ID token → NOT_CONFIGURED (wrong web client id)", async () => {
    const { modules } = fakeFirebase();
    const id = createIdentity({
      os: "android",
      config: CLOUD,
      loadFirebase: async () => modules,
      loadNativeGoogle: async () =>
        fakeGoogle(async () => ({ type: "success", data: { idToken: null } })),
    });
    await expect(id.signIn()).rejects.toMatchObject({ code: "NOT_CONFIGURED" });
  });

  it.each([
    ["auth/popup-closed-by-user", "CANCELLED"],
    ["auth/popup-blocked", "POPUP_BLOCKED"],
    ["auth/network-request-failed", "NETWORK"],
    ["DEVELOPER_ERROR", "NOT_CONFIGURED"],
    ["something-else", "FAILED"],
  ])("maps %s to %s, without the SDK's text", (code, want) => {
    const e = toIdentityError({ code, message: "project secret-123" });
    expect(e).toBeInstanceOf(IdentityError);
    expect(e.code).toBe(want);
    expect(e.message).not.toContain("secret-123");
  });
});

describe("sign-out", () => {
  // Protects: logout ends both the Firebase and the native Google session, never throws.
  it("signs out of Firebase and Google; errors are swallowed", async () => {
    const { sdk, auth, modules } = fakeFirebase();
    const google = fakeGoogle();
    const id = createIdentity({
      os: "android",
      config: CLOUD,
      loadFirebase: async () => modules,
      loadNativeGoogle: async () => google,
    });
    await id.signOut();
    expect(sdk.signOut).not.toHaveBeenCalled();
    await id.signIn();
    sdk.signOut.mockRejectedValueOnce(new Error("offline"));
    await expect(id.signOut()).resolves.toBeUndefined();
    expect(sdk.signOut).toHaveBeenCalledWith(auth);
    expect(google.signOut).toHaveBeenCalledTimes(1);
  });
});

describe("settings", () => {
  it("emulator settings fill local placeholders", () => {
    expect(firebaseSettings(EMULATOR)).toEqual({
      apiKey: "local-emulator-key",
      authDomain: "demo-galla.firebaseapp.com",
      projectId: "demo-galla",
      emulatorUrl: "http://10.0.2.2:9099",
    });
    expect(
      firebaseSettings({ ...NONE, emulatorUrl: "10.0.2.2:9099" }),
    ).toBeNull();
    expect(firebaseSettings({ ...NONE, firebaseApiKey: "k" })).toBeNull();
  });

  // Protects: the same email reaches the same emulator account as scripts/dev-signup.sh.
  it("fake credential uses dev-signup.sh's subject rule", () => {
    expect(JSON.parse(emulatorGoogleToken("Owner.1@Example.test"))).toEqual({
      sub: "dev-owner-1-example-test",
      email: "Owner.1@Example.test",
      email_verified: true,
    });
  });
});
