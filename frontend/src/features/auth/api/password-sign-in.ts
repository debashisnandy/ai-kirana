import { ApiError, gql, OPS } from "@/lib/api";
import type { IdentitySignIn } from "@/lib/identity/identity";
import { toShop } from "@/lib/session/stored-shop";

type PasswordSignInReply = {
  signInWithPassword?: { token?: string; shop?: unknown } | null;
};

export async function signInWithPassword(
  identity: IdentitySignIn,
  email: string,
  password: string,
) {
  try {
    const { idToken } = await identity.signInWithPassword(email, password);
    const reply = await gql<PasswordSignInReply | null>(
      OPS.signInWithPassword,
      {
        idToken,
      },
    );
    const auth = reply?.signInWithPassword;
    const shop = toShop(auth?.shop);
    if (!auth?.token || !shop)
      throw new ApiError("Incomplete sign-in response", "UNAUTHENTICATED");
    return { token: auth.token, shop };
  } catch (error) {
    await identity.signOut();
    throw error;
  }
}
