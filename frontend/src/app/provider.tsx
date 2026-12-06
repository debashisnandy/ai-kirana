import { useState, type ReactNode } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { ToastProvider } from "@/components/ui/toast/toast-provider";
import { LanguageProvider } from "@/lib/i18n";
import { createFirebaseIdentity } from "@/lib/identity/firebase-identity";
import { identityConfig, type IdentitySignIn } from "@/lib/identity/identity";
import { IdentityContext } from "@/lib/identity/identity-context";
import { createQueryClient } from "@/lib/query-client";
import { SessionProvider } from "@/lib/session/session-provider";

/**
 * The one place providers are composed: Query → Language → Toast → Identity → Session.
 * `identity` replaces Google sign-in (tests); by default it is Firebase, set from the build's
 * VITE_FIREBASE_* / VITE_IDENTITY_EMULATOR_URL.
 */
export function AppProvider({
  children,
  identity,
}: {
  children: ReactNode;
  identity?: IdentitySignIn;
}) {
  const [queryClient] = useState(createQueryClient);
  const [google] = useState(
    () => identity ?? createFirebaseIdentity(identityConfig(import.meta.env)),
  );
  return (
    <QueryClientProvider client={queryClient}>
      <LanguageProvider>
        <ToastProvider>
          <IdentityContext.Provider value={google}>
            <SessionProvider>{children}</SessionProvider>
          </IdentityContext.Provider>
        </ToastProvider>
      </LanguageProvider>
    </QueryClientProvider>
  );
}
