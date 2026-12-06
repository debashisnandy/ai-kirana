/**
 * Root layout. Responsibility: fonts + splash hold, providers, auth
 * gate, shop restore on restart, and healthz re-check on foreground.
 * Must never: contain screen logic or read env directly.
 */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useFonts } from "expo-font";
import { Stack, useRouter, usePathname } from "expo-router";
import * as SplashScreen from "expo-splash-screen";
import React, { useEffect, useState } from "react";
import { AppState } from "react-native";
import { FONT_MAP } from "../src/design/fonts-loader";
import { SessionProvider, useSession } from "../src/features/auth/session";
import { RecorderSessionProvider } from "../src/features/recorder/useRecorderSession";
import { tokenStore } from "../src/lib/client";
import { LanguageProvider } from "../src/lib/i18n";
import { asyncStorage, createShopStore } from "../src/lib/storage";
import { ToastProvider } from "../src/components/ui/Toast";

void SplashScreen.preventAutoHideAsync();
const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, networkMode: "always" } },
});
const shopStore = createShopStore(asyncStorage);

/**
 * Restores the persisted shop into the session on restart (BUG-B3-8).
 * Contract: only while a token exists; a missing or corrupt saved shop
 * leaves the session empty. Side effects: one storage + token read.
 */
function ShopRestore(): null {
  const { setShop } = useSession();
  useEffect(() => {
    let live = true;
    Promise.all([tokenStore.getToken(), shopStore.loadShop()])
      .then(([token, saved]) => {
        if (live && token && saved) setShop(saved);
      })
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [setShop]);
  return null;
}

/** Root layout; splash held until fonts load, then the auth gate routes. */
export default function RootLayout(): React.JSX.Element | null {
  const [loaded, error] = useFonts(FONT_MAP);
  const router = useRouter();
  const pathname = usePathname();
  const [gate, setGate] = useState<"checking" | "in" | "out">("checking");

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

  useEffect(() => {
    if (!loaded && !error) return;
    let live = true;
    tokenStore
      .getToken()
      .then((tok) => {
        if (!live) return;
        setGate(tok ? "in" : "out");
      })
      .catch(() => {
        if (live) setGate("out");
      });
    return () => {
      live = false;
    };
  }, [loaded, error]);

  useEffect(() => {
    if (gate === "checking") return;
    if (gate === "out" && pathname !== "/login") router.replace("/login");
    if (gate === "in" && (pathname === "/login" || pathname === "/"))
      router.replace("/(shop)");
  }, [gate, pathname, router]);

  if (!loaded && !error) return null;
  return (
    <QueryClientProvider client={queryClient}>
      <LanguageProvider>
        <SessionProvider>
          <RecorderSessionProvider>
            <ToastProvider>
              <ShopRestore />
              <Stack screenOptions={{ headerShown: false }} />
            </ToastProvider>
          </RecorderSessionProvider>
        </SessionProvider>
      </LanguageProvider>
    </QueryClientProvider>
  );
}
