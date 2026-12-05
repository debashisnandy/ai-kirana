/**
 * Root layout. Responsibility: fonts + splash hold, providers, auth gate.
 * Must never: contain screen logic or read env directly.
 */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useFonts } from "expo-font";
import { Stack, useRouter, usePathname } from "expo-router";
import * as SplashScreen from "expo-splash-screen";
import React, { useEffect, useState } from "react";
import { Text, View } from "react-native";
import { FONT_MAP } from "../src/design/fonts-loader";
import { color, fs, space } from "../src/design/tokens";
import { font } from "../src/design/fonts";
import { SessionProvider } from "../src/features/auth/session";
import { tokenStore } from "../src/lib/client";
import { LanguageProvider } from "../src/lib/i18n";
import { ToastProvider } from "../src/components/ui/Toast";

void SplashScreen.preventAutoHideAsync();
const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, networkMode: "always" } },
});

/** Root layout; splash held until fonts load, then the auth gate routes. */
export default function RootLayout(): React.JSX.Element | null {
  const [loaded, error] = useFonts(FONT_MAP);
  const router = useRouter();
  const pathname = usePathname();
  const [gate, setGate] = useState<"checking" | "in" | "out">("checking");

  useEffect(() => {
    if (loaded || error) void SplashScreen.hideAsync();
  }, [loaded, error]);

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
  if (error) {
    return (
      <View
        style={{
          flex: 1,
          backgroundColor: color.surface,
          padding: space[5],
          justifyContent: "center",
        }}
      >
        <Text
          style={{
            fontFamily: font("body", 700),
            fontSize: fs[15],
            color: color.credit,
          }}
        >
          Fonts failed to load. Restart the app.
        </Text>
      </View>
    );
  }
  return (
    <QueryClientProvider client={queryClient}>
      <LanguageProvider>
        <SessionProvider>
          <ToastProvider>
            <Stack screenOptions={{ headerShown: false }} />
          </ToastProvider>
        </SessionProvider>
      </LanguageProvider>
    </QueryClientProvider>
  );
}
