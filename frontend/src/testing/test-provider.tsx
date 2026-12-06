import { useState, type ReactNode } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { ToastProvider } from "@/components/ui/toast/toast-provider";
import { LanguageProvider } from "@/lib/i18n";
import { IdentityContext } from "@/lib/identity/identity-context";
import { createQueryClient } from "@/lib/query-client";
import { SessionProvider } from "@/lib/session/session-provider";
import { testIdentity } from "./fake-identity";

export function TestProvider({ children }: { children: ReactNode }) {
  const [client] = useState(createQueryClient);
  const [identity] = useState(testIdentity);
  return (
    <QueryClientProvider client={client}>
      <LanguageProvider>
        <ToastProvider>
          <IdentityContext.Provider value={identity}>
            <SessionProvider>{children}</SessionProvider>
          </IdentityContext.Provider>
        </ToastProvider>
      </LanguageProvider>
    </QueryClientProvider>
  );
}
