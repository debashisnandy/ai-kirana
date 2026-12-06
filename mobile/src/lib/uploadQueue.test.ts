/**
 * UploadQueue tests (guide §9.2): ack-only deletion, backoff, conflicts.
 * Must never: delete a chunk the server did not acknowledge.
 */
import { createApiClient, type ChunkMeta } from "./api";
import { example } from "./v4-example.test-helper";
import { createTokenStore, MemoryStorage } from "./storage";
import { backoffMs, UploadQueue, type UploadQueueDeps } from "./uploadQueue";
import { FakeApiClient, FakeClock, FakeFileStore } from "../testing/fakes";

function meta(seq: number): ChunkMeta {
  return {
    deviceId: "mobile-1",
    shopId: "shop-1",
    chunkSeq: seq,
    startedAt: "2026-12-04T10:00:00+05:30",
    durationSec: 30,
    sampleRate: 48000,
    codec: "audio/webm",
    checksum: `sum-${seq}`,
    clientChunkId: `c-${seq}`,
  };
}

function setup() {
  const api = new FakeApiClient();
  const files = new FakeFileStore();
  const clock = new FakeClock();
  const storage = new MemoryStorage();
  const paused: string[] = [];
  const deps: UploadQueueDeps = {
    api,
    storage,
    files,
    clock,
    random: () => 0,
    onPaused: () => paused.push("paused"),
  };
  return { api, files, clock, storage, paused, queue: new UploadQueue(deps) };
}

async function enqueue(queue: UploadQueue, files: FakeFileStore, seq: number) {
  const bytes = new TextEncoder().encode(`chunk-${seq}`);
  const temp = files.seedTemp(`chunk-${seq}.webm`, bytes);
  return queue.enqueue({
    tempUri: temp,
    fileName: `chunk-${seq}.webm`,
    meta: meta(seq),
  });
}

// Protects: entries persist before upload and survive a storage reload.
describe("persistence", () => {
  it("persists the entry before any upload attempt (persist-first)", async () => {
    const s = setup();
    await enqueue(s.queue, s.files, 0);
    const raw = await s.storage.get("uploadQueue:v1");
    expect(raw).toContain('"seq":0');
    expect(raw).toContain('"state":"queued"');
    // A fresh queue over the same storage sees the entry (app restart).
    const revived = new UploadQueue({
      api: s.api,
      storage: s.storage,
      files: s.files,
      clock: s.clock,
      random: () => 0,
    });
    await expect(revived.load()).resolves.toHaveLength(1);
  });

  // Protects: a crash mid-upload requeues (never stuck in uploading).
  it("requeues an entry left in uploading after a crash", async () => {
    const s = setup();
    await enqueue(s.queue, s.files, 0);
    await s.storage.set(
      "uploadQueue:v1",
      JSON.stringify(
        s.queue.snapshot().map((e) => ({ ...e, state: "uploading" })),
      ),
    );
    const revived = new UploadQueue({
      api: s.api,
      storage: s.storage,
      files: s.files,
      clock: s.clock,
      random: () => 0,
    });
    const entries = await revived.load();
    expect(entries[0]?.state).toBe("queued");
  });
});

// Protects: only 201 / 200 duplicate:true delete the local chunk (§7.4).
describe("acknowledgement rules", () => {
  it.each([
    [{ ok: true, status: 201, duplicate: false }, true],
    [{ ok: true, status: 200, duplicate: true }, true],
    [{ ok: true, status: 200, duplicate: false }, false],
  ])("ack %j deletes file: %s", async (result, deletes) => {
    const s = setup();
    // Non-ack 200 is retryable (BUG-B2-3): the first drain makes one
    // attempt, deletes nothing, and returns; script an ack second so
    // the next drain shows the first outcome was not a deletion.
    s.api.scriptUploads(result as never, {
      ok: true,
      status: 201,
      duplicate: false,
    });
    const entry = await enqueue(s.queue, s.files, 0);
    if (deletes) {
      await s.queue.drain();
      expect(s.queue.snapshot()).toHaveLength(0);
      expect(s.files.removed).toContain(entry.fileUri);
    } else {
      await s.queue.drain();
      expect(s.api.uploadCalls.length).toBe(1);
      expect(s.files.removed).not.toContain(entry.fileUri);
      expect(s.queue.snapshot()).toHaveLength(1);
      await s.queue.drain();
      expect(s.api.uploadCalls.length).toBe(2);
      expect(s.queue.snapshot()).toHaveLength(0);
    }
  });

  it("keeps the offline file after the signed PUT until completion is acknowledged", async () => {
    const { files, storage, clock } = setup();
    const signed = example<{ response: object }>("r01-create-upload").response;
    const ack = example<{ response: object }>("r03-complete-upload").response;
    let acknowledge!: (response: Response) => void;
    let waiting!: () => void;
    const completionRequested = new Promise<void>((resolve) => {
      waiting = resolve;
    });
    const fetchFn = jest
      .fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify(signed), { status: 201 }),
      )
      .mockResolvedValueOnce(new Response(null, { status: 200 }))
      .mockImplementationOnce(
        () =>
          new Promise<Response>((resolve) => {
            acknowledge = resolve;
            waiting();
          }),
      );
    const api = createApiClient({
      baseUrl: "http://gateway.test",
      tokenStore: createTokenStore(storage),
      fetchFn,
    });
    const queue = new UploadQueue({
      api,
      files,
      storage,
      clock,
      uploadAsBytes: true,
    });
    const entry = await enqueue(queue, files, 0);
    const draining = queue.drain();
    await completionRequested;
    expect(queue.hasPending()).toBe(true);
    expect(files.removed).not.toContain(entry.fileUri);
    acknowledge(new Response(JSON.stringify(ack), { status: 201 }));
    await draining;
    expect(queue.hasPending()).toBe(false);
    expect(files.removed).toContain(entry.fileUri);
  });

  // Protects: failed upload stays queued; each drain makes one attempt
  // and waits out the 1s→2s backoff before returning (BUG-B2-3).
  it("retries across drains with 1s→2s backoff (fake clock)", async () => {
    const s = setup();
    s.api.scriptUploads(
      { ok: false, code: "NETWORK", error: "down" },
      { ok: false, status: 500, code: "INTERNAL", error: "boom" },
      { ok: true, status: 201, duplicate: false },
    );
    await enqueue(s.queue, s.files, 0);
    await s.queue.drain();
    await s.queue.drain();
    await s.queue.drain();
    expect(s.clock.sleeps).toEqual([1000, 2000]);
    expect(s.queue.snapshot()).toHaveLength(0);
    expect(s.api.uploadCalls).toHaveLength(3);
  });

  // Protects (BUG-B2-3): with the backend down drain() resolves after
  // exactly one attempt; the retry is scheduled at backoffMs(attempts)
  // on the clock and the chunk stays queued for the next trigger.
  it("backend down: drain resolves after one attempt with retry scheduled at backoff", async () => {
    const s = setup();
    s.api.scriptUploads({ ok: false, code: "NETWORK", error: "down" });
    const entry = await enqueue(s.queue, s.files, 0);
    await expect(s.queue.drain()).resolves.toBeUndefined();
    expect(s.api.uploadCalls).toHaveLength(1);
    expect(s.clock.sleeps).toEqual([1000]);
    const [kept] = s.queue.snapshot();
    expect(kept?.state).toBe("queued");
    expect(kept?.attempts).toBe(1);
    expect(s.queue.hasPending()).toBe(true);
    expect(s.files.removed).not.toContain(entry.fileUri);
    expect(s.files.files.has(entry.fileUri)).toBe(true);
    // The next drain trigger makes the next attempt, again bounded.
    await s.queue.drain();
    expect(s.api.uploadCalls).toHaveLength(2);
    expect(s.clock.sleeps).toEqual([1000, 2000]);
  });

  // Protects (BUG-B2-3): only one drain runs at a time — a concurrent
  // drain call adds no upload attempt.
  it("concurrent drain calls make only one upload attempt", async () => {
    const s = setup();
    s.api.scriptUploads({ ok: false, code: "NETWORK", error: "down" });
    await enqueue(s.queue, s.files, 0);
    await Promise.all([s.queue.drain(), s.queue.drain()]);
    expect(s.api.uploadCalls).toHaveLength(1);
  });

  // Protects (BUG-B2-2 / R11): no exported queue method deletes a chunk
  // file without a server acknowledgement — discard() is gone.
  it("exposes no method that deletes a file without an ack", async () => {
    const s = setup();
    const entry = await enqueue(s.queue, s.files, 0);
    const asRecord = s.queue as unknown as Record<string, unknown>;
    expect(asRecord["discard"]).toBeUndefined();
    expect(
      (UploadQueue.prototype as unknown as Record<string, unknown>)["discard"],
    ).toBeUndefined();
    expect(s.queue.snapshot()).toHaveLength(1);
    expect(s.files.files.has(entry.fileUri)).toBe(true);
    expect(s.files.removed).toEqual([]);
  });

  // Protects: backoff schedule is 1s doubling capped at 30s (+ jitter).
  it.each([
    [1, 0, 1000],
    [2, 0, 2000],
    [3, 0, 4000],
    [6, 0, 30000],
    [10, 0, 30000],
    [1, 500, 1500],
  ])("backoffMs(attempt %s, jitter %s) → %s", (attempt, jitter, want) => {
    expect(backoffMs(attempt, jitter)).toBe(want);
  });
});

// Protects: conflict/checksum/permanent/auth outcomes keep or fail safely.
describe("failure outcomes", () => {
  // Protects: 409 CHUNK_CONFLICT keeps the chunk, marks failed, no renumber.
  it("409 CHUNK_CONFLICT keeps + marks failed", async () => {
    const s = setup();
    s.api.scriptUploads({
      ok: false,
      status: 409,
      code: "CHUNK_CONFLICT",
      error: "chunkSeq already used with different audio",
    });
    const entry = await enqueue(s.queue, s.files, 0);
    await s.queue.drain();
    const [kept] = s.queue.snapshot();
    expect(kept?.state).toBe("failed");
    expect(kept?.seq).toBe(0);
    expect(s.files.removed).not.toContain(entry.fileUri);
    expect(s.files.files.has(entry.fileUri)).toBe(true);
  });

  // Protects: 409 CHECKSUM_MISMATCH resends the same bytes+seq once.
  it("409 CHECKSUM_MISMATCH resends once then acks", async () => {
    const s = setup();
    s.api.scriptUploads(
      {
        ok: false,
        status: 409,
        code: "CHECKSUM_MISMATCH",
        error: "sha256 mismatch",
      },
      { ok: true, status: 201, duplicate: false },
    );
    await enqueue(s.queue, s.files, 0);
    await s.queue.drain();
    expect(s.api.uploadCalls).toHaveLength(2);
    expect(s.api.uploadCalls[0]?.meta.chunkSeq).toBe(0);
    expect(s.api.uploadCalls[1]?.meta.chunkSeq).toBe(0);
    expect(s.queue.snapshot()).toHaveLength(0);
  });

  // Protects: a second CHECKSUM_MISMATCH marks failed and keeps the file.
  it("second CHECKSUM_MISMATCH marks failed", async () => {
    const s = setup();
    s.api.scriptUploads(
      { ok: false, status: 409, code: "CHECKSUM_MISMATCH", error: "mismatch" },
      { ok: false, status: 409, code: "CHECKSUM_MISMATCH", error: "mismatch" },
    );
    const entry = await enqueue(s.queue, s.files, 0);
    await s.queue.drain();
    expect(s.api.uploadCalls).toHaveLength(2);
    expect(s.queue.snapshot()[0]?.state).toBe("failed");
    expect(s.files.files.has(entry.fileUri)).toBe(true);
  });

  // Protects: 400/403/413/415 are permanent failures (no retry loop).
  it.each([[400], [403], [413], [415]])(
    "HTTP %s marks failed permanently, file kept",
    async (status) => {
      const s = setup();
      s.api.scriptUploads({
        ok: false,
        status,
        code: "PERMANENT",
        error: "no",
      });
      await enqueue(s.queue, s.files, 0);
      await s.queue.drain();
      expect(s.api.uploadCalls).toHaveLength(1);
      expect(s.queue.snapshot()[0]?.state).toBe("failed");
      expect(s.clock.sleeps).toEqual([]);
    },
  );

  // Protects: 401 pauses the queue; resume after login drains it.
  it("401 pauses, keeps queued, resume drains", async () => {
    const s = setup();
    s.api.scriptUploads(
      {
        ok: false,
        status: 401,
        code: "UNAUTHENTICATED",
        error: "login required",
      },
      { ok: true, status: 201, duplicate: false },
    );
    await enqueue(s.queue, s.files, 0);
    await s.queue.drain();
    expect(s.queue.isPaused).toBe(true);
    expect(s.paused).toEqual(["paused"]);
    expect(s.queue.snapshot()[0]?.state).toBe("queued");
    await s.queue.resume();
    expect(s.queue.snapshot()).toHaveLength(0);
  });

  // Protects: uploads are strictly sequential, oldest (lowest seq) first.
  it("uploads strictly sequentially, oldest first", async () => {
    const s = setup();
    await enqueue(s.queue, s.files, 2);
    await enqueue(s.queue, s.files, 0);
    await enqueue(s.queue, s.files, 1);
    await s.queue.drain();
    expect(s.api.uploadCalls.map((c) => c.meta.chunkSeq)).toEqual([0, 1, 2]);
  });

  // Protects: manual retry requeues a failed entry for the next drain.
  it("retryFailed requeues a failed entry", async () => {
    const s = setup();
    s.api.scriptUploads(
      { ok: false, status: 415, code: "UNSUPPORTED_CODEC", error: "bad codec" },
      { ok: true, status: 201, duplicate: false },
    );
    const entry = await enqueue(s.queue, s.files, 0);
    await s.queue.drain();
    expect(s.queue.snapshot()[0]?.state).toBe("failed");
    await s.queue.retryFailed(entry.id);
    expect(s.queue.snapshot()[0]?.state).toBe("queued");
    await s.queue.drain();
    expect(s.queue.snapshot()).toHaveLength(0);
  });
});

// Protects: the production retry path — drain() returns right after a
// retryable failure, the next attempt is scheduled at the backoff delay
// and runs by itself (no foreground/login/new-chunk trigger needed).
describe("scheduled retries (scheduleRetry)", () => {
  function scheduled() {
    const s = setup();
    const timers: { run: () => void; ms: number }[] = [];
    const uploaded: string[] = [];
    const queue = new UploadQueue({
      api: s.api,
      storage: s.storage,
      files: s.files,
      clock: s.clock,
      random: () => 0,
      scheduleRetry: (run, ms) => timers.push({ run, ms }),
      onUploaded: (e) => uploaded.push(`${e.id}:${e.state}`),
    });
    return { ...s, queue, timers, uploaded };
  }

  it("returns without sleeping and retries automatically at backoff", async () => {
    const s = scheduled();
    s.api.scriptUploads(
      { ok: false, code: "NETWORK", error: "down" },
      { ok: true, status: 201, duplicate: false },
    );
    const entry = await enqueue(s.queue, s.files, 0);
    await s.queue.drain();
    expect(s.clock.sleeps).toEqual([]);
    expect(s.timers.map((t) => t.ms)).toEqual([1000]);
    expect(s.queue.snapshot()[0]?.state).toBe("queued");
    expect(s.files.files.has(entry.fileUri)).toBe(true);
    s.timers[0]!.run();
    for (let i = 0; i < 20; i++) await Promise.resolve();
    await s.queue.drain();
    expect(s.api.uploadCalls).toHaveLength(2);
    expect(s.queue.snapshot()).toHaveLength(0);
    expect(s.uploaded).toEqual(["c-0:uploaded"]);
  });

  it("keeps at most one retry timer pending", async () => {
    const s = scheduled();
    s.api.scriptUploads({ ok: false, code: "NETWORK", error: "down" });
    await enqueue(s.queue, s.files, 0);
    await s.queue.drain();
    await s.queue.drain();
    expect(s.timers).toHaveLength(1);
  });
});

// Protects (web build): queued web chunks live in IndexedDB, so the
// upload must carry the file's bytes, not its galla-chunk:// URI.
describe("uploadAsBytes", () => {
  function bytesQueue() {
    const s = setup();
    const queue = new UploadQueue({
      api: s.api,
      storage: s.storage,
      files: s.files,
      clock: s.clock,
      random: () => 0,
      uploadAsBytes: true,
    });
    return { ...s, queue };
  }

  it("sends the exact queued bytes and no URI", async () => {
    const s = bytesQueue();
    await enqueue(s.queue, s.files, 3);
    await s.queue.drain();
    const [call] = s.api.uploadCalls;
    expect(call?.file.uri).toBeUndefined();
    expect(new TextDecoder().decode(call?.file.bytes)).toBe("chunk-3");
    expect(call?.file.name).toBe("chunk-3.webm");
  });

  it("an unreadable file is marked failed, kept, and never uploaded", async () => {
    const s = bytesQueue();
    const entry = await enqueue(s.queue, s.files, 0);
    s.files.files.delete(entry.fileUri);
    await s.queue.drain();
    expect(s.api.uploadCalls).toHaveLength(0);
    const [kept] = s.queue.snapshot();
    expect(kept?.state).toBe("failed");
    expect(kept?.lastError).toMatch(/NOT stored/);
  });
});

// Protects: oldest-first is by recording time, so yesterday's seq 4 is
// uploaded before today's seq 0 (seq restarts every shop-local day).
it("uploads yesterday's chunk before today's lower seq", async () => {
  const s = setup();
  const day = (seq: number, startedAt: string) =>
    s.queue.enqueue({
      tempUri: s.files.seedTemp(`t-${startedAt}`, new Uint8Array([seq])),
      fileName: `chunk-${startedAt}.webm`,
      meta: { ...meta(seq), startedAt, clientChunkId: `c-${startedAt}` },
    });
  await day(0, "2026-12-05T09:00:00+05:30");
  await day(4, "2026-12-04T21:00:00+05:30");
  await s.queue.drain();
  expect(s.api.uploadCalls.map((c) => c.meta.startedAt)).toEqual([
    "2026-12-04T21:00:00+05:30",
    "2026-12-05T09:00:00+05:30",
  ]);
});
