import type { IdentitySignIn } from "@/lib/identity/identity";
import { DashboardRouter } from "./dashboard-router";
import { AppProvider } from "./provider";

/** Lazy boundary holding QueryClient, Firebase identity, Session, Auth and Dashboard. */
export function AppWorkspace({ identity }: { identity?: IdentitySignIn }) {
  return (
    <AppProvider identity={identity}>
      <DashboardRouter />
    </AppProvider>
  );
}
