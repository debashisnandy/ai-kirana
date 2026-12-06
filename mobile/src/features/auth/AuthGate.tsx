/**
 * Auth gate. Responsibility: restore the persisted shop once on start
 * (BUG-B3-8), then keep the route in step with the session: no shop →
 * Login; a shop while on Login → the shop tabs. Because it follows the
 * live session, login, logout and a rejected token (the session drops
 * the shop) all navigate correctly.
 * Must never: decide auth from anything but the session and the stored
 * token, fake a shop, or navigate before the restore has finished.
 */
import { usePathname, useRouter } from "expo-router";
import { useEffect, useState } from "react";
import { tokenStore } from "../../lib/client";
import { asyncStorage, createShopStore } from "../../lib/storage";
import { useSession } from "./session";

const shopStore = createShopStore(asyncStorage);

/**
 * Renders nothing. Side effects: one token + storage read on mount
 * (a missing token or a missing/corrupt saved shop leaves the session
 * empty), then router.replace whenever shop or route disagree.
 */
export function AuthGate(): null {
  const { shop, setShop } = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const [restored, setRestored] = useState(false);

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
  return null;
}
