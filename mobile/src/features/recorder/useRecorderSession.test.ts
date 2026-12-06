/**
 * W3 tests: recorder -> sequencer -> queue session (guide §4 W3).
 * Responsibility: pin persist-first enqueue with the next seq and the
 * right checksum, the shop-open gate, switch-off stop+drain, the
 * pending sticker input, failed Retry, the __DEV__ fixture path, the
 * 401 pause/resume and reload-on-start behaviour.
 * Must never: hit the network or a native module (fakes only, R23).
 */
import { buildChunkMeta, checksumHex } from "../../lib/chunker";
import type { FinishedChunk } from "../../lib/recorder";
import { MemoryStorage } from "../../lib/storage";
import {
  FakeApiClient,
  FakeClock,
  FakeFileStore,
  FakeRecorder,
} from "../../testing/fakes";
import {
  FIXTURE_CHUNK_BYTES,
  RecorderSession,
  type RecorderSessionDeps,
} from "./useRecorderSession";

const SHOP = { id: "shop-1", timezone: "Asia/Kolkata" };
const QUEUE_KEY = "uploadQueue:v1";

interface Harness {
  session: RecorderSession;
  api: FakeApiClient;
  files: FakeFileStore;
  storage: MemoryStorage;
  clock: FakeClock;
  recorder: FakeRecorder;
  order: string[];
  paused: jest.Mock;
}

function makeHarness(overrides?: Partial<RecorderSessionDeps>): Harness {
  const api = new FakeApiClient();
  const files = new FakeFileStore();
  const storage = new MemoryStorage();
  const clock = new FakeClock();
  const recorder = new FakeRecorder();
  const order: string[] = [];
  const paused = jest.fn();
  const rawSet = storage.set.bind(storage);
  storage.set = async (key: string, value: string): Promise<void> => {
    if (key === QUEUE_KEY && value.includes('"chunkSeq"'))
      order.push("persist");
    return rawSet(key, value);
  };
  let ids = 0;
  let tempFiles = 0;
  const deps: RecorderSessionDeps = {
    api: {
      uploadChunk: async (file, meta) => {
        order.push("upload");
        return api.uploadChunk(file, meta);
      },
    },
    storage,
    files,
    clock,
    recorder,
    platform: "web",
    deviceId: "mobile-1",
    chunkSeconds: 30,
    getShop: () => SHOP,
    onPaused: paused,
    writeTempFile: async (bytes) => {
      tempFiles += 1;
      return files.seedTemp(`fixture-temp-${tempFiles}.webm`, bytes);
    },
    newId: () => `client-${++ids}`,
    ...overrides,
  };
  return {
    session: new RecorderSession(deps),
    api,
    files,
    storage,
    clock,
    recorder,
    order,
    paused,
  };
}

function finishedChunk(uri: string, seq = 0): FinishedChunk {
  return {
    uri,
    fileName: `chunk-${seq}.webm`,
    durationSec: 30,
    startedAt: new Date("2026-12-06T04:30:00.000Z"),
    sampleRate: 48000,
    codec: "audio/webm",
  };
}

const ACK = { ok: true, status: 201, duplicate: false } as const;

describe("recorder session: finished chunk enqueue (R10-R13)", () => {
  it("enqueues with the next seq and checksum before any upload is attempted", async () => {
    const h = makeHarness();
    const bytes = new TextEncoder().encode("audio-bytes-0");
    const uri = h.files.seedTemp("chunk-0.webm", bytes);
    let releaseUpload: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      releaseUpload = resolve;
    });
    const gatedApi = {
      uploadChunk: async (
        file: Parameters<FakeApiClient["uploadChunk"]>[0],
        meta: Parameters<FakeApiClient["uploadChunk"]>[1],
      ) => {
        h.order.push("upload");
        await gate;
        return h.api.uploadChunk(file, meta);
      },
    };
    const session = new RecorderSession({
      api: gatedApi,
      storage: h.storage,
      files: h.files,
      clock: h.clock,
      recorder: h.recorder,
      platform: "web",
      deviceId: "mobile-1",
      chunkSeconds: 30,
      getShop: () => SHOP,
      newId: () => "client-1",
    });
    const entry = await session.handleFinishedChunk(finishedChunk(uri));
    expect(entry.seq).toBe(0);
    const persisted = JSON.parse((await h.storage.get(QUEUE_KEY)) ?? "[]") as {
      seq: number;
      meta: { checksum: string; clientChunkId: string };
    }[];
    expect(persisted).toHaveLength(1);
    expect(persisted[0]?.seq).toBe(0);
    expect(persisted[0]?.meta.checksum).toBe(checksumHex(bytes));
    expect(persisted[0]?.meta.clientChunkId).toBe("client-1");
    // Persist happened; the gated upload has not been released yet.
    expect(h.order[0]).toBe("persist");
    releaseUpload?.();
    await session.whenIdle();
    expect(h.api.uploadCalls).toHaveLength(1);
    expect(h.api.uploadCalls[0]?.meta.chunkSeq).toBe(0);
    expect(h.api.uploadCalls[0]?.meta.checksum).toBe(checksumHex(bytes));
    expect(session.snapshot()).toHaveLength(0);
  });

  it("gives the second finished chunk seq 1", async () => {
    const h = makeHarness();
    const first = h.files.seedTemp("chunk-0.webm", new Uint8Array([1]));
    const second = h.files.seedTemp("chunk-1.webm", new Uint8Array([2]));
    await h.session.handleFinishedChunk(finishedChunk(first, 0));
    await h.session.handleFinishedChunk(finishedChunk(second, 1));
    await h.session.whenIdle();
    expect(h.api.uploadCalls.map((c) => c.meta.chunkSeq)).toEqual([0, 1]);
  });
});

describe("recorder session: shop-open gate (BUG-B3-7)", () => {
  it("does not start recording while the shop switch is off", async () => {
    const h = makeHarness();
    await h.session.setShopOpen(false);
    await h.session.start();
    expect(h.recorder.calls).not.toContain("start");
    expect(h.session.getView().recorderState).toBe("idle");
  });

  it("stops recording and drains the queue when the shop switch turns off", async () => {
    const h = makeHarness();
    h.api.scriptUploads({ ok: false, status: 500, error: "down" }, ACK);
    const uri = h.files.seedTemp("chunk-0.webm", new Uint8Array([7]));
    await h.session.handleFinishedChunk(finishedChunk(uri));
    await h.session.whenIdle();
    expect(h.session.snapshot()).toHaveLength(1);
    expect(h.session.hasPending()).toBe(true);
    await h.session.start();
    expect(h.session.getView().recorderState).toBe("recording");
    await h.session.setShopOpen(false);
    expect(h.recorder.calls).toContain("stop");
    expect(h.session.getView().recorderState).toBe("stopped");
    await h.session.whenIdle();
    expect(h.api.uploadCalls).toHaveLength(2);
    expect(h.session.snapshot()).toHaveLength(0);
    expect(h.session.hasPending()).toBe(false);
  });
});

describe("recorder session: pending, failed and retry", () => {
  it("reports pending while a chunk is still queued (Uploading sticker input)", async () => {
    const h = makeHarness();
    h.api.scriptUploads({ ok: false, status: 500, error: "down" });
    const uri = h.files.seedTemp("chunk-0.webm", new Uint8Array([3]));
    await h.session.handleFinishedChunk(finishedChunk(uri));
    await h.session.whenIdle();
    expect(h.session.hasPending()).toBe(true);
    expect(h.session.getView().hasPending).toBe(true);
    expect(h.session.getView().entries[0]?.state).toBe("queued");
  });

  it("keeps a permanently failed chunk and Retry uploads it again", async () => {
    const h = makeHarness();
    h.api.scriptUploads({ ok: false, status: 415, error: "bad codec" }, ACK);
    const uri = h.files.seedTemp("chunk-0.webm", new Uint8Array([4]));
    const entry = await h.session.handleFinishedChunk(finishedChunk(uri));
    await h.session.whenIdle();
    expect(h.session.snapshot()[0]?.state).toBe("failed");
    expect(h.session.snapshot()[0]?.lastError).toBe("bad codec");
    await h.session.retry(entry.id);
    await h.session.whenIdle();
    expect(h.api.uploadCalls).toHaveLength(2);
    expect(h.session.snapshot()).toHaveLength(0);
  });
});

describe("recorder session: __DEV__ fixture (BUG-B3-4)", () => {
  it("sends the fixture through the queue; two taps produce seq 0 then 1", async () => {
    const h = makeHarness();
    await h.session.uploadFixture();
    await h.session.uploadFixture();
    await h.session.whenIdle();
    expect(h.api.uploadCalls.map((c) => c.meta.chunkSeq)).toEqual([0, 1]);
    const fixtureBytes = new TextEncoder().encode(FIXTURE_CHUNK_BYTES);
    expect(h.api.uploadCalls[0]?.meta.checksum).toBe(checksumHex(fixtureBytes));
    expect(h.api.uploadCalls[1]?.meta.checksum).toBe(checksumHex(fixtureBytes));
    expect(h.api.uploadCalls[0]?.meta.clientChunkId).not.toBe(
      h.api.uploadCalls[1]?.meta.clientChunkId,
    );
    expect(h.api.uploadCalls[0]?.meta.clientChunkId).not.toBe("fixture-dev-1");
  });
});

describe("recorder session: 401 pause and resume", () => {
  it("pauses on 401 and resume() after login uploads the kept chunk", async () => {
    const h = makeHarness();
    h.api.scriptUploads(
      { ok: false, status: 401, error: "expired", code: "UNAUTHENTICATED" },
      ACK,
    );
    const uri = h.files.seedTemp("chunk-0.webm", new Uint8Array([9]));
    await h.session.handleFinishedChunk(finishedChunk(uri));
    await h.session.whenIdle();
    expect(h.paused).toHaveBeenCalledTimes(1);
    expect(h.session.queue.isPaused).toBe(true);
    expect(h.session.snapshot()).toHaveLength(1);
    await h.session.resumeAfterLogin();
    expect(h.session.queue.isPaused).toBe(false);
    expect(h.session.snapshot()).toHaveLength(0);
  });
});

describe("recorder session: bootstrap", () => {
  it("loads persisted chunks on start and drains them", async () => {
    const h = makeHarness();
    const bytes = new TextEncoder().encode("restored");
    const meta = buildChunkMeta({
      deviceId: "mobile-1",
      shopId: "shop-1",
      chunkSeq: 4,
      startedAt: new Date("2026-12-06T04:30:00.000Z"),
      timeZone: "Asia/Kolkata",
      durationSec: 30,
      sampleRate: 48000,
      codec: "audio/webm",
      bytes,
      clientChunkId: "client-old",
    });
    h.files.files.set("file:///docs/chunks/chunk-4.webm", bytes);
    await h.storage.set(
      QUEUE_KEY,
      JSON.stringify([
        {
          id: "client-old",
          seq: 4,
          fileUri: "file:///docs/chunks/chunk-4.webm",
          fileName: "chunk-4.webm",
          meta,
          state: "queued",
          attempts: 0,
          checksumResent: false,
          createdAt: 1,
        },
      ]),
    );
    await h.session.bootstrap();
    await h.session.whenIdle();
    expect(h.api.uploadCalls).toHaveLength(1);
    expect(h.api.uploadCalls[0]?.meta.chunkSeq).toBe(4);
    expect(h.session.snapshot()).toHaveLength(0);
  });
});

// Protects: the run-time fixes that make the session work for real on
// each platform (web byte uploads, Stored rows, unique queue file
// names, recorder failures reaching the screen).
describe("platform wiring", () => {
  // Pre-fix native sent a {uri} part, which expo/fetch (SDK 58's global
  // fetch) rejects: chunks never left an Android phone.
  it("every platform uploads the queued bytes, never a bare file URI", async () => {
    const web = makeHarness({ platform: "web" });
    const w = web.files.seedTemp("w.webm", new Uint8Array([5, 6]));
    await web.session.handleFinishedChunk(finishedChunk(w));
    await web.session.whenIdle();
    expect(web.api.uploadCalls[0]?.file.uri).toBeUndefined();
    expect(Array.from(web.api.uploadCalls[0]?.file.bytes ?? [])).toEqual([
      5, 6,
    ]);

    for (const platform of ["android", "ios"] as const) {
      const native = makeHarness({ platform });
      const n = native.files.seedTemp("n.webm", new Uint8Array([7]));
      await native.session.handleFinishedChunk(finishedChunk(n));
      await native.session.whenIdle();
      expect(native.api.uploadCalls[0]?.file.uri).toBeUndefined();
      expect(Array.from(native.api.uploadCalls[0]?.file.bytes ?? [])).toEqual([
        7,
      ]);
    }
  });

  // Pre-fix every install sent the fixed "mobile-1", so a second
  // install's chunk 0 was refused as CHUNK_CONFLICT and never stored.
  it("sends the loaded per-install deviceId, loading it only once", async () => {
    const load = jest.fn(async () => "mobile-1-android-ab12cd34");
    const h = makeHarness({ platform: "android", deviceId: load });
    for (const name of ["a.webm", "b.webm"]) {
      const uri = h.files.seedTemp(name, new Uint8Array([1]));
      await h.session.handleFinishedChunk(finishedChunk(uri));
    }
    await h.session.whenIdle();
    expect(load).toHaveBeenCalledTimes(1);
    expect(
      h.api.uploadCalls.map((c) => [c.meta.deviceId, c.meta.chunkSeq]),
    ).toEqual([
      ["mobile-1-android-ab12cd34", 0],
      ["mobile-1-android-ab12cd34", 1],
    ]);
  });

  it("an acknowledged chunk stays visible as Stored (uploaded), not pending", async () => {
    const h = makeHarness();
    const uri = h.files.seedTemp("s.webm", new Uint8Array([1]));
    const entry = await h.session.handleFinishedChunk(finishedChunk(uri));
    await h.session.whenIdle();
    const view = h.session.getView();
    expect(view.entries.map((e) => [e.id, e.state])).toEqual([
      [entry.id, "uploaded"],
    ]);
    expect(view.hasPending).toBe(false);
    expect(h.files.files.has(entry.fileUri)).toBe(false);
  });

  it("a failed upload is never shown as Stored", async () => {
    const h = makeHarness();
    h.api.scriptUploads({
      ok: false,
      status: 415,
      code: "UNSUPPORTED_CODEC",
      error: "bad",
    });
    const uri = h.files.seedTemp("f.webm", new Uint8Array([1]));
    await h.session.handleFinishedChunk(finishedChunk(uri));
    await h.session.whenIdle();
    expect(h.session.getView().entries.map((e) => e.state)).toEqual(["failed"]);
  });

  it("queue file names are unique per chunk, so a daily seq reset cannot overwrite", async () => {
    const h = makeHarness({ platform: "android" });
    h.api.scriptUploads({ ok: false, code: "NETWORK", error: "down" });
    const day1 = h.files.seedTemp("d1.webm", new Uint8Array([1]));
    const a = await h.session.handleFinishedChunk(finishedChunk(day1));
    const day2 = h.files.seedTemp("d2.webm", new Uint8Array([2]));
    const b = await h.session.handleFinishedChunk({
      ...finishedChunk(day2),
      startedAt: new Date("2026-12-07T04:30:00.000Z"),
    });
    expect(a.seq).toBe(0);
    expect(b.seq).toBe(0);
    expect(a.fileName).not.toBe(b.fileName);
    expect(a.fileName).toContain(a.id);
    expect(Array.from(await h.files.readBytes(a.fileUri))).toEqual([1]);
    expect(Array.from(await h.files.readBytes(b.fileUri))).toEqual([2]);
  });

  it("a recorder failure outside a call reaches the view and its stopped state", async () => {
    let fail: ((e: Error) => void) | null = null;
    const h = makeHarness();
    const rec = h.recorder as typeof h.recorder & {
      setErrorHandler: (fn: ((e: Error) => void) | null) => void;
    };
    rec.setErrorHandler = (fn) => {
      fail = fn;
    };
    const session = new RecorderSession({
      api: h.api,
      storage: h.storage,
      files: h.files,
      clock: h.clock,
      recorder: rec,
      platform: "web",
      deviceId: "mobile-1",
      chunkSeconds: 30,
      getShop: () => SHOP,
    });
    await session.start();
    expect(session.getView().recorderState).toBe("recording");
    rec.state = "stopped";
    fail!(new Error("WebAudioRecorder: chunk rotation failed: boom"));
    expect(session.getView().recorderError).toMatch(/rotation failed/);
    expect(session.getView().recorderState).toBe("stopped");
  });
});

// Protects (v3, no default account): a chunk is never stamped with a made-up shop. Audio
// finished after a sign-out stays with the shop that recorded it; with no shop ever signed in
// nothing is queued.
describe("recorder session: chunk shop", () => {
  it("a chunk finished after sign-out keeps the last signed-in shop", async () => {
    let shop: { id: string; timezone: string } | null = {
      id: "shop-84ca",
      timezone: "Asia/Kolkata",
    };
    const h = makeHarness({ getShop: () => shop });
    const first = h.files.seedTemp("a.webm", new TextEncoder().encode("a"));
    await h.session.handleFinishedChunk(finishedChunk(first, 0));
    shop = null;
    const second = h.files.seedTemp("b.webm", new TextEncoder().encode("b"));
    const entry = await h.session.handleFinishedChunk(finishedChunk(second, 1));
    expect(entry.meta.shopId).toBe("shop-84ca");
  });

  it("with no shop ever signed in, the chunk is refused and nothing is queued", async () => {
    const h = makeHarness({ getShop: () => null });
    const uri = h.files.seedTemp("c.webm", new TextEncoder().encode("c"));
    await expect(
      h.session.handleFinishedChunk(finishedChunk(uri)),
    ).rejects.toThrow("No signed-in shop");
    expect(h.session.snapshot()).toHaveLength(0);
    expect(await h.storage.get(QUEUE_KEY)).toBeNull();
  });
});
