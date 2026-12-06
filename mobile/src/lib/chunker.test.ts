/**
 * Chunker tests (guide §9.2). Checksum vector: backend Checksum
 * (fmt.Sprintf("%x", sha256.Sum256)) of "FIXTURE:hi-credit-suresh",
 * computed with Go-equivalent SHA-256 — hard-coded, never invented.
 */
import { buildChunkMeta, checksumHex, ChunkSequencer } from "./chunker";
import { MemoryStorage } from "./storage";

// Protects: checksum equals backend Checksum for the fixture bytes.
describe("checksumHex", () => {
  it("matches backend Checksum for FIXTURE:hi-credit-suresh bytes", () => {
    const bytes = new TextEncoder().encode("FIXTURE:hi-credit-suresh");
    expect(checksumHex(bytes)).toBe(
      "0e35ff4fd3c5346a18fa6a3c5141661186abd91daf33a4ce3855c67ec7e2b9ef",
    );
  });

  // Protects: checksum is lowercase hex, 64 chars, input-sensitive.
  it.each([
    ["", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"],
    [
      "hello",
      "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
    ],
  ])("checksumHex(%j) → known vector", (text, want) => {
    expect(checksumHex(new TextEncoder().encode(text))).toBe(want);
  });
});

// Protects: chunk metadata carries shop-offset startedAt + rounded duration.
describe("buildChunkMeta", () => {
  it("builds metadata with offset startedAt, rounded duration, checksum", () => {
    const meta = buildChunkMeta({
      deviceId: "mobile-1",
      shopId: "shop-1",
      chunkSeq: 3,
      startedAt: new Date("2026-12-02T19:00:00Z"),
      timeZone: "Asia/Kolkata",
      durationSec: 29.6,
      sampleRate: 48000,
      codec: "audio/webm",
      bytes: new TextEncoder().encode("FIXTURE:hi-credit-suresh"),
      clientChunkId: "c-3",
    });
    expect(meta).toEqual({
      deviceId: "mobile-1",
      shopId: "shop-1",
      chunkSeq: 3,
      startedAt: "2026-12-03T00:30:00+05:30",
      durationSec: 30,
      sampleRate: 48000,
      codec: "audio/webm",
      checksum:
        "0e35ff4fd3c5346a18fa6a3c5141661186abd91daf33a4ce3855c67ec7e2b9ef",
      clientChunkId: "c-3",
    });
  });
});

// Protects: seq is per device per shop-day — persists, never per-session.
describe("ChunkSequencer", () => {
  const day1 = new Date("2026-12-02T10:00:00+05:30");
  const day2 = new Date("2026-12-03T10:00:00+05:30");

  // Protects: seq increments per chunk within a shop day.
  it("increments seq per chunk within a shop day", async () => {
    const seq = new ChunkSequencer(
      new MemoryStorage(),
      "mobile-1",
      "Asia/Kolkata",
    );
    await expect(seq.next(day1)).resolves.toBe(0);
    await expect(seq.next(day1)).resolves.toBe(1);
    await expect(seq.next(day1)).resolves.toBe(2);
  });

  // Protects: seq survives an app restart (new instance, same storage).
  it("persists seq across restart (new instance, same storage)", async () => {
    const storage = new MemoryStorage();
    const first = new ChunkSequencer(storage, "mobile-1", "Asia/Kolkata");
    await first.next(day1);
    await first.next(day1);
    const restarted = new ChunkSequencer(storage, "mobile-1", "Asia/Kolkata");
    await expect(restarted.next(day1)).resolves.toBe(2);
    await expect(restarted.peek(day1)).resolves.toBe(3);
  });

  // Protects: seq resets only when the shop-local date changes.
  it("resets seq on a new shop-local day, not per session", async () => {
    const storage = new MemoryStorage();
    const seq = new ChunkSequencer(storage, "mobile-1", "Asia/Kolkata");
    await expect(seq.next(day1)).resolves.toBe(0);
    await expect(seq.next(day1)).resolves.toBe(1);
    await expect(seq.next(day2)).resolves.toBe(0);
    // A fresh instance on the same day (new session) must NOT reset.
    const session2 = new ChunkSequencer(storage, "mobile-1", "Asia/Kolkata");
    await expect(session2.peek(day2)).resolves.toBe(1);
  });

  // Protects: sequence state is isolated per device.
  it("keeps separate counters per device", async () => {
    const storage = new MemoryStorage();
    const a = new ChunkSequencer(storage, "mobile-1", "Asia/Kolkata");
    const b = new ChunkSequencer(storage, "mobile-2", "Asia/Kolkata");
    await a.next(day1);
    await a.next(day1);
    await expect(b.next(day1)).resolves.toBe(0);
    await expect(a.next(day1)).resolves.toBe(2);
  });

  // Protects (BUG-B2-1): corrupt state with queued seq 4 recovers at 5,
  // warns on the console, and keeps counting from the recovered value.
  it("corrupt state recovers as max queued seq + 1 with a console warning", async () => {
    const storage = new MemoryStorage();
    await storage.set("chunkSeqState:mobile-1", "{not json");
    const warn = jest.spyOn(console, "warn").mockImplementation(() => {});
    try {
      const seq = new ChunkSequencer(
        storage,
        "mobile-1",
        "Asia/Kolkata",
        () => [1, 4, 2],
      );
      await expect(seq.next(day1)).resolves.toBe(5);
      expect(warn).toHaveBeenCalledTimes(1);
      expect(String(warn.mock.calls[0]?.[0])).toContain("5");
      await expect(seq.next(day1)).resolves.toBe(6);
      await expect(seq.peek(day1)).resolves.toBe(7);
    } finally {
      warn.mockRestore();
    }
  });

  // Protects (BUG-B2-1): corrupt state with no queued chunks recovers
  // at 0 (and still warns — the recovery is never silent).
  it("corrupt state with no queued chunks recovers at 0 with a warning", async () => {
    const storage = new MemoryStorage();
    await storage.set("chunkSeqState:mobile-1", '{"day":1}');
    const warn = jest.spyOn(console, "warn").mockImplementation(() => {});
    try {
      const seq = new ChunkSequencer(
        storage,
        "mobile-1",
        "Asia/Kolkata",
        () => [],
      );
      await expect(seq.next(day1)).resolves.toBe(0);
      expect(warn).toHaveBeenCalledTimes(1);
    } finally {
      warn.mockRestore();
    }
  });

  // Protects (BUG-B2-1): corrupt state without an injected queue seam
  // still recovers at 0 without throwing (default empty queue).
  it("corrupt state without a queue provider recovers at 0", async () => {
    const storage = new MemoryStorage();
    await storage.set("chunkSeqState:mobile-1", "{not json");
    const warn = jest.spyOn(console, "warn").mockImplementation(() => {});
    try {
      const seq = new ChunkSequencer(storage, "mobile-1", "Asia/Kolkata");
      await expect(seq.next(day1)).resolves.toBe(0);
      expect(warn).toHaveBeenCalledTimes(1);
    } finally {
      warn.mockRestore();
    }
  });

  // Protects (BUG-B2-1): a valid persisted state is used as-is — the
  // queue provider is not consulted and nothing is warned.
  it("valid state ignores the queue provider and does not warn", async () => {
    const storage = new MemoryStorage();
    const first = new ChunkSequencer(storage, "mobile-1", "Asia/Kolkata");
    await first.next(day1);
    const warn = jest.spyOn(console, "warn").mockImplementation(() => {});
    try {
      const seq = new ChunkSequencer(
        storage,
        "mobile-1",
        "Asia/Kolkata",
        () => [9],
      );
      await expect(seq.next(day1)).resolves.toBe(1);
      expect(warn).not.toHaveBeenCalled();
    } finally {
      warn.mockRestore();
    }
  });
});
