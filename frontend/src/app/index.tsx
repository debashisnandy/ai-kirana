import type { IdentitySignIn } from "@/lib/identity/identity";
import { AppProvider } from "./provider";
import { AppRouter } from "./router";

/** The dashboard. `identity` replaces Google sign-in (tests only). */
export function App({ identity }: { identity?: IdentitySignIn }) {
  return (
    <AppProvider identity={identity}>
      <AppRouter />
    </AppProvider>
  );
}
