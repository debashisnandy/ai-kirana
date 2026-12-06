/**
 * Per-install device id. Responsibility: give every install its own
 * stable deviceId for chunk uploads. Each install keeps its own
 * chunkSeq counter (R12), and the backend refuses a (deviceId,
 * chunkSeq) pair reused with different audio (409 CHUNK_CONFLICT), so
 * two installs sharing one id (e.g. web and an Android phone, both
 * "mobile-1") stop each other's uploads. Must never: change the id of
 * an install once stored.
 */
import type { Storage } from "./storage";

/** Storage key of the generated id. */
export const DEVICE_ID_KEY = "vbk_device_id";

const VALID_ID = /^[A-Za-z0-9-]{1,64}$/;

/** Eight random hex characters. Side effects: none. */
export function randomDeviceSuffix(): string {
  const c = (globalThis as { crypto?: { randomUUID?: () => string } }).crypto;
  if (c?.randomUUID) return c.randomUUID().replace(/-/g, "").slice(0, 8);
  return Array.from({ length: 8 }, () =>
    Math.floor(Math.random() * 16).toString(16),
  ).join("");
}

/**
 * Resolve this install's deviceId.
 * Inputs: base (config.deviceId), fixed (true when
 * EXPO_PUBLIC_GALLA_DEVICE_ID was set: use base as-is), platform.
 * Output: base when fixed; else the stored id, or a new
 * `<base>-<platform>-<8 hex>` that is stored first.
 * Errors: a storage write failure propagates (no unsaved id is used).
 */
export async function resolveDeviceId(
  storage: Storage,
  opts: {
    base: string;
    fixed: boolean;
    platform: string;
    random?: () => string;
  },
): Promise<string> {
  if (opts.fixed) return opts.base;
  const saved = await storage.get(DEVICE_ID_KEY).catch(() => null);
  if (saved && VALID_ID.test(saved)) return saved;
  const suffix = (opts.random ?? randomDeviceSuffix)();
  const id = `${opts.base}-${opts.platform}-${suffix}`.slice(0, 64);
  await storage.set(DEVICE_ID_KEY, id);
  return id;
}
