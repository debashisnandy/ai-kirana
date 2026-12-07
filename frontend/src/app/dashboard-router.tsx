import { Suspense, lazy, useEffect, type ComponentType } from "react";
import { navigate } from "@/lib/router/navigate";
import { isAppRoute, nextFromSearch, type AppRoute } from "@/lib/router/routes";
import { useRoute } from "@/lib/router/use-route";
import { useSession } from "@/lib/session/session-context";

const AppShell = lazy(async () => {
  const m = await import("@/components/layouts/app-shell/app-shell");
  return { default: m.AppShell };
});
const ProcessNowButton = lazy(async () => {
  const m = await import("@/features/processing/components/process-now-button");
  return { default: m.ProcessNowButton };
});
const AuthRoute = lazy(async () => {
  const m = await import("./routes/auth");
  return { default: m.AuthRoute };
});
const UiGalleryRoute = lazy(async () => {
  const m = await import("./routes/ui-gallery");
  return { default: m.UiGalleryRoute };
});

const PAGES: Record<AppRoute, ComponentType> = {
  "/dashboard": lazy(async () => ({
    default: (await import("./routes/dashboard")).DashboardRoute,
  })),
  "/dashboard/device": lazy(async () => ({
    default: (await import("./routes/device")).DeviceRoute,
  })),
  "/dashboard/khata": lazy(async () => ({
    default: (await import("./routes/khata")).KhataRoute,
  })),
  "/dashboard/customers": lazy(async () => ({
    default: (await import("./routes/customers")).CustomersRoute,
  })),
  "/dashboard/transcripts": lazy(async () => ({
    default: (await import("./routes/transcripts")).TranscriptsRoute,
  })),
  "/dashboard/demand": lazy(async () => ({
    default: (await import("./routes/demand")).DemandRoute,
  })),
  "/dashboard/feedback": lazy(async () => ({
    default: (await import("./routes/feedback")).FeedbackRoute,
  })),
  "/dashboard/reports": lazy(async () => ({
    default: (await import("./routes/reports")).ReportsRoute,
  })),
  "/dashboard/chat": lazy(async () => ({
    default: (await import("./routes/chat")).ChatRoute,
  })),
  "/dashboard/settings": lazy(async () => ({
    default: (await import("./routes/settings")).SettingsRoute,
  })),
};

export function DashboardRouter() {
  const { isAuthed } = useSession();
  const route = useRoute();
  const isUiGallery = import.meta.env.DEV && window.location.hash === "#/ui";

  useEffect(() => {
    if (isUiGallery) return;
    if (route === "/auth" && isAuthed) {
      navigate(nextFromSearch(window.location.search), { replace: true });
    } else if (isAppRoute(route) && !isAuthed) {
      navigate(`/auth?next=${encodeURIComponent(route)}`, { replace: true });
    }
  }, [route, isAuthed, isUiGallery]);

  if (isUiGallery) {
    return (
      <Suspense fallback={null}>
        <UiGalleryRoute />
      </Suspense>
    );
  }
  if (route === "/auth") {
    if (isAuthed) return null;
    return (
      <Suspense fallback={null}>
        <AuthRoute />
      </Suspense>
    );
  }
  if (!isAppRoute(route) || !isAuthed) return null;
  const Page = PAGES[route];
  return (
    <Suspense fallback={null}>
      <AppShell actions={<ProcessNowButton />}>
        <Suspense fallback={null}>
          <Page />
        </Suspense>
      </AppShell>
    </Suspense>
  );
}
