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
    fallbackShopId: "shop-1",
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
      fallbackShopId: "shop-1",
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
