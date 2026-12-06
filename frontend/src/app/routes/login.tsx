import { useState } from "react";
import { LanguageSelect } from "@/components/language-select/language-select";
import type { Registration } from "@/features/auth/api/google-sign-in";
import { RegisterShopForm } from "@/features/auth/components/register-shop-form";
import { SignInPanel } from "@/features/auth/components/sign-in-panel";
import { useIdentity } from "@/lib/identity/identity-context";
import s from "./login.module.scss";

/** New Google users can set up a shop. Email sign-in opens an assigned shop. */
export function LoginRoute() {
  const identity = useIdentity();
  const [registration, setRegistration] = useState<Registration | null>(null);
  return (
    // The same red binding as the app, with the book's first page on it.
    <main className={s.login}>
      <div className={s.login__card}>
        <div className={s.login__top}>
          <LanguageSelect />
        </div>
        <h1 className={s.login__title}>Galla AI</h1>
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
