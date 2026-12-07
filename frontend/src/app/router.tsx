import { Suspense, lazy, useEffect } from "react";
import { useLanguage } from "@/lib/i18n";
import type { IdentitySignIn } from "@/lib/identity/identity";
import { navigate } from "@/lib/router/navigate";
import { legacyHashTarget } from "@/lib/router/routes";
import { useRoute } from "@/lib/router/use-route";
import { pageTitleFor } from "./page-title";
import { LandingRoute } from "./routes/landing";
import { NotFoundRoute } from "./routes/not-found";

const AppWorkspace = lazy(async () => {
  const m = await import("./workspace");
  return { default: m.AppWorkspace };
});

export function AppRouter({ identity }: { identity?: IdentitySignIn }) {
  const { t } = useLanguage();
  const route = useRoute();
  const isUiGallery = import.meta.env.DEV && window.location.hash === "#/ui";

  useEffect(() => {
    const legacy = legacyHashTarget(window.location.hash);
    if (legacy) {
      navigate(legacy, { replace: true });
      return;
    }
    if (!isUiGallery) {
      document.title = pageTitleFor(route, t);
    }
  }, [route, t, isUiGallery]);

  if (isUiGallery) {
    return (
      <Suspense fallback={null}>
        <AppWorkspace identity={identity} />
      </Suspense>
    );
  }
  if (route === "/") return <LandingRoute />;
  if (route === "not-found") return <NotFoundRoute />;
  return (
    <Suspense fallback={null}>
      <AppWorkspace identity={identity} />
    </Suspense>
  );
}
