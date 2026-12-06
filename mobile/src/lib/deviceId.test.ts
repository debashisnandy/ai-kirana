/**
 * Device id tests. Protects: two installs never share a deviceId by
 * default (pre-fix every install sent "mobile-1", so a second install's
 * chunk 0 hit 409 CHUNK_CONFLICT and was never stored), and one install
 * keeps the same id across restarts (R12 sequence continuity).
 */
import { DEVICE_ID_KEY, randomDeviceSuffix, resolveDeviceId } from "./deviceId";
import { MemoryStorage } from "./storage";

describe("resolveDeviceId", () => {
  it("generates <base>-<platform>-<suffix> once and stores it", async () => {
    const storage = new MemoryStorage();
    const id = await resolveDeviceId(storage, {
      base: "mobile-1",
      fixed: false,
      platform: "android",
      random: () => "ab12cd34",
    });
    expect(id).toBe("mobile-1-android-ab12cd34");
    await expect(storage.get(DEVICE_ID_KEY)).resolves.toBe(id);
  });

  it("returns the stored id on later launches (stable across restarts)", async () => {
    const storage = new MemoryStorage();
    const opts = { base: "mobile-1", fixed: false, platform: "ios" };
    const first = await resolveDeviceId(storage, opts);
    const second = await resolveDeviceId(storage, {
      ...opts,
      random: () => "ffffffff",
    });
    expect(second).toBe(first);
  });

  it("two installs get different ids", async () => {
    const a = await resolveDeviceId(new MemoryStorage(), {
      base: "mobile-1",
      fixed: false,
      platform: "web",
    });
    const b = await resolveDeviceId(new MemoryStorage(), {
      base: "mobile-1",
      fixed: false,
      platform: "android",
    });
    expect(a).not.toBe(b);
  });

  it("an explicitly configured id is used as-is and nothing is stored", async () => {
    const storage = new MemoryStorage();
    await expect(
      resolveDeviceId(storage, {
        base: "counter-2",
        fixed: true,
        platform: "android",
      }),
    ).resolves.toBe("counter-2");
    await expect(storage.get(DEVICE_ID_KEY)).resolves.toBeNull();
  });

  it("a corrupt stored value is replaced, not sent", async () => {
    const storage = new MemoryStorage();
    await storage.set(DEVICE_ID_KEY, "bad id with spaces");
    const id = await resolveDeviceId(storage, {
      base: "mobile-1",
      fixed: false,
      platform: "web",
      random: () => "00000001",
    });
    expect(id).toBe("mobile-1-web-00000001");
  });

  it("randomDeviceSuffix is 8 hex chars", () => {
    expect(randomDeviceSuffix()).toMatch(/^[0-9a-f]{8}$/);
  });
});
