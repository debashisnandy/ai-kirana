/**
 * Persistent upload queue. Responsibility: persist-first, sequential,
 * acknowledgement-only deletion of recorded chunks, with backoff.
 * Must never: delete a chunk without a 201 or 200 duplicate:true ack,
 * upload two chunks at once, renumber a chunk silently, or fake Stored.
 * Guide §7.4; contract example 03; execution-plan §2.1 (Clock injected).
 */
import type { ApiClient, ChunkMeta, UploadResult } from "./api";
import type { Storage } from "./storage";

/** Queue entry lifecycle (guide §7.4 states). */
export type QueueEntryState = "queued" | "uploading" | "uploaded" | "failed";

/** One persisted chunk awaiting (or having failed) upload. */
export interface QueueEntry {
  /** clientChunkId; also the storage identity of the entry. */
  id: string;
  seq: number;
  /** Permanent file URI under documentDirectory/chunks/. */
  fileUri: string;
  fileName: string;
  meta: ChunkMeta;
  state: QueueEntryState;
  /** Completed failed attempts (drives backoff). */
  attempts: number;
  /** True once a CHECKSUM_MISMATCH resend has been used. */
  checksumResent: boolean;
  lastError?: string;
  lastCode?: string;
  createdAt: number;
}

/** Time seam for tests (execution-plan §2.1). */
export interface Clock {
  now(): number;
  sleep(ms: number): Promise<void>;
}

/** Production clock. */
export const systemClock: Clock = {
  now: () => Date.now(),
  sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
};

/**
 * File seam: the queue owns files only through this interface
 * (expo-file-system on device, fake in tests).
 * Contract: moveIntoQueue returns the permanent URI; remove deletes;
 * readBytes returns exact bytes. Errors propagate.
 */
export interface ChunkFileStore {
  moveIntoQueue(tempUri: string, fileName: string): Promise<string>;
  remove(uri: string): Promise<void>;
  readBytes(uri: string): Promise<Uint8Array>;
}

const QUEUE_KEY = "uploadQueue:v1";
const BASE_DELAY_MS = 1000;
const MAX_DELAY_MS = 30_000;

/**
 * Backoff for attempt n (1-based): 1s, 2s, 4s … capped at 30s, plus
 * jitter. Pure so tests can assert the schedule with a fake random.
 */
export function backoffMs(attempt: number, jitterMs = 0): number {
  const exp = BASE_DELAY_MS * 2 ** Math.max(0, attempt - 1);
  return Math.min(MAX_DELAY_MS, exp) + Math.max(0, Math.floor(jitterMs));
}

/** True only for the two server acknowledgements (§7.4). */
export function isAck(result: UploadResult): boolean {
  return (
    result.ok &&
    (result.status === 201 ||
      (result.status === 200 && result.duplicate === true))
  );
}

const PERMANENT_STATUS = new Set([400, 403, 413, 415]);

/** Dependencies (all injected; tests pass fakes). */
export interface UploadQueueDeps {
  api: Pick<ApiClient, "uploadChunk">;
  storage: Storage;
  files: ChunkFileStore;
  clock: Clock;
  /** Jitter source in [0,1); defaults to Math.random. */
  random?: () => number;
  onChange?: (entries: QueueEntry[]) => void;
  /** Fired when a 401 pauses the queue (app goes to Login). */
  onPaused?: () => void;
  /**
   * Fired once per acknowledged chunk, after its file was deleted and
   * the entry removed (lets the UI show "Stored" honestly).
   */
  onUploaded?: (entry: QueueEntry) => void;
  /**
   * Send the file's bytes instead of its URI. The app sets it on every
   * platform: web chunks live in IndexedDB (galla-chunk:// URIs) that
   * fetch cannot read, and expo/fetch on iOS/Android rejects URI parts.
   */
  uploadAsBytes?: boolean;
  /**
   * Retry timer. When given, a retryable failure schedules the next
   * drain at backoffMs(attempts) through it and drain() returns at
   * once (production: setTimeout). Without it drain() waits out the
   * backoff on the Clock before returning (tests, legacy callers).
   */
  scheduleRetry?: (run: () => void, ms: number) => void;
}

/** Epoch ms of an RFC 3339 startedAt, or +Infinity when unparsable. */
function startedAtMs(entry: QueueEntry): number {
  const ms = Date.parse(entry.meta.startedAt);
  return Number.isNaN(ms) ? Number.POSITIVE_INFINITY : ms;
}

/** Input for enqueue: a freshly recorded temp file + its metadata. */
export interface EnqueueInput {
  tempUri: string;
  fileName: string;
  meta: ChunkMeta;
}

/**
 * The queue. Invariants: an entry is persisted before its first upload
 * attempt; uploads run one at a time, oldest first; a file is deleted
 * only after isAck. 401 pauses until resume() (after login).
 */
export class UploadQueue {
  private entries: QueueEntry[] = [];
  private loaded = false;
  private draining = false;
  private paused = false;
  private retryScheduled = false;
  private readonly random: () => number;

  constructor(private readonly deps: UploadQueueDeps) {
    this.random = deps.random ?? Math.random;
  }

  /** Load persisted entries (survives app kill/reboot). Idempotent. */
  async load(): Promise<QueueEntry[]> {
    const raw = await this.deps.storage.get(QUEUE_KEY);
    this.entries = raw ? (JSON.parse(raw) as QueueEntry[]) : [];
    // A crash mid-upload leaves `uploading`; it was never acked → requeue.
    for (const e of this.entries)
      if (e.state === "uploading") e.state = "queued";
    this.loaded = true;
    return this.snapshot();
  }

  /**
   * Current entries, oldest first: by recording start time, then seq,
   * then enqueue time. Seq alone is wrong across days (seq restarts at
   * 0 each shop-local day, so today's #0 would jump yesterday's #4).
   */
  snapshot(): QueueEntry[] {
    return [...this.entries].sort(
      (a, b) =>
        startedAtMs(a) - startedAtMs(b) ||
        a.seq - b.seq ||
        a.createdAt - b.createdAt,
    );
  }

  /** True while paused after a 401 (resume after login). */
  get isPaused(): boolean {
    return this.paused;
  }

  /** True when any entry still needs the server (Record Process gate). */
  hasPending(): boolean {
    return this.entries.some(
      (e) => e.state === "queued" || e.state === "uploading",
    );
  }

  /**
   * Persist-first enqueue: move the file into the queue directory and
   * write the entry BEFORE any upload attempt. Returns the entry.
   * Errors from files/storage propagate (nothing is half-queued silently:
   * if the entry write fails the moved file is left for `failed` review
   * by the caller — never reported as queued).
   */
  async enqueue(input: EnqueueInput): Promise<QueueEntry> {
    await this.ensureLoaded();
    const fileUri = await this.deps.files.moveIntoQueue(
      input.tempUri,
      input.fileName,
    );
    const entry: QueueEntry = {
      id: input.meta.clientChunkId,
      seq: input.meta.chunkSeq,
      fileUri,
      fileName: input.fileName,
      meta: input.meta,
      state: "queued",
      attempts: 0,
      checksumResent: false,
      createdAt: this.deps.clock.now(),
    };
    this.entries.push(entry);
    await this.save();
    return entry;
  }

  /**
   * Upload sequentially, oldest first, until the queue is empty, all
   * remaining entries are failed, a 401 pauses, or an entry fails with
   * a retryable error (BUG-B2-3). Only one drain runs at a time: a call
   * made while another drain is running (or while paused) returns at
   * once. On a retryable failure the entry stays queued, drain() waits
   * out backoffMs(attempts) on the injected Clock (that wait is the
   * scheduled retry delay) and then RETURNS without retrying in the
   * same call — so a caller awaiting drain() always settles while the
   * backend is down. The next attempt is made by the next drain()
   * trigger (app foreground, login resume(), or a new chunk).
   * Side effects: storage writes, file deletes on ack only.
   */
  async drain(): Promise<void> {
    await this.ensureLoaded();
    if (this.draining || this.paused) return;
    this.draining = true;
    try {
      for (;;) {
        if (this.paused) return;
        const next = this.snapshot().find((e) => e.state === "queued");
        if (!next) return;
        const keepGoing = await this.uploadOne(next);
        if (!keepGoing) return;
      }
    } finally {
      this.draining = false;
    }
  }

  /** Resume after login (401 pause). Side effect: starts a drain. */
  async resume(): Promise<void> {
    this.paused = false;
    await this.drain();
  }

  /** Requeue a failed entry (manual Retry). Unknown id is a no-op. */
  async retryFailed(id: string): Promise<void> {
    await this.ensureLoaded();
    const entry = this.entries.find((e) => e.id === id);
    if (!entry || entry.state !== "failed") return;
    entry.state = "queued";
    entry.attempts = 0;
    entry.checksumResent = false;
    entry.lastError = undefined;
    entry.lastCode = undefined;
    await this.save();
  }

  // BUG-B2-2 / R11: there is deliberately no discard/remove method.
  // The only file deletion in this class is the ack path in uploadOne;
  // an unacknowledged chunk file is never deleted by the queue.

  /** One upload attempt cycle. Returns false when drain must stop. */
  private async uploadOne(entry: QueueEntry): Promise<boolean> {
    entry.state = "uploading";
    await this.save();
    let result = await this.attempt(entry);

    // 409 CHECKSUM_MISMATCH: re-send the same bytes and seq once (§7.4).
    if (
      result.code === "CHECKSUM_MISMATCH" &&
      result.status === 409 &&
      !entry.checksumResent
    ) {
      entry.checksumResent = true;
      await this.save();
      result = await this.attempt(entry);
    }

    if (isAck(result)) {
      // Ack only: now the local copy may go (§7.4, guide §12).
      await this.deps.files.remove(entry.fileUri).catch(() => undefined);
      this.entries = this.entries.filter((e) => e.id !== entry.id);
      await this.save();
      this.deps.onUploaded?.({ ...entry, state: "uploaded" });
      return true;
    }

    entry.lastError = result.error ?? "Upload failed";
    entry.lastCode = result.code;

    if (result.code === "UNAUTHENTICATED" || result.status === 401) {
      // Pause, go to Login, keep everything; resume after login (§7.4).
      entry.state = "queued";
      this.paused = true;
      await this.save();
      this.deps.onPaused?.();
      return false;
    }
    if (result.code === "CHUNK_CONFLICT" && result.status === 409) {
      // Same seq, different audio: never renumber silently (§7.4).
      entry.state = "failed";
      await this.save();
      return true;
    }
    if (result.code === "FILE_UNREADABLE") {
      // The queued file cannot be read: retrying cannot help. Keep the
      // entry (and whatever file is left) visible as failed.
      entry.state = "failed";
      await this.save();
      return true;
    }
    if (result.code === "CHECKSUM_MISMATCH") {
      // The single resend above already happened (or was used earlier).
      entry.state = "failed";
      await this.save();
      return true;
    }
    if (result.status !== undefined && PERMANENT_STATUS.has(result.status)) {
      entry.state = "failed";
      await this.save();
      return true;
    }
    // Retryable: network, 5xx, 429, or an unexpected response
    // (BUG-B2-3). Schedule the next attempt by waiting out
    // backoffMs(attempts) on the injected clock, then stop this drain:
    // returning false makes drain() return after this one attempt, so
    // it can never spin forever while the backend is down. The entry
    // stays queued and the next drain() trigger retries it (§7.4).
    entry.attempts += 1;
    entry.state = "queued";
    await this.save();
    const delay = backoffMs(entry.attempts, this.random() * 1000);
    if (this.deps.scheduleRetry) {
      // Production: return now; the timer starts the next drain, so a
      // chunk keeps retrying on its own once the backend is back.
      if (!this.retryScheduled) {
        this.retryScheduled = true;
        this.deps.scheduleRetry(() => {
          this.retryScheduled = false;
          void this.drain().catch(() => undefined);
        }, delay);
      }
      return false;
    }
    await this.deps.clock.sleep(delay);
    return false;
  }

  private async attempt(entry: QueueEntry): Promise<UploadResult> {
    if (this.deps.uploadAsBytes) {
      let bytes: Uint8Array;
      try {
        bytes = await this.deps.files.readBytes(entry.fileUri);
      } catch (e) {
        return {
          ok: false,
          code: "FILE_UNREADABLE",
          error: `Cannot read queued chunk: ${e instanceof Error ? e.message : String(e)} — chunk was NOT stored`,
        };
      }
      return this.deps.api.uploadChunk(
        { bytes, name: entry.fileName },
        entry.meta,
      );
    }
    return this.deps.api.uploadChunk(
      { uri: entry.fileUri, name: entry.fileName },
      entry.meta,
    );
  }

  private async ensureLoaded(): Promise<void> {
    if (!this.loaded) await this.load();
  }

  private async save(): Promise<void> {
    await this.deps.storage.set(QUEUE_KEY, JSON.stringify(this.entries));
    this.deps.onChange?.(this.snapshot());
  }
}
