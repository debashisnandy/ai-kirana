import { vi, type Mock } from "vitest";
import {
  IdentityError,
  type IdentityErrorCode,
  type IdentitySignIn,
} from "@/lib/identity/identity";

export type FakeIdentity = IdentitySignIn & {
  signIn: Mock<() => Promise<{ idToken: string }>>;
  signInWithPassword: Mock<
    (email: string, password: string) => Promise<{ idToken: string }>
  >;
  signOut: Mock<() => Promise<void>>;
};

/** A Google sign-in that hands back `idToken` without a popup. */
export function fakeIdentity(idToken = "google-id-token-1"): FakeIdentity {
  return {
    signIn: vi.fn(async () => ({ idToken })),
    signInWithPassword: vi.fn(async (_email, _password) => ({ idToken })),
    signOut: vi.fn(async () => {}),
  };
}

/** A Google sign-in that fails with `code` (e.g. CANCELLED: the popup was closed). */
export function failingIdentity(code: IdentityErrorCode): FakeIdentity {
  const fake = fakeIdentity();
  fake.signIn.mockRejectedValue(new IdentityError(code));
  return fake;
}

let current: IdentitySignIn = fakeIdentity();
/** The sign-in TestProvider gives pages; reset after every test (setup.ts). */
export const testIdentity = () => current;
export function setTestIdentity<T extends IdentitySignIn>(identity: T): T {
  current = identity;
  return identity;
}
export const resetTestIdentity = () => void (current = fakeIdentity());
