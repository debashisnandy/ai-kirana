import { useState, type ReactNode } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { ToastProvider } from "@/components/ui/toast/toast-provider";
import { createFirebaseIdentity } from "@/lib/identity/firebase-identity";
import { identityConfig, type IdentitySignIn } from "@/lib/identity/identity";
import { IdentityContext } from "@/lib/identity/identity-context";
import { createQueryClient } from "@/lib/query-client";
import { SessionProvider } from "@/lib/session/session-provider";

/**
 * Providers for `/auth` and `/dashboard*`: Query → Toast → Identity → Session.
 * Loaded lazily via AppWorkspace so Firebase and React Query stay out of the
 * landing page bundle. LanguageProvider lives at the root in App.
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
      <ToastProvider>
        <IdentityContext.Provider value={google}>
          <SessionProvider>{children}</SessionProvider>
        </IdentityContext.Provider>
      </ToastProvider>
    </QueryClientProvider>
  );
}
