/**
 * Independent guide acceptance probes. These intentionally assert the guide,
 * not current defects. Run separately from the release suite (see dev log).
 * Must never access hardware/network or weaken the production release gate.
 */
import { UploadQueue, type Clock } from "/app/src/lib/uploadQueue";
import { FakeApiClient, MemoryStorage } from "/app/src/testing/fakes";
import { WebChunkFileStore } from "/app/src/features/recorder/webChunkFileStore";
import { ExpoAudioRecorder, type NativeAudioModule } from "/app/src/features/recorder/expoAudioRecorder";

const meta = (seq = 0, day = "2026-12-06", id = "first") => ({
  deviceId: "mobile-1", shopId: "shop-1", chunkSeq: seq,
  startedAt: `${day}T10:00:00+05:30`, durationSec: 30, sampleRate: 48000,
  codec: "audio/webm", checksum: "checksum", clientChunkId: id,
});

function setup(clock: Clock = { now: () => 1, sleep: async () => {} }) {
  const bytes = new Map<string, Uint8Array>();
  const files = new WebChunkFileStore({
    db: {
      put: async (name, value) => { bytes.set(name, value); },
      get: async (name) => bytes.get(name),
      delete: async (name) => { bytes.delete(name); },
    },
    fetchBytes: async (uri) => new Uint8Array([uri === "first" ? 1 : 2]),
    revokeTempUrl: () => {},
  });
  const api = new FakeApiClient();
  const queue = new UploadQueue({ api, files, storage: new MemoryStorage(), clock, random: () => 0 });
  return { queue, api, files };
}

it("W1 starts with the installed expo-audio AudioModule.AudioRecorder export", async () => {
  const rec = new ExpoAudioRecorder({
    platform: "android", chunkSeconds: 30,
    loadModule: () => ({
      AudioModule: {
        AudioRecorder: class {
          uri = "file:///test.webm";
          async prepareToRecordAsync() {}
          record() {}
          async stop() {}
        },
        requestRecordingPermissionsAsync: async () => ({ granted: true }),
        setAudioModeAsync: async () => {},
      },
    }) as unknown as NativeAudioModule,
    loadKeepAwake: () => ({ activateKeepAwakeAsync: async () => {}, deactivateKeepAwake: () => {} }),
    setTimeoutFn: () => 1, clearTimeoutFn: () => {},
  });
  await expect(rec.start()).resolves.toBeUndefined();
  await rec.stop();
});

it("W2/R11 preserves yesterday's unacknowledged bytes when sequence restarts at zero", async () => {
  const { queue, files } = setup();
  const old = await queue.enqueue({ tempUri: "first", fileName: "chunk-0.webm", meta: meta(0, "2026-12-05") });
  await queue.enqueue({ tempUri: "second", fileName: "chunk-0.webm", meta: meta(0, "2026-12-06", "second") });
  expect(await files.readBytes(old.fileUri)).toEqual(new Uint8Array([1]));
});

it("W3 sends browser chunk bytes to the multipart client, not an IndexedDB URI", async () => {
  const { queue, api } = setup();
  await queue.enqueue({ tempUri: "first", fileName: "chunk-0.webm", meta: meta() });
  await queue.drain();
  expect(api.uploadCalls[0]?.file.bytes).toEqual(new Uint8Array([1]));
});

it("W3 retains the acknowledged row so the Record screen can display Stored", async () => {
  const { queue } = setup();
  await queue.enqueue({ tempUri: "first", fileName: "chunk-0.webm", meta: meta() });
  await queue.drain();
  expect(queue.snapshot()[0]?.state).toBe("uploaded");
});

it("W4 drain returns before retry backoff elapses", async () => {
  let release = () => {};
  const { queue, api } = setup({ now: () => 1, sleep: () => new Promise<void>((resolve) => { release = resolve; }) });
  api.scriptUploads({ ok: false, status: 503 });
  await queue.enqueue({ tempUri: "first", fileName: "chunk-0.webm", meta: meta() });
  let settled = false;
  const draining = queue.drain().then(() => { settled = true; });
  for (let n = 0; n < 30; n++) await Promise.resolve();
  const returnedBeforeBackoff = settled;
  release();
  await draining;
  expect(returnedBeforeBackoff).toBe(true);
});

it("W4 schedules another attempt after backoff without requiring a new user action", async () => {
  const { queue, api } = setup();
  api.scriptUploads({ ok: false, status: 503 }, { ok: true, status: 201 });
  await queue.enqueue({ tempUri: "first", fileName: "chunk-0.webm", meta: meta() });
  await queue.drain();
  for (let n = 0; n < 30; n++) await Promise.resolve();
  expect(api.uploadCalls).toHaveLength(2);
});

it("R14 uploads oldest day first even when today's sequence is lower", async () => {
  const { queue, api } = setup();
  await queue.enqueue({ tempUri: "first", fileName: "chunk-4.webm", meta: meta(4, "2026-12-05") });
  await queue.enqueue({ tempUri: "second", fileName: "chunk-0.webm", meta: meta(0, "2026-12-06", "second") });
  await queue.drain();
  expect(api.uploadCalls.map((call) => call.meta.clientChunkId)).toEqual(["first", "second"]);
});
