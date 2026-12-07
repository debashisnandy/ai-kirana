import { useEffect, useState } from "react";
import { LanguageSelect } from "@/components/language-select/language-select";
import type { Registration } from "@/features/auth/api/google-sign-in";
import { RegisterShopForm } from "@/features/auth/components/register-shop-form";
import { SignInPanel } from "@/features/auth/components/sign-in-panel";
import { useIdentity } from "@/lib/identity/identity-context";
import { navigate } from "@/lib/router/navigate";
import { nextFromSearch } from "@/lib/router/routes";
import { useSession } from "@/lib/session/session-context";
import s from "./auth.module.scss";

/** New Google users can set up a shop. Email sign-in opens an assigned shop. */
export function AuthRoute() {
  const identity = useIdentity();
  const { isAuthed } = useSession();
  const [registration, setRegistration] = useState<Registration | null>(null);

  useEffect(() => {
    if (isAuthed) {
      navigate(nextFromSearch(window.location.search), { replace: true });
    }
  }, [isAuthed]);

  if (isAuthed) return null;

  return (
    // The same red binding as the app, with the book's first page on it.
    <main className={s.auth}>
      <div className={s.auth__card}>
        <div className={s.auth__top}>
          <LanguageSelect />
        </div>
        <h1 className={s.auth__title}>Galla AI</h1>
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
