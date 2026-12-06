/**
 * Recorder session (guide §4 W3). Responsibility: own the app's one
 * UploadQueue and ChunkSequencer, feed every finished chunk through
 * sequencer -> bytes -> buildChunkMeta -> queue.enqueue (persist first,
 * R10) and kick a drain that never blocks recording, and expose the
 * queue/recorder state the Record screen renders.
 * Must never: upload before persisting, hard-code a chunkSeq or
 * clientChunkId, delete a chunk file (the queue deletes only on ack,
 * R11), fake a queued/uploaded state, or record while the shop switch
 * is off (contract §5.5 rule 4).
 * R21 note: host node_modules was absent at write time, so installed
 * versions come from mobile/package-lock.json (expo-file-system
 * 19.0.24, SDK 54); the native temp-file writer below feature-detects
 * the SDK 54 File/Paths API first and the legacy string API second,
 * and the Docker tsc gate verifies this module compiles.
 */
import React, {
  createContext,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useState,
} from "react";
import { AppState, Platform } from "react-native";
import { useRouter } from "expo-router";
import type { ApiClient } from "../../lib/api";
import { buildChunkMeta, ChunkSequencer } from "../../lib/chunker";
import { api } from "../../lib/client";
import { config } from "../../lib/config";
import { shopDate } from "../../lib/dates";
import { resolveDeviceId } from "../../lib/deviceId";
import {
  chunkFileName,
  queueFileName,
  recorderOptionsFor,
  type AudioRecorder,
  type FinishedChunk,
  type RecorderPlatform,
  type RecorderState,
} from "../../lib/recorder";
import type { Storage } from "../../lib/storage";
import { asyncStorage } from "../../lib/storage";
import {
  systemClock,
  UploadQueue,
  type ChunkFileStore,
  type Clock,
  type QueueEntry,
} from "../../lib/uploadQueue";
import { useSession } from "../auth/session";
import { setProcessNowQueue } from "../processing/processNow";
import { createExpoAudioRecorder } from "./expoAudioRecorder";
import { expoChunkFileStore } from "./expoChunkFileStore";
import { createWebAudioRecorder } from "./webAudioRecorder";
import { webChunkFileStore } from "./webChunkFileStore";

/** Bytes the __DEV__ fixture records (guide §4 W3, BUG-B3-4). */
export const FIXTURE_CHUNK_BYTES = "FIXTURE:hi-credit-suresh";

/**
 * New unique clientChunkId (R12: never a hard-coded id). Uses
 * crypto.randomUUID when the runtime offers it; otherwise an
 * RFC 4122 v4-shaped id from Math.random (uniqueness, not secrecy,
 * is what the contract needs). Side effects: none.
 */
export function newClientChunkId(): string {
  const cryptoLike = (globalThis as { crypto?: { randomUUID?: () => string } })
    .crypto;
  if (cryptoLike?.randomUUID) return cryptoLike.randomUUID();
  return "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, (c) => {
    const r = Math.floor(Math.random() * 16);
    const v = c === "x" ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

/** Shop identity the session records for (guide §4 W3 step 3). */
export interface RecorderShop {
  id: string;
  timezone?: string;
}

/** Dependencies for one recorder session (all injected; fakes in tests). */
export interface RecorderSessionDeps {
  api: Pick<ApiClient, "uploadChunk">;
  storage: Storage;
  files: ChunkFileStore;
  clock: Clock;
  recorder: AudioRecorder;
  platform: RecorderPlatform;
  /**
   * This install's deviceId, or a loader for it (production resolves
   * the stored per-install id; see lib/deviceId). Loaded once.
   */
  deviceId: string | (() => Promise<string>);
  /** Already clamped 30-60 (config.chunkSeconds). */
  chunkSeconds: number;
  /** Current logged-in shop, or null before login / after logout. */
  getShop: () => RecorderShop | null;
  /** Fired when a 401 pauses the queue (provider routes to Login). */
  onPaused?: () => void;
  /** Writes fixture bytes to a temp file; defaults per platform. */
  writeTempFile?: (bytes: Uint8Array) => Promise<string>;
  /** clientChunkId source; defaults to {@link newClientChunkId}. */
  newId?: () => string;
  /**
   * Retry timer for the queue (production: setTimeout). Omitted in
   * tests, where drain() waits out backoff on the fake Clock instead.
   */
  scheduleRetry?: (run: () => void, ms: number) => void;
}

/** How many acknowledged ("Stored") rows the Record screen keeps. */
export const MAX_STORED_ROWS = 20;

/** Immutable view the Record screen renders from (R17). */
export interface RecorderSessionView {
  recorderState: RecorderState;
  entries: QueueEntry[];
  shopOpen: boolean;
  /** Last recorder/enqueue failure message, or null (never faked away). */
  recorderError: string | null;
  hasPending: boolean;
}

/** True when an error message means the microphone was refused. */
export function isMicDeniedError(message: string | null): boolean {
  return (
    message !== null &&
    (message.includes("micDenied") || message.includes("permission"))
  );
}

type Listener = (view: RecorderSessionView) => void;

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** Standard base64 of bytes (for the legacy file-system writer). */
function base64Encode(bytes: Uint8Array): string {
  const alphabet =
    "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  let out = "";
  for (let i = 0; i < bytes.length; i += 3) {
    const a = bytes[i] ?? 0;
    const b = bytes[i + 1] ?? 0;
    const c = bytes[i + 2] ?? 0;
    out += alphabet[a >> 2];
    out += alphabet[((a & 3) << 4) | (b >> 4)];
    out += i + 1 < bytes.length ? alphabet[((b & 15) << 2) | (c >> 6)] : "=";
    out += i + 2 < bytes.length ? alphabet[c & 63] : "=";
  }
  return out;
}

/** Structural slice of expo-file-system used for temp writes (SDK 54). */
interface TempFsModule {
  File?: new (
    directory: unknown,
    name: string,
  ) => { uri: string; write: (data: Uint8Array) => void };
  Paths?: { cache: unknown };
  cacheDirectory?: string | null;
  writeAsStringAsync?: (
    uri: string,
    contents: string,
    options?: { encoding?: string },
  ) => Promise<void>;
  EncodingType?: { Base64: string };
}

/**
 * Native temp-file writer for the fixture: puts bytes in the cache
 * directory (the queue store moves the file into the document chunks/
 * directory on enqueue, so nothing queued ever lives in cache).
 * Errors: rejects clearly when no known file-system API exists.
 * Side effects: one temp file write.
 */
export async function writeNativeTempFile(
  bytes: Uint8Array,
  fileName: string,
): Promise<string> {
  const mod = (await import("expo-file-system")) as unknown as TempFsModule;
  if (mod.File && mod.Paths?.cache) {
    const file = new mod.File(mod.Paths.cache, fileName);
    file.write(bytes.slice());
    return file.uri;
  }
  if (mod.cacheDirectory && mod.writeAsStringAsync) {
    const uri = `${mod.cacheDirectory}${fileName}`;
    await mod.writeAsStringAsync(uri, base64Encode(bytes), {
      encoding: mod.EncodingType?.Base64 ?? "base64",
    });
    return uri;
  }
  throw new Error(
    "RecorderSession: no expo-file-system API available to write a temporary chunk file",
  );
}

/**
 * Web temp-file writer for the fixture: a blob: URL the web chunk
 * store reads (and revokes) on moveIntoQueue. Side effects: one
 * object URL, released by the store after the move.
 */
export function writeWebTempFile(bytes: Uint8Array): Promise<string> {
  const blob = new Blob([bytes.slice().buffer as ArrayBuffer], {
    type: "audio/webm",
  });
  return Promise.resolve(URL.createObjectURL(blob));
}

/**
 * The W3 session. Invariants: every finished chunk is persisted via
 * queue.enqueue BEFORE any upload attempt (R10); chunkSeq comes only
 * from the sequencer (R12) and the checksum from the exact bytes read
 * back through the file store (R13); drains are kicked, never awaited
 * by the recording path, and run one at a time inside the queue.
 */
export class RecorderSession {
  /** The one upload queue (Process Now gates on it via W5's seam). */
  readonly queue: UploadQueue;
  private readonly newId: () => string;
  private cachedSequencer: {
    tz: string;
    deviceId: string;
    seq: ChunkSequencer;
  } | null = null;
  private deviceIdPromise: Promise<string> | null = null;
  /** Last signed-in shop seen; chunks finished after a sign-out keep it. */
  private lastShop: RecorderShop | null = null;
  private readonly sizes = new Map<string, number>();
  private readonly listeners = new Set<Listener>();
  private drainChain: Promise<void> = Promise.resolve();
  private entries: QueueEntry[] = [];
  /** Acknowledged this app session, newest first (files already deleted). */
  private stored: QueueEntry[] = [];
  private recorderState: RecorderState;
  private shopOpen = true;
  private recorderError: string | null = null;

  /**
   * Create the session and register the finished-chunk sink on the
   * recorder. Side effects: none until start()/bootstrap() are called.
   */
  constructor(private readonly deps: RecorderSessionDeps) {
    this.newId = deps.newId ?? newClientChunkId;
    this.recorderState = deps.recorder.state;
    this.queue = new UploadQueue({
      api: deps.api,
      storage: deps.storage,
      files: deps.files,
      clock: deps.clock,
      onPaused: deps.onPaused,
      // Always upload bytes: web chunks live in IndexedDB, and on native
      // expo/fetch rejects React Native {uri} file parts.
      uploadAsBytes: true,
      scheduleRetry: deps.scheduleRetry,
      onChange: (entries) => {
        this.entries = entries;
        this.notify();
      },
      onUploaded: (entry) => {
        // Server acknowledged (201 / 200 duplicate): show it as Stored.
        this.stored = [entry, ...this.stored].slice(0, MAX_STORED_ROWS);
        this.notify();
      },
    });
    deps.recorder.setChunkHandler?.((chunk) => {
      void this.handleFinishedChunk(chunk).catch((error: unknown) => {
        this.recorderError = errorMessage(error);
        this.notify();
      });
    });
    deps.recorder.setErrorHandler?.((error) => {
      // Rotation/MediaRecorder failure: the recorder has stopped itself.
      this.recorderError = error.message;
      this.recorderState = deps.recorder.state;
      this.notify();
    });
  }

  /** Current immutable view for the screen. Side effects: none. */
  getView(): RecorderSessionView {
    return {
      recorderState: this.recorderState,
      entries: this.rows(),
      shopOpen: this.shopOpen,
      recorderError: this.recorderError,
      hasPending: this.queue.hasPending(),
    };
  }

  /** Subscribe to view changes; returns the unsubscribe function. */
  subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  /**
   * Rows for the screen: queue entries plus this session's Stored
   * (acknowledged) chunks, oldest first. Side effects: none.
   */
  private rows(): QueueEntry[] {
    if (this.stored.length === 0) return this.entries;
    const live = new Set(this.entries.map((e) => e.id));
    return [
      ...this.entries,
      ...this.stored.filter((e) => !live.has(e.id)),
    ].sort(
      (a, b) =>
        Date.parse(a.meta.startedAt) - Date.parse(b.meta.startedAt) ||
        a.seq - b.seq,
    );
  }

  /** Current queue entries, oldest first. Side effects: none. */
  snapshot(): QueueEntry[] {
    return this.queue.snapshot();
  }

  /** True while any chunk is queued or uploading. Side effects: none. */
  hasPending(): boolean {
    return this.queue.hasPending();
  }

  /** Byte size of a queued chunk when known (R17 row body). */
  byteSize(id: string): number | undefined {
    return this.sizes.get(id);
  }

  /**
   * App-start / foreground refresh: load persisted entries, learn
   * their sizes, and drain. Errors from load propagate to the caller.
   * Side effects: storage reads, file reads, upload attempts.
   */
  async bootstrap(): Promise<void> {
    this.entries = await this.queue.load();
    await this.primeSizes();
    this.notify();
    this.kickDrain();
  }

  /** Same refresh as bootstrap (app returned to the foreground). */
  async refresh(): Promise<void> {
    await this.bootstrap();
  }

  /**
   * Resume after login (the 401 pause, R14): clears the pause and
   * drains the kept chunks. Side effects: upload attempts.
   */
  async resumeAfterLogin(): Promise<void> {
    await this.queue.resume();
    this.entries = this.queue.snapshot();
    this.notify();
  }

  /**
   * Resolves when every drain kicked so far has settled. Tests and
   * teardown use it; the recording path never awaits it. Side
   * effects: none.
   */
  whenIdle(): Promise<void> {
    return this.drainChain;
  }

  /**
   * Start recording. No-op while the shop switch is off (contract
   * §5.5 rule 4, BUG-B3-7). A refused microphone stays idle and lands
   * in view.recorderError for the screen's Notice. Never throws.
   * Side effects: recorder start, keep-awake/audio mode on device.
   */
  async start(): Promise<void> {
    if (!this.shopOpen) return;
    this.recorderError = null;
    try {
      await this.deps.recorder.start();
    } catch (error) {
      this.recorderError = errorMessage(error);
      // The screen shows a translated summary; keep the cause for logs.
      console.warn("Recorder start failed:", this.recorderError);
    }
    this.recorderState = this.deps.recorder.state;
    this.notify();
  }

  /** Pause recording (pause time never counts toward rotation). */
  async pause(): Promise<void> {
    try {
      await this.deps.recorder.pause();
    } catch (error) {
      this.recorderError = errorMessage(error);
    }
    this.recorderState = this.deps.recorder.state;
    this.notify();
  }

  /** Resume a paused recording. */
  async resume(): Promise<void> {
    try {
      await this.deps.recorder.resume();
    } catch (error) {
      this.recorderError = errorMessage(error);
    }
    this.recorderState = this.deps.recorder.state;
    this.notify();
  }

  /**
   * Stop recording. The recorder hands the final partial chunk to the
   * session, which enqueues and drains it; stop also kicks a drain so
   * chunks queued earlier keep moving. Never throws. Side effects:
   * recorder stop, upload attempts.
   */
  async stop(): Promise<void> {
    try {
      await this.deps.recorder.stop();
    } catch (error) {
      this.recorderError = errorMessage(error);
    }
    this.recorderState = this.deps.recorder.state;
    this.notify();
    this.kickDrain();
  }

  /**
   * The shop-open switch. Turning it off while recording or paused
   * stops recording, finishes the chunk and drains the queue
   * (contract §5.5 rule 4). Side effects: see stop().
   */
  async setShopOpen(open: boolean): Promise<void> {
    this.shopOpen = open;
    this.notify();
    if (
      !open &&
      (this.recorderState === "recording" || this.recorderState === "paused")
    ) {
      await this.stop();
    }
  }

  /**
   * Steps 1-5 of guide §4 W3 for one finished chunk: next seq from
   * the sequencer, exact bytes through the file store, buildChunkMeta
   * (checksum over those bytes, fresh clientChunkId), queue.enqueue
   * BEFORE any upload, then a kicked (never awaited) drain. Returns
   * the persisted entry. Errors propagate to the caller.
   * Side effects: storage writes, a file move, upload attempts.
   */
  async handleFinishedChunk(chunk: FinishedChunk): Promise<QueueEntry> {
    const shop = this.shop();
    const deviceId = await this.deviceId();
    const seq = await this.sequencer(shop.timezone, deviceId).next(
      chunk.startedAt,
    );
    const bytes = await this.deps.files.readBytes(chunk.uri);
    const meta = buildChunkMeta({
      deviceId,
      shopId: shop.id,
      chunkSeq: seq,
      startedAt: chunk.startedAt,
      timeZone: shop.timezone,
      durationSec: chunk.durationSec,
      sampleRate: chunk.sampleRate,
      codec: chunk.codec,
      bytes,
      clientChunkId: this.newId(),
    });
    const entry = await this.queue.enqueue({
      tempUri: chunk.uri,
      // Unique per chunk (seq restarts daily): never overwrite a kept file.
      fileName: queueFileName(seq, this.deps.platform, meta.clientChunkId),
      meta,
    });
    this.sizes.set(entry.id, bytes.byteLength);
    this.kickDrain();
    return entry;
  }

  /**
   * The __DEV__ fixture through the SAME queue path (BUG-B3-4): the
   * fixture bytes become a temp file, then steps 1-5 run exactly as
   * for a recorded chunk — no hard-coded seq or clientChunkId.
   * Returns the persisted entry. Errors propagate. Side effects: one
   * temp file plus handleFinishedChunk's effects.
   */
  async uploadFixture(): Promise<QueueEntry> {
    const bytes = new TextEncoder().encode(FIXTURE_CHUNK_BYTES);
    const write =
      this.deps.writeTempFile ??
      (this.deps.platform === "web"
        ? writeWebTempFile
        : (b: Uint8Array) =>
            writeNativeTempFile(
              b,
              `galla-fixture.${recorderOptionsFor(this.deps.platform).extension}`,
            ));
    const uri = await write(bytes);
    const options = recorderOptionsFor(this.deps.platform);
    try {
      return await this.handleFinishedChunk({
        uri,
        fileName: chunkFileName(0, this.deps.platform),
        durationSec: this.deps.chunkSeconds,
        startedAt: new Date(this.deps.clock.now()),
        sampleRate: options.sampleRate,
        codec: options.codec,
      });
    } catch (error) {
      this.recorderError = errorMessage(error);
      this.notify();
      throw error;
    }
  }

  /**
   * Manual Retry on a failed row: requeue through the queue and kick
   * a drain. Unknown ids are a no-op inside the queue. Side effects:
   * storage write, upload attempts.
   */
  async retry(id: string): Promise<void> {
    await this.queue.retryFailed(id);
    this.kickDrain();
  }

  /** Detach the chunk sink (provider teardown). Side effects: none else. */
  dispose(): void {
    this.deps.recorder.setChunkHandler?.(null);
    this.deps.recorder.setErrorHandler?.(null);
  }

  /**
   * The shop a chunk belongs to: the signed-in shop, or the last one seen (audio recorded
   * before a sign-out still belongs to that shop). Never a default shop: with no shop ever
   * signed in, it throws and nothing is queued.
   */
  private shop(): { id: string; timezone: string } {
    const shop = this.deps.getShop() ?? this.lastShop;
    if (!shop) throw new Error("No signed-in shop for this recording");
    this.lastShop = shop;
    return { id: shop.id, timezone: shop.timezone ?? "Asia/Kolkata" };
  }

  /** This install's deviceId, loaded once (a failed load is retried). */
  private deviceId(): Promise<string> {
    const d = this.deps.deviceId;
    if (typeof d === "string") return Promise.resolve(d);
    this.deviceIdPromise ??= d().catch((e: unknown) => {
      this.deviceIdPromise = null;
      throw e;
    });
    return this.deviceIdPromise;
  }

  /**
   * The one sequencer for the shop's current time zone. The counter
   * state itself lives in Storage, so a new instance after a zone
   * change still continues the persisted sequence (R12); corrupt
   * state recovers from today's queued seqs (BUG-B2-1 provider).
   */
  private sequencer(timeZone: string, deviceId: string): ChunkSequencer {
    if (
      !this.cachedSequencer ||
      this.cachedSequencer.tz !== timeZone ||
      this.cachedSequencer.deviceId !== deviceId
    ) {
      const queue = this.queue;
      this.cachedSequencer = {
        tz: timeZone,
        deviceId,
        seq: new ChunkSequencer(this.deps.storage, deviceId, timeZone, () => {
          const today = shopDate(timeZone).iso;
          return queue
            .snapshot()
            .filter(
              (e) =>
                shopDate(timeZone, new Date(e.meta.startedAt)).iso === today,
            )
            .map((e) => e.seq);
        }),
      };
    }
    return this.cachedSequencer.seq;
  }

  /**
   * Start a drain without blocking the caller: drains chain behind
   * any in-flight one and failures are contained (the queue keeps
   * failed/queued entries honestly; nothing is reported as stored).
   */
  private kickDrain(): void {
    this.drainChain = this.drainChain
      .then(() => this.queue.drain())
      .catch(() => undefined);
  }

  /** Learn byte sizes for entries restored from disk (R17 row body). */
  private async primeSizes(): Promise<void> {
    for (const entry of this.entries) {
      if (this.sizes.has(entry.id)) continue;
      try {
        const bytes = await this.deps.files.readBytes(entry.fileUri);
        this.sizes.set(entry.id, bytes.byteLength);
      } catch {
        // Size stays unknown; the row shows duration only, never a
        // fabricated size.
      }
    }
  }

  private notify(): void {
    const view = this.getView();
    for (const listener of this.listeners) listener(view);
  }
}

/** Platform key for the running build (Platform.OS). */
export function currentPlatform(): RecorderPlatform {
  return Platform.OS === "ios"
    ? "ios"
    : Platform.OS === "android"
      ? "android"
      : "web";
}

/**
 * Production dependencies from the app singletons (api, AsyncStorage
 * Storage, the W2 stores, systemClock, config). Side effects: none
 * until the session is used (recorders and stores load lazily).
 */
export function buildProductionDeps(ctx: {
  getShop: () => RecorderShop | null;
  onPaused: () => void;
}): RecorderSessionDeps {
  const platform = currentPlatform();
  return {
    api,
    storage: asyncStorage,
    files: platform === "web" ? webChunkFileStore : expoChunkFileStore,
    clock: systemClock,
    recorder:
      platform === "web"
        ? createWebAudioRecorder({ chunkSeconds: config.chunkSeconds })
        : createExpoAudioRecorder({
            platform,
            chunkSeconds: config.chunkSeconds,
          }),
    platform,
    deviceId: () =>
      resolveDeviceId(asyncStorage, {
        base: config.deviceId,
        fixed: config.deviceIdFixed,
        platform,
      }),
    chunkSeconds: config.chunkSeconds,
    getShop: ctx.getShop,
    onPaused: ctx.onPaused,
    scheduleRetry: (run, ms) => {
      setTimeout(run, ms);
    },
  };
}

const SessionContext = createContext<RecorderSession | null>(null);

/**
 * Provides the app's one RecorderSession: creates it once, wires the
 * W5 Process Now queue seam, loads + drains on start, refreshes on
 * foreground, resumes after login, and routes a 401 pause to Login.
 * Wrap inside SessionProvider. `deps` is the test seam.
 */
export function RecorderSessionProvider({
  children,
  deps,
}: {
  children: React.ReactNode;
  deps?: RecorderSessionDeps;
}): React.JSX.Element {
  const router = useRouter();
  const { shop } = useSession();
  // Keep I/O callbacks current after commit without reading refs during render.
  const [runtime] = useState(() => {
    let currentShop = shop;
    let currentRouter = router;
    return {
      session: new RecorderSession(
        deps ??
          buildProductionDeps({
            getShop: () =>
              currentShop
                ? { id: currentShop.id, timezone: currentShop.timezone }
                : null,
            onPaused: () => {
              void currentRouter.replace("/login");
            },
          }),
      ),
      updateContext(nextShop: typeof shop, nextRouter: typeof router) {
        currentShop = nextShop;
        currentRouter = nextRouter;
      },
    };
  });
  useLayoutEffect(() => {
    runtime.updateContext(shop, router);
  }, [runtime, shop, router]);
  const { session } = runtime;
  useEffect(() => {
    setProcessNowQueue(session.queue);
    void session.bootstrap().catch(() => undefined);
    return () => {
      setProcessNowQueue(null);
      session.dispose();
    };
  }, [session]);
  useEffect(() => {
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") void session.refresh().catch(() => undefined);
    });
    return () => sub.remove();
  }, [session]);
  const shopId = shop?.id;
  useEffect(() => {
    if (shopId) void session.resumeAfterLogin().catch(() => undefined);
  }, [shopId, session]);
  return (
    <SessionContext.Provider value={session}>
      {children}
    </SessionContext.Provider>
  );
}

/** Handle the Record screen uses (reactive view + session actions). */
export interface RecorderSessionHandle extends RecorderSessionView {
  session: RecorderSession;
  /** Byte size of a queued chunk when known (R17). */
  byteSize: (id: string) => number | undefined;
  start: () => Promise<void>;
  pause: () => Promise<void>;
  resume: () => Promise<void>;
  stop: () => Promise<void>;
  setShopOpen: (open: boolean) => Promise<void>;
  retry: (id: string) => Promise<void>;
  uploadFixture: () => Promise<QueueEntry>;
}

/**
 * Access the recorder session inside RecorderSessionProvider.
 * Throws when no provider is mounted (a wiring bug, never hidden).
 */
export function useRecorderSession(): RecorderSessionHandle {
  const session = useContext(SessionContext);
  if (!session) {
    throw new Error(
      "useRecorderSession must be used inside RecorderSessionProvider",
    );
  }
  const [view, setView] = useState<RecorderSessionView>(() =>
    session.getView(),
  );
  useEffect(() => session.subscribe(setView), [session]);
  return useMemo<RecorderSessionHandle>(
    () => ({
      session,
      ...view,
      byteSize: (id: string) => session.byteSize(id),
      start: () => session.start(),
      pause: () => session.pause(),
      resume: () => session.resume(),
      stop: () => session.stop(),
      setShopOpen: (open: boolean) => session.setShopOpen(open),
      retry: (id: string) => session.retry(id),
      uploadFixture: () => session.uploadFixture(),
    }),
    [session, view],
  );
}
