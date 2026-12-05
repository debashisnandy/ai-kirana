/**
 * Root layout. Responsibility: load fonts, hold splash until ready, provide
 * React Query. Must never: contain screen logic or read env directly.
 */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useFonts } from "expo-font";
import { Stack } from "expo-router";
import * as SplashScreen from "expo-splash-screen";
import React, { useEffect } from "react";
import { FONT_MAP } from "../src/design/fonts-loader";

void SplashScreen.preventAutoHideAsync();
const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false } },
});

/** Root layout; hides splash once fonts load (guide §3.4). */
export default function RootLayout(): React.JSX.Element | null {
  const [loaded] = useFonts(FONT_MAP);
  useEffect(() => {
    if (loaded) void SplashScreen.hideAsync();
  }, [loaded]);
  if (!loaded) return null;
  return (
    <QueryClientProvider client={queryClient}>
      <Stack screenOptions={{ headerShown: false }} />
    </QueryClientProvider>
  );
}
