import { Suspense, lazy, type ComponentType } from "react";
import { AppShell } from "@/components/layouts/app-shell/app-shell";
import { ProcessNowButton } from "@/features/processing/components/process-now-button";
import type { Route } from "@/lib/router/routes";
import { useRoute } from "@/lib/router/use-route";
import { useSession } from "@/lib/session/session-context";
import { ChatRoute } from "./routes/chat";
import { DashboardRoute } from "./routes/dashboard";
import { DemandRoute } from "./routes/demand";
import { DeviceRoute } from "./routes/device";
import { FeedbackRoute } from "./routes/feedback";
import { KhataRoute } from "./routes/khata";
import { LoginRoute } from "./routes/login";
import { ReportsRoute } from "./routes/reports";
import { SettingsRoute } from "./routes/settings";

const UiGalleryRoute = lazy(async () => {
  const m = await import("./routes/ui-gallery");
  return { default: m.UiGalleryRoute };
});

const PAGES: Record<Route, ComponentType> = {
  "/": DashboardRoute,
  "/device": DeviceRoute,
  "/khata": KhataRoute,
  "/demand": DemandRoute,
  "/feedback": FeedbackRoute,
  "/reports": ReportsRoute,
  "/chat": ChatRoute,
  "/settings": SettingsRoute,
};

export function AppRouter() {
  const { isAuthed } = useSession();
  const route = useRoute();
  if (import.meta.env.DEV && window.location.hash === "#/ui")
    return (
      <Suspense fallback={null}>
        <UiGalleryRoute />
      </Suspense>
    );
  if (!isAuthed) return <LoginRoute />;
  const Page = PAGES[route];
  return (
    <AppShell actions={<ProcessNowButton />}>
      {/* Pages not yet rebuilt are dark with light text. This keeps them legible on
          the paper book until Phase 5 rebuilds each one and drops the wrapper. */}
      <div className="legacy-page">
        <Page />
      </div>
    </AppShell>
  );
}
