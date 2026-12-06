/**
 * Login screen tests (execution-plan v3 P8, BUG-B3-8). Responsibility: pin
 * Google and password sign-in, the Google "Set up your shop" step,
 * and shop persistence after sign-in.
 * Must never: hit the network or a real Google SDK (client and identity are fakes).
 */
import {
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react-native";
import React from "react";
import { Text } from "react-native";
import Login from "../../app/login";
import {
  IdentityError,
  type IdentitySignIn,
} from "../../src/features/auth/identity/identity";
import { IdentityProvider } from "../../src/features/auth/identity/IdentityProvider";
import { SessionProvider, useSession } from "../../src/features/auth/session";
import { ApiError } from "../../src/lib/api";
import { api } from "../../src/lib/client";
import { LanguageProvider } from "../../src/lib/i18n";
import {
  asyncStorage,
  createShopStore,
  MemoryStorage,
} from "../../src/lib/storage";

const mockReplace = jest.fn();
jest.mock("expo-router", () => ({
  useRouter: () => ({ push: jest.fn(), replace: mockReplace }),
}));

jest.mock("../../src/lib/client", () => ({
  api: {
    healthz: jest.fn(async () => ({
      status: "ok",
      mock: false,
      gemini: "live",
    })),
    signInWithGoogle: jest.fn(),
    signInWithPassword: jest.fn(),
    registerShop: jest.fn(),
    gql: jest.fn(),
    uploadChunk: jest.fn(async () => ({ ok: true, status: 201 })),
  },
  tokenStore: {
    getToken: async () => null,
    setToken: async () => undefined,
    clearToken: async () => undefined,
  },
}));

const signInMock = api.signInWithGoogle as jest.Mock;
const passwordSignInMock = api.signInWithPassword as jest.Mock;
const registerMock = api.registerShop as jest.Mock;

const SHOP = {
  id: "shop-9",
  name: "Rina Store",
  timezone: "Asia/Kolkata",
  preferredLanguage: "bn-IN",
};
const NEW_SHOP = {
  id: "shop-84ca420b4596",
  name: "Das Store",
  timezone: "Asia/Kolkata",
  preferredLanguage: "bn-IN",
};
const SESSION = { token: "tok-9", expiresAt: "x", shop: SHOP };
const NEEDS = {
  status: "NEEDS_REGISTRATION",
  email: "asha@example.test",
  displayName: "Asha Das",
  auth: null,
};

function fakeIdentity(): IdentitySignIn & {
  signIn: jest.Mock;
  signInWithPassword: jest.Mock;
  signOut: jest.Mock;
} {
  return {
    signIn: jest.fn(async () => ({ idToken: "google-id-token-1" })),
    signInWithPassword: jest.fn(async () => ({ idToken: "firebase-id-token" })),
    signOut: jest.fn(async () => undefined),
  };
}

/** A button that logs out, so the test drives logout like the shell does. */
function LogoutButton(): React.JSX.Element {
  const { logout } = useSession();
  return <Text testID="logout" onPress={() => void logout()} />;
}

async function open(
  identity = fakeIdentity(),
  storage = new MemoryStorage(),
): Promise<ReturnType<typeof fakeIdentity>> {
  await render(
    <LanguageProvider storage={storage}>
      <IdentityProvider identity={identity}>
        <SessionProvider>
          <LogoutButton />
          <Login />
        </SessionProvider>
      </IdentityProvider>
    </LanguageProvider>,
  );
  return identity;
}
const press = (id: string) => fireEvent.press(screen.getByTestId(id));
async function toRegister(): Promise<ReturnType<typeof fakeIdentity>> {
  signInMock.mockResolvedValue(NEEDS);
  const identity = await open();
  await press("login-google");
  await screen.findByText("Set up your shop");
  return identity;
}

beforeEach(async () => {
  jest.clearAllMocks();
  await createShopStore(asyncStorage).clearShop();
});

describe("Continue with Google", () => {
  it("offers both sign-in methods with blank credential fields", async () => {
    await open();
    expect(screen.getByTestId("login-google")).toBeTruthy();
    expect(screen.getByTestId("login-email").props.value).toBe("");
    expect(screen.getByTestId("login-password").props.value).toBe("");
    expect(screen.getByTestId("login-password").props.secureTextEntry).toBe(
      true,
    );
  });

  // Protects: Google's token goes to signInWithGoogle; SIGNED_IN opens the shop (BUG-B3-8).
  it("signs in and persists id, name, timezone and language", async () => {
    signInMock.mockResolvedValue({
      status: "SIGNED_IN",
      email: "rina@example.test",
      displayName: "Rina",
      auth: SESSION,
    });
    const identity = await open();
    await press("login-google");
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/(shop)"));
    expect(identity.signIn).toHaveBeenCalledTimes(1);
    expect(signInMock).toHaveBeenCalledWith("google-id-token-1");
    await expect(createShopStore(asyncStorage).loadShop()).resolves.toEqual(
      SHOP,
    );
  });

  // Protects: closing the Google sheet is not an error.
  it("shows nothing when the owner cancels", async () => {
    const identity = fakeIdentity();
    identity.signIn.mockRejectedValue(new IdentityError("CANCELLED"));
    await open(identity);
    await press("login-google");
    await waitFor(() => expect(identity.signIn).toHaveBeenCalled());
    expect(screen.queryByRole("alert")).toBeNull();
    expect(signInMock).not.toHaveBeenCalled();
  });

  // Protects: Play services missing is explained, translated (Bengali).
  it("explains missing Play services in the chosen language", async () => {
    const storage = new MemoryStorage();
    await storage.set("vbk_lang", "bn-IN");
    const identity = fakeIdentity();
    identity.signIn.mockRejectedValue(new IdentityError("PLAY_SERVICES"));
    await open(identity, storage);
    await press("login-google");
    await screen.findByText(
      "এই ফোনে Google Play পরিষেবা নেই বা পুরনো। আপডেট করে আবার চেষ্টা করুন।",
    );
  });

  // Protects: a refused token is shown and the Google session is ended.
  it.each([
    [
      new ApiError("invalid ID token", "UNAUTHENTICATED"),
      "Google sign-in was not accepted. Try again.",
    ],
    [new ApiError("Cannot reach server", "NETWORK"), /Cannot reach the server/],
    [new ApiError("boom", "INTERNAL"), "Sign-in failed. Try again."],
  ])("server error %s", async (err, text) => {
    signInMock.mockRejectedValue(err);
    const identity = await open();
    await press("login-google");
    await screen.findByText(text);
    expect(identity.signOut).toHaveBeenCalled();
    expect(mockReplace).not.toHaveBeenCalled();
  });

  // Protects: a double tap sends one sign-in.
  it("ignores a second tap while busy", async () => {
    let finish: (v: unknown) => void = () => {};
    signInMock.mockReturnValue(new Promise((r) => (finish = r)));
    const identity = await open();
    await press("login-google");
    await waitFor(() => expect(signInMock).toHaveBeenCalledTimes(1));
    await press("login-google");
    expect(identity.signIn).toHaveBeenCalledTimes(1);
    finish({
      status: "SIGNED_IN",
      email: "",
      displayName: null,
      auth: SESSION,
    });
    await waitFor(() => expect(mockReplace).toHaveBeenCalled());
  });

  // Protects: logout ends the Google session too.
  it("logout signs out of Google", async () => {
    const identity = await open();
    await press("logout");
    await waitFor(() => expect(identity.signOut).toHaveBeenCalledTimes(1));
  });
});

describe("Sign in with email and password", () => {
  async function enterCredentials(): Promise<void> {
    await fireEvent.changeText(
      screen.getByTestId("login-email"),
      " judge@example.test ",
    );
    await fireEvent.changeText(
      screen.getByTestId("login-password"),
      " test fixture ",
    );
    await press("login-password-submit");
  }

  it("exchanges only the Identity Platform token and opens the existing shop", async () => {
    passwordSignInMock.mockResolvedValue(SESSION);
    const identity = await open();
    await enterCredentials();
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/(shop)"));
    expect(identity.signInWithPassword).toHaveBeenCalledWith(
      "judge@example.test",
      " test fixture ",
    );
    expect(passwordSignInMock).toHaveBeenCalledWith("firebase-id-token");
    expect(registerMock).not.toHaveBeenCalled();
    await expect(createShopStore(asyncStorage).loadShop()).resolves.toEqual(
      SHOP,
    );
  });

  it("ends the Identity Platform session if the backend refuses the sign-in", async () => {
    passwordSignInMock.mockRejectedValue(
      new ApiError("Unlinked identity", "UNAUTHENTICATED"),
    );
    const identity = await open();
    await enterCredentials();
    await screen.findByText(
      "This account could not sign in. Check your access and try again.",
    );
    expect(identity.signOut).toHaveBeenCalledTimes(1);
    expect(mockReplace).not.toHaveBeenCalled();
    expect(screen.queryByText("Set up your shop")).toBeNull();
  });
});

describe("Set up your shop", () => {
  // Protects: a new Google account gets the form, owner prefilled, nothing stored.
  it("asks a new account for its shop", async () => {
    await toRegister();
    expect(screen.getByText(/asha@example\.test/)).toBeTruthy();
    expect(screen.getByTestId("register-owner-name").props.value).toBe(
      "Asha Das",
    );
    expect(screen.getByTestId("register-timezone").props.value).toBe(
      "Asia/Kolkata",
    );
    expect(mockReplace).not.toHaveBeenCalled();
    await expect(createShopStore(asyncStorage).loadShop()).resolves.toBeNull();
  });

  // Protects: registerShop gets trimmed values; the new shop opens and is persisted.
  it("registers with trimmed values and opens the new shop", async () => {
    registerMock.mockResolvedValue({
      token: "t",
      expiresAt: "x",
      shop: NEW_SHOP,
    });
    await toRegister();
    await fireEvent.changeText(
      screen.getByTestId("register-shop-name"),
      "  Das Store ",
    );
    await fireEvent.changeText(
      screen.getByTestId("register-owner-name"),
      " Asha Das ",
    );
    await fireEvent.press(screen.getByText("বাংলা"));
    await press("register-submit");
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith("/(shop)"));
    expect(registerMock).toHaveBeenCalledWith("google-id-token-1", {
      shopName: "Das Store",
      ownerName: "Asha Das",
      preferredLanguage: "bn-IN",
      timezone: "Asia/Kolkata",
    });
    await expect(createShopStore(asyncStorage).loadShop()).resolves.toEqual(
      NEW_SHOP,
    );
  });

  // Protects: wrong fields are shown on the field and nothing is sent.
  it.each([
    ["register-shop-name", "   ", "Fill this in."],
    ["register-shop-name", "ক".repeat(81), "Use at most 80 characters."],
    ["register-timezone", "Mars/Olympus", /does not know this time zone/],
  ])("%s = %j → error, no call", async (id, value, text) => {
    await toRegister();
    if (id !== "register-shop-name")
      await fireEvent.changeText(screen.getByTestId("register-shop-name"), "S");
    await fireEvent.changeText(screen.getByTestId(id), value);
    await press("register-submit");
    expect(screen.getByText(text)).toBeTruthy();
    expect(registerMock).not.toHaveBeenCalled();
  });

  // Protects: server errors keep the form and explain what happened.
  it.each([
    [
      new ApiError("shopName: required", "BAD_USER_INPUT"),
      "Check the shop details. shopName: required",
    ],
    [
      new ApiError("invalid ID token", "UNAUTHENTICATED"),
      /sign-in has expired/,
    ],
  ])("registerShop error %s", async (err, text) => {
    registerMock.mockRejectedValue(err);
    await toRegister();
    await fireEvent.changeText(screen.getByTestId("register-shop-name"), "S");
    await press("register-submit");
    await screen.findByText(text);
    expect(mockReplace).not.toHaveBeenCalled();
  });

  // Protects: "another account" returns to Google sign-in and ends that session.
  it("goes back and signs out of Google", async () => {
    const identity = await toRegister();
    await press("register-back");
    expect(screen.getByTestId("login-google")).toBeTruthy();
    expect(identity.signOut).toHaveBeenCalledTimes(1);
  });
});
