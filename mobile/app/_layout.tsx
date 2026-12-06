/**
 * Root layout. Responsibility: fonts + splash hold, providers, auth
 * gate, shop restore on restart, and healthz re-check on foreground.
 * Must never: contain screen logic or read env directly.
 */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useFonts } from "expo-font";
import { Stack } from "expo-router";
import * as SplashScreen from "expo-splash-screen";
import React, { useEffect } from "react";
import { AppState } from "react-native";
import { FONT_MAP } from "../src/design/fonts-loader";
import { AuthGate } from "../src/features/auth/AuthGate";
import { IdentityProvider } from "../src/features/auth/identity/IdentityProvider";
import { SessionProvider } from "../src/features/auth/session";
import { RecorderSessionProvider } from "../src/features/recorder/useRecorderSession";
import { LanguageProvider } from "../src/lib/i18n";
import { ToastProvider } from "../src/components/ui/Toast";

void SplashScreen.preventAutoHideAsync();
const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, networkMode: "always" } },
});

/** Root layout; splash held until fonts load, then the auth gate routes. */
export default function RootLayout(): React.JSX.Element | null {
  const [loaded, error] = useFonts(FONT_MAP);

  useEffect(() => {
    if (loaded || error) void SplashScreen.hideAsync();
  }, [loaded, error]);

  // Font failure must never blank the app (BUG-B1-3): log it and fall
  // through to rendering below, where RN uses fallback system fonts
  // for the unloaded families.
  useEffect(() => {
    if (error)
      console.error("Fonts failed to load; using fallback fonts.", error);
  }, [error]);

  // Re-check /healthz when the app returns to the foreground (§5.3).
  useEffect(() => {
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active")
        void queryClient.invalidateQueries({ queryKey: ["healthz"] });
    });
    return () => sub.remove();
  }, []);

  if (!loaded && !error) return null;
  return (
    <QueryClientProvider client={queryClient}>
      <LanguageProvider>
        <IdentityProvider>
          <SessionProvider>
            <RecorderSessionProvider>
              <ToastProvider>
                <Stack screenOptions={{ headerShown: false }} />
                {/* After the Stack: the start splash covers it while sign-in is checked. */}
                <AuthGate />
              </ToastProvider>
            </RecorderSessionProvider>
          </SessionProvider>
        </IdentityProvider>
      </LanguageProvider>
    </QueryClientProvider>
  );
}
