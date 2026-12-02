import { useState, type ReactNode } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { ToastProvider } from "@/components/ui/toast/toast-provider";
import { LanguageProvider } from "@/lib/i18n";
import { createQueryClient } from "@/lib/query-client";
import { SessionProvider } from "@/lib/session/session-provider";

export function TestProvider({ children }: { children: ReactNode }) {
  const [client] = useState(createQueryClient);
  return (
    <QueryClientProvider client={client}>
      <LanguageProvider>
        <ToastProvider>
          <SessionProvider>{children}</SessionProvider>
        </ToastProvider>
      </LanguageProvider>
    </QueryClientProvider>
  );
}
