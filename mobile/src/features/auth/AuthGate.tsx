/**
 * Auth gate. Responsibility: on start, show the splash while it restores
 * the persisted shop (BUG-B3-8), i.e. checks whether someone is signed in;
 * then keep the route in step with the session: no shop → Login; a shop
 * while on Login → the shop tabs. Because it follows the live session,
 * login, logout and a rejected token (the session drops the shop) all
 * navigate correctly. The splash stays at least `minSplashMs`, routing
 * happens underneath it, and it never comes back (not after logout).
 * Must never: decide auth from anything but the session and the stored
 * token, fake a shop, or navigate before the restore has finished.
 */
import { usePathname, useRouter } from "expo-router";
import React, { useEffect, useState } from "react";
import { motion } from "../../design/tokens";
import { tokenStore } from "../../lib/client";
import { asyncStorage, createShopStore } from "../../lib/storage";
import { useSession } from "./session";
import { Splash } from "./Splash";

const shopStore = createShopStore(asyncStorage);

/**
 * Renders the start splash until the restore is done and `minSplashMs`
 * (default one logo pulse) has passed, then nothing. Side effects: one
 * token + storage read on mount (a missing token or a missing/corrupt
 * saved shop leaves the session empty), then router.replace whenever
 * shop or route disagree.
 */
export function AuthGate({
  minSplashMs = motion.loopPulse,
}: {
  minSplashMs?: number;
}): React.JSX.Element {
  const { shop, setShop } = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const [restored, setRestored] = useState(false);
  const [holding, setHolding] = useState(minSplashMs > 0);

  useEffect(() => {
    if (minSplashMs <= 0) return;
    const id = setTimeout(() => setHolding(false), minSplashMs);
    return () => clearTimeout(id);
  }, [minSplashMs]);

  useEffect(() => {
    let live = true;
    Promise.all([tokenStore.getToken(), shopStore.loadShop()])
      .then(([token, saved]) => {
        if (live && token && saved) setShop(saved);
      })
      .catch(() => undefined)
      .finally(() => {
        if (live) setRestored(true);
      });
    return () => {
      live = false;
    };
  }, [setShop]);

  useEffect(() => {
    if (!restored) return;
    if (!shop && pathname !== "/login") router.replace("/login");
    if (shop && pathname === "/login") router.replace("/(shop)");
  }, [restored, shop, pathname, router]);
  return <Splash visible={!restored || holding} />;
}
