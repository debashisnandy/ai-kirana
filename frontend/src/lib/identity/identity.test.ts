import { describe, expect, it, vi } from "vitest";
import {
  createFirebaseIdentity,
  type FirebaseModules,
} from "./firebase-identity";
import {
  EMULATOR_PROJECT,
  IdentityError,
  identityConfig,
  toIdentityError,
} from "./identity";

describe("identityConfig", () => {
  it("is null without Firebase settings (sign-in not configured)", () => {
    expect(identityConfig({})).toBeNull();
    expect(identityConfig({ VITE_FIREBASE_API_KEY: "k" })).toBeNull();
    expect(identityConfig({ VITE_FIREBASE_AUTH_DOMAIN: " " })).toBeNull();
  });
  it("reads the cloud settings, trimmed", () => {
    expect(
      identityConfig({
        VITE_FIREBASE_API_KEY: " key ",
        VITE_FIREBASE_AUTH_DOMAIN: "p.firebaseapp.com",
        VITE_FIREBASE_PROJECT_ID: "p",
      }),
    ).toEqual({
      apiKey: "key",
      authDomain: "p.firebaseapp.com",
      projectId: "p",
    });
  });
  it("with the emulator, fills local placeholders for the demo project", () => {
    expect(
      identityConfig({ VITE_IDENTITY_EMULATOR_URL: "http://localhost:9099/" }),
    ).toEqual({
      apiKey: "local-emulator-key",
      authDomain: `${EMULATOR_PROJECT}.firebaseapp.com`,
      projectId: EMULATOR_PROJECT,
      emulatorUrl: "http://localhost:9099",
    });
  });
  it.each(["localhost:9099", "http://h:9/path", "ftp://h:9"])(
    "refuses a malformed emulator URL %s",
    (url) =>
      expect(identityConfig({ VITE_IDENTITY_EMULATOR_URL: url })).toBeNull(),
  );
});

describe("toIdentityError", () => {
  it.each([
    ["auth/popup-closed-by-user", "CANCELLED"],
    ["auth/cancelled-popup-request", "CANCELLED"],
    ["auth/popup-blocked", "POPUP_BLOCKED"],
    ["auth/network-request-failed", "NETWORK"],
    ["auth/unauthorized-domain", "NOT_CONFIGURED"],
    ["auth/invalid-credential", "INVALID_CREDENTIALS"],
    ["auth/user-not-found", "INVALID_CREDENTIALS"],
    ["auth/wrong-password", "INVALID_CREDENTIALS"],
    ["auth/internal-error", "FAILED"],
  ])("maps %s to %s", (code, want) =>
    expect(toIdentityError({ code, message: "secret detail" }).code).toBe(want),
  );
  it("never carries Firebase's message (it can name the project)", () => {
    const e = toIdentityError({ code: "auth/x", message: "project p-123" });
    expect(e.message).not.toContain("p-123");
    expect(toIdentityError(new Error("x")).code).toBe("FAILED");
  });
});

/** Fake Firebase SDK; records what the module does with it. */
function fakeSdk(opts: { popup?: () => Promise<unknown> } = {}) {
  const provider = { setCustomParameters: vi.fn() };
  const auth = { name: "auth" };
  const sdk = {
    getApps: vi.fn(() => [] as { name: string }[]),
    initializeApp: vi.fn((_cfg: unknown, name: string) => ({ name })),
    getAuth: vi.fn(() => auth),
    GoogleAuthProvider: vi.fn(function () {
      return provider;
    }),
    signInWithPopup: vi.fn(
      opts.popup ??
        (async () => ({ user: { getIdToken: async () => "id-token-1" } })),
    ),
    signInWithEmailAndPassword: vi.fn(async () => ({
      user: { getIdToken: async () => "password-id-token" },
    })),
    connectAuthEmulator: vi.fn(),
    signOut: vi.fn(async () => {}),
  };
  return { sdk, provider, auth, modules: sdk as unknown as FirebaseModules };
}
const CLOUD = { apiKey: "k", authDomain: "p.firebaseapp.com", projectId: "p" };

describe("createFirebaseIdentity", () => {
  it("without settings fails NOT_CONFIGURED and never loads the SDK", async () => {
    const load = vi.fn();
    const id = createFirebaseIdentity(null, load);
    await expect(id.signIn()).rejects.toMatchObject({ code: "NOT_CONFIGURED" });
    await expect(
      id.signInWithPassword("test@example.test", "fixture-password"),
    ).rejects.toMatchObject({ code: "NOT_CONFIGURED" });
    await id.signOut();
    expect(load).not.toHaveBeenCalled();
  });
  it("signs in with a Google popup, account picker forced, and returns the ID token", async () => {
    const { sdk, provider, auth, modules } = fakeSdk();
    const id = createFirebaseIdentity(CLOUD, async () => modules);
    expect(await id.signIn()).toEqual({ idToken: "id-token-1" });
    expect(sdk.initializeApp).toHaveBeenCalledWith(CLOUD, "galla");
    expect(provider.setCustomParameters).toHaveBeenCalledWith({
      prompt: "select_account",
    });
    expect(sdk.signInWithPopup).toHaveBeenCalledWith(auth, provider);
    expect(sdk.connectAuthEmulator).not.toHaveBeenCalled();
  });
  it("signs in through Firebase email/password and returns the ID token", async () => {
    const { sdk, auth, modules } = fakeSdk();
    const id = createFirebaseIdentity(CLOUD, async () => modules);
    const email = "test@example.test";
    const password = "fixture-password";
    expect(await id.signInWithPassword(email, password)).toEqual({
      idToken: "password-id-token",
    });
    expect(sdk.signInWithEmailAndPassword).toHaveBeenCalledWith(
      auth,
      email,
      password,
    );
    expect(sdk.signInWithPopup).not.toHaveBeenCalled();
  });
  it("connects the emulator only when configured", async () => {
    const { sdk, auth, modules } = fakeSdk();
    const cfg = identityConfig({
      VITE_IDENTITY_EMULATOR_URL: "http://localhost:9099",
    });
    await createFirebaseIdentity(cfg, async () => modules).signIn();
    expect(sdk.connectAuthEmulator).toHaveBeenCalledWith(
      auth,
      "http://localhost:9099",
      { disableWarnings: true },
    );
  });
  it("sets the SDK up once for many sign-ins, reusing an existing app", async () => {
    const { sdk, modules } = fakeSdk();
    const load = vi.fn(async () => modules);
    const id = createFirebaseIdentity(CLOUD, load);
    await id.signIn();
    await id.signIn();
    expect(load).toHaveBeenCalledTimes(1);
    expect(sdk.initializeApp).toHaveBeenCalledTimes(1);
    sdk.getApps.mockReturnValue([{ name: "galla" }]);
    await createFirebaseIdentity(CLOUD, load).signIn();
    expect(sdk.initializeApp).toHaveBeenCalledTimes(1);
  });
  it("maps a closed popup to CANCELLED", async () => {
    const { modules } = fakeSdk({
      popup: async () => {
        throw { code: "auth/popup-closed-by-user" };
      },
    });
    const err = await createFirebaseIdentity(CLOUD, async () => modules)
      .signIn()
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(IdentityError);
    expect(err).toMatchObject({ code: "CANCELLED" });
  });
  it("retries loading the SDK after a failed load", async () => {
    const { modules } = fakeSdk();
    const load = vi
      .fn<() => Promise<FirebaseModules>>()
      .mockRejectedValueOnce(new Error("chunk load failed"))
      .mockResolvedValue(modules);
    const id = createFirebaseIdentity(CLOUD, load);
    await expect(id.signIn()).rejects.toMatchObject({ code: "FAILED" });
    expect(await id.signIn()).toEqual({ idToken: "id-token-1" });
    expect(load).toHaveBeenCalledTimes(2);
  });
  it("signs out of Firebase after a sign-in, and never rejects", async () => {
    const { sdk, auth, modules } = fakeSdk();
    const id = createFirebaseIdentity(CLOUD, async () => modules);
    await id.signOut();
    expect(sdk.signOut).not.toHaveBeenCalled();
    await id.signIn();
    await id.signOut();
    expect(sdk.signOut).toHaveBeenCalledWith(auth);
    sdk.signOut.mockRejectedValueOnce(new Error("offline"));
    await expect(id.signOut()).resolves.toBeUndefined();
  });
});
