import { LanguageProvider } from "@/lib/i18n";
import type { IdentitySignIn } from "@/lib/identity/identity";
import { AppRouter } from "./router";

/** Root application. `identity` replaces Google sign-in (tests only). */
export function App({ identity }: { identity?: IdentitySignIn }) {
  return (
    <LanguageProvider>
      <AppRouter identity={identity} />
    </LanguageProvider>
  );
}
