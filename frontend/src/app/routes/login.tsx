import { useState } from "react";
import { LanguageSelect } from "@/components/language-select/language-select";
import { DECORATIVE } from "@/design/decorative";
import type { Registration } from "@/features/auth/api/google-sign-in";
import { RegisterShopForm } from "@/features/auth/components/register-shop-form";
import { SignInPanel } from "@/features/auth/components/sign-in-panel";
import { useIdentity } from "@/lib/identity/identity-context";
import s from "./login.module.scss";

/**
 * Signed-out page (execution-plan v3 §3.5): "Continue with Google" only. A Google account
 * without a shop gets "Set up your shop" here, then lands in its new shop. No password form,
 * and no shop is shown before sign-in (there is no default account).
 */
export function LoginRoute() {
  const identity = useIdentity();
  const [registration, setRegistration] = useState<Registration | null>(null);
  return (
    // The same red binding as the app, with the book's first page on it.
    <main className={s.login}>
      <div className={s.login__card}>
        <div className={s.login__top}>
          <span className={s.login__deco} aria-hidden="true">
            {DECORATIVE.haalKhata}
          </span>
          <LanguageSelect />
        </div>
        <h1 className={s.login__title}>Voice Book Keeper</h1>
        {registration ? (
          <RegisterShopForm
            registration={registration}
            onBack={() => {
              void identity.signOut();
              setRegistration(null);
            }}
          />
        ) : (
          <SignInPanel onNeedsRegistration={setRegistration} />
        )}
      </div>
    </main>
  );
}
