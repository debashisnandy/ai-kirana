/**
 * QA B2 tests (guide §6/§7, §9.2 lib rows): edges the dev suites do not
 * already pin — corrupt seq state, 429 retry, upload-401 token clear,
 * exhaustive recorder matrix, i18n key-set parity, invalid-input honesty.
 * Must never: fake an ack, accept ₹0 for an unknown amount, or pass on a
 * web-only operation.
 */
import { createApiClient } from "./api";
import { buildChunkMeta, checksumHex, ChunkSequencer } from "./chunker";
import { formatDay, isoDateIn, shopDayMonth, shopTime } from "./dates";
import {
  clampChunkSec,
  formatAmount,
  formatINR,
  normalizeChunkDurationSec,
  splitIntoChunks,
} from "./helpers";
import { DICTS, translate } from "./i18n";
import {
  chunkFileName,
  RECORDER_OPTIONS,
  transition,
  type RecorderEvent,
  type RecorderState,
} from "./recorder";
import { createTokenStore, MemoryStorage } from "./storage";
import { UploadQueue, type UploadQueueDeps } from "./uploadQueue";
import { FakeApiClient, FakeClock, FakeFileStore } from "../testing/fakes";

const BASE = "http://10.0.2.2:8080";
const DAY = new Date("2026-12-04T10:00:00+05:30");

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function queueSetup() {
  const api = new FakeApiClient();
  const files = new FakeFileStore();
  const clock = new FakeClock();
  const storage = new MemoryStorage();
  const deps: UploadQueueDeps = {
    api,
    storage,
    files,
    clock,
    random: () => 0,
  };
  return { api, files, clock, storage, queue: new UploadQueue(deps) };
}

async function enqueueSeq(
  s: ReturnType<typeof queueSetup>,
  seq: number,
): Promise<string> {
  const temp = s.files.seedTemp(
    `chunk-${seq}.webm`,
    new TextEncoder().encode(`chunk-${seq}`),
  );
  const entry = await s.queue.enqueue({
    tempUri: temp,
    fileName: `chunk-${seq}.webm`,
    meta: {
      deviceId: "mobile-1",
      shopId: "shop-1",
      chunkSeq: seq,
      startedAt: "2026-12-04T10:00:00+05:30",
      durationSec: 30,
      sampleRate: 48000,
      codec: "audio/webm",
      checksum: `sum-${seq}`,
      clientChunkId: `c-${seq}`,
    },
  });
  return entry.fileUri;
}

// Protects: checksum is the real SHA-256, incl. the empty-bytes vector (B2-D1).
describe("QA B2 chunker honesty", () => {
  it("checksumHex of empty bytes is the SHA-256 empty vector", () => {
    expect(checksumHex(new Uint8Array(0))).toBe(
      "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
    );
  });

  // Protects: a negative measured duration never reaches the server (B2-N2).
  it("buildChunkMeta normalises a negative duration to 0", () => {
    const meta = buildChunkMeta({
      deviceId: "mobile-1",
      shopId: "shop-1",
      chunkSeq: 0,
      startedAt: DAY,
      timeZone: "Asia/Kolkata",
      durationSec: -3,
      sampleRate: 48000,
      codec: "audio/webm",
      bytes: new TextEncoder().encode("x"),
      clientChunkId: "c-0",
    });
    expect(meta.durationSec).toBe(0);
    expect(meta.startedAt).toBe("2026-12-04T10:00:00+05:30");
  });

  // Protects: corrupt persisted seq never throws; it restarts at 0 (B2-N1).
  it.each(["{not json", '{"day":"2026-12-04","next":-1}', '{"day":1}'])(
    "corrupt seq state %j restarts at 0 without throwing",
    async (raw) => {
      const storage = new MemoryStorage();
      await storage.set("chunkSeqState:mobile-1", raw);
      const seq = new ChunkSequencer(storage, "mobile-1", "Asia/Kolkata");
      await expect(seq.next(DAY)).resolves.toBe(0);
      await expect(seq.peek(DAY)).resolves.toBe(1);
    },
  );

  // Protects: peek never consumes a sequence number (B2-D2).
  it("peek is repeatable and does not consume", async () => {
    const seq = new ChunkSequencer(
      new MemoryStorage(),
      "mobile-1",
      "Asia/Kolkata",
    );
    await expect(seq.peek(DAY)).resolves.toBe(0);
    await expect(seq.peek(DAY)).resolves.toBe(0);
    await expect(seq.next(DAY)).resolves.toBe(0);
  });
});

// Protects: chunk-length and duration limits clamp exactly as §7.3 says (B2-N2).
describe("QA B2 limits", () => {
  it.each([
    [29, 30],
    [30, 30],
    [60, 60],
    [61, 60],
    [Number.NaN, 45],
    [Number.POSITIVE_INFINITY, 45],
  ])("clampChunkSec(%s) → %s", (input, want) => {
    expect(clampChunkSec(input)).toBe(want);
  });

  it.each([
    [0, 0],
    [-5, 0],
    [Number.NaN, 0],
    [30.4, 30],
    [30.5, 31],
  ])("normalizeChunkDurationSec(%s) → %s", (input, want) => {
    expect(normalizeChunkDurationSec(input)).toBe(want);
  });

  it("splitIntoChunks of invalid totals is empty; partial tail is kept", () => {
    expect(splitIntoChunks(0)).toEqual([]);
    expect(splitIntoChunks(-10)).toEqual([]);
    expect(splitIntoChunks(Number.NaN)).toEqual([]);
    expect(splitIntoChunks(65, 30)).toEqual([30, 30, 5]);
  });
});

// Protects: unknown amounts are never ₹0 and never blank (B2-D7/B2-N6).
describe("QA B2 money honesty", () => {
  it.each([null, undefined, Number.NaN, Number.POSITIVE_INFINITY])(
    "formatAmount(%s) is 'amount unclear'",
    (amount) => {
      expect(formatAmount(amount as never)).toBe("amount unclear");
    },
  );

  it("a real zero is ₹0; Indian grouping is preserved", () => {
    expect(formatAmount(0)).toBe("₹0");
    expect(formatINR(120000)).toBe("₹1,20,000");
    expect(formatINR(null)).toBe("—");
  });
});

// Protects: invalid timestamps degrade to empty/null, never throw (B2-N6).
describe("QA B2 date invalid input", () => {
  it("invalid timestamps give empty/null, valid ones format in shop zone", () => {
    expect(shopTime("not-a-date", "Asia/Kolkata", "en-IN")).toBe("");
    expect(shopTime("", "Asia/Kolkata", "en-IN")).toBe("");
    expect(shopDayMonth("not-a-date", "Asia/Kolkata")).toBe("");
    expect(isoDateIn("not-a-date", "Asia/Kolkata")).toBeNull();
    expect(isoDateIn("", "Asia/Kolkata")).toBeNull();
    expect(formatDay("garbage", "en-IN")).toBe("garbage");
    expect(shopDayMonth("2026-12-04T10:00:00+05:30", "Asia/Kolkata")).toBe(
      "04/12",
    );
  });
});

// Protects: en/bn/hi ship identical key sets; fallback never throws (B2-D7/N6).
describe("QA B2 i18n parity", () => {
  it("en, bn and hi have exactly the same keys", () => {
    const en = Object.keys(DICTS["en-IN"] ?? {}).sort();
    expect(Object.keys(DICTS["bn-IN"] ?? {}).sort()).toEqual(en);
    expect(Object.keys(DICTS["hi-IN"] ?? {}).sort()).toEqual(en);
    // v3 P8: -7 password-form keys, +16 Google sign-in / set-up keys.
    // v3 P8 splash: +1 (splash.checking, mobile only).
    // P21 adds seven processing stages and fifteen review labels.
    expect(en).toHaveLength(287);
  });

  it("unknown key/lang falls back without throwing", () => {
    expect(translate("bn-IN", "no.such.key")).toBe("no.such.key");
    expect(translate("xx-XX", "nav.today")).toBe(DICTS["en-IN"]?.["nav.today"]);
    expect(translate("en-IN", "process.result", { state: "DONE" })).toContain(
      "DONE",
    );
  });
});

// Protects: every illegal recorder transition is a no-op (B2-N7, exhaustive).
describe("QA B2 recorder matrix", () => {
  const legal = new Set([
    "idle:start",
    "recording:pause",
    "paused:resume",
    "recording:stop",
    "paused:stop",
    "stopped:reset",
  ]);
  const states: RecorderState[] = ["idle", "recording", "paused", "stopped"];
  const events: RecorderEvent[] = ["start", "pause", "resume", "stop", "reset"];

  it("all 14 illegal pairs return the same state", () => {
    let illegal = 0;
    for (const s of states)
      for (const e of events) {
        if (legal.has(`${s}:${e}`)) continue;
        illegal += 1;
        expect(transition(s, e)).toBe(s);
      }
    expect(illegal).toBe(14);
  });

  // Protects: no platform records a codec the backend would 415 (B2-N7).
  it("every platform codec is backend-allowed and never .m4a", () => {
    const allowed = new Set([
      "audio/webm",
      "audio/wav",
      "audio/ogg",
      "audio/mpeg",
    ]);
    for (const opts of Object.values(RECORDER_OPTIONS)) {
      expect(allowed.has(opts.codec)).toBe(true);
      expect(opts.extension).not.toBe("m4a");
    }
    expect(chunkFileName(0, "ios")).toBe("chunk-0.wav");
  });
});

// Protects: 429 retries with backoff; queue edge calls are safe (B2-N3/N9).
describe("QA B2 upload queue edges", () => {
  it("429 is retryable: backs off 1s, second drain acks and deletes", async () => {
    const s = queueSetup();
    s.api.scriptUploads(
      { ok: false, status: 429, code: "RATE_LIMITED", error: "slow down" },
      { ok: true, status: 201, duplicate: false },
    );
    const uri = await enqueueSeq(s, 0);
    await s.queue.drain();
    expect(s.clock.sleeps).toEqual([1000]);
    expect(s.queue.snapshot()).toHaveLength(1);
    await s.queue.drain();
    expect(s.queue.snapshot()).toHaveLength(0);
    expect(s.files.removed).toContain(uri);
  });

  it("hasPending tracks queued entries; retryFailed no-ops safely", async () => {
    const s = queueSetup();
    expect(s.queue.hasPending()).toBe(false);
    await enqueueSeq(s, 0);
    expect(s.queue.hasPending()).toBe(true);
    await s.queue.retryFailed("no-such-id");
    await s.queue.retryFailed("c-0");
    expect(s.queue.snapshot()[0]?.state).toBe("queued");
    await s.queue.drain();
    expect(s.queue.hasPending()).toBe(false);
  });

  // Protects (BUG-B2-2 fixed): the queue exposes no discard that
  // deletes without a server ack — an unacknowledged chunk survives.
  it("queue has no discard: unacknowledged chunk entry and file survive", async () => {
    const s = queueSetup();
    const uri = await enqueueSeq(s, 0);
    const asRecord = s.queue as unknown as Record<string, unknown>;
    expect(asRecord["discard"]).toBeUndefined();
    expect(s.api.uploadCalls).toHaveLength(0);
    expect(s.queue.snapshot()).toHaveLength(1);
    expect(s.files.removed).not.toContain(uri);
    expect(s.files.files.has(uri)).toBe(true);
  });
});

// Protects: upload 401 clears the token like GraphQL UNAUTH (B2-N5).
describe("QA B2 api auth failure", () => {
  it("uploadChunk 401 clears token, fires callback, returns not-ok", async () => {
    const storage = new MemoryStorage();
    const tokenStore = createTokenStore(storage);
    await tokenStore.setToken("tok-1");
    const fired: string[] = [];
    const client = createApiClient({
      baseUrl: BASE,
      tokenStore,
      fetchFn: (async () =>
        jsonResponse(
          { error: { message: "login required", code: "UNAUTHENTICATED" } },
          401,
        )) as typeof fetch,
      onUnauthenticated: () => fired.push("fired"),
    });
    const result = await client.uploadChunk(
      { bytes: new Uint8Array([1]), name: "chunk-0.webm" },
      {
        deviceId: "mobile-1",
        shopId: "shop-1",
        chunkSeq: 0,
        startedAt: "2026-12-04T10:00:00+05:30",
        durationSec: 30,
        sampleRate: 48000,
        codec: "audio/webm",
        checksum: "abc",
        clientChunkId: "c-0",
      },
    );
    expect(result.ok).toBe(false);
    expect(result.code).toBe("UNAUTHENTICATED");
    await expect(tokenStore.getToken()).resolves.toBeNull();
    expect(fired).toEqual(["fired"]);
  });
});
