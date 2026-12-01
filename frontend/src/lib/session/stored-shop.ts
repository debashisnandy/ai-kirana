import { DEFAULT_LANGUAGE } from "@/lib/i18n";
import { MOCK_SHOP } from "@/lib/mock";
import type { Shop } from "@/lib/types";

const KEY = "vbk_shop";

/**
 * A shop from the server or from storage. Only the id is essential: losing it would
 * load another shop's data, so a missing detail must not discard it.
 */
export function toShop(v: unknown): Shop | null {
  if (typeof v !== "object" || v === null) return null;
  const o = v as Record<string, unknown>;
  const text = (x: unknown, fallback: string) =>
    typeof x === "string" && x ? x : fallback;
  const id = text(o.id, "");
  return id
    ? {
        id,
        name: text(o.name, ""),
        ownerName: text(o.ownerName, ""),
        preferredLanguage: text(o.preferredLanguage, DEFAULT_LANGUAGE),
        timezone: text(o.timezone, "Asia/Kolkata"),
      }
    : null;
}

/** The signed-in shop. Sessions older than this key fall back to the seed shop. */
export function readShop(): Shop {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(KEY) ?? "null");
    return toShop(v) ?? MOCK_SHOP;
  } catch {
    return MOCK_SHOP;
  }
}
export function writeShop(shop: Shop) {
  try {
    localStorage.setItem(KEY, JSON.stringify(shop));
  } catch {}
}
export function clearShop() {
  try {
    localStorage.removeItem(KEY);
  } catch {}
}
