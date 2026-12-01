import { useState, type ReactNode } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { LanguageProvider } from "@/lib/i18n";
import { createQueryClient } from "@/lib/query-client";
import { SessionProvider } from "@/lib/session/session-provider";

/** The one place providers are composed. */
export function AppProvider({ children }: { children: ReactNode }) {
  const [queryClient] = useState(createQueryClient);
  return (
    <QueryClientProvider client={queryClient}>
      <LanguageProvider>
        <SessionProvider>{children}</SessionProvider>
      </LanguageProvider>
    </QueryClientProvider>
  );
}
