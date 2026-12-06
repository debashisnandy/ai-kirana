/**
 * Web AudioRecorder on MediaRecorder (W1). Responsibility: mic stream,
 * webm/Opus capture, chunk rotation on recorded time, and handing each
 * finished Blob (as a blob: URI) to the registered ChunkHandler.
 * Must never: record m4a/AAC (RECORDER_OPTIONS only, R9), count pause
 * time toward rotation, upload anything, delete chunks, or swallow an
 * error silently (every failure rejects or reaches onError).
 */
import {
  chunkFileName,
  RECORDER_OPTIONS,
  transition,
  type AudioRecorder,
  type ChunkHandler,
  type FinishedChunk,
  type RecorderOptions,
  type RecorderState,
} from "../../lib/recorder";

/** Structural slice of MediaRecorder so tests can pass a fake. */
export interface MediaRecorderLike {
  state: string;
  start: () => void;
  stop: () => void;
  pause?: () => void;
  resume?: () => void;
  ondataavailable: ((e: { data: Blob }) => void) | null;
  onstop: (() => void) | null;
  onerror: ((e: unknown) => void) | null;
}

/** Structural track/stream seam (tests pass fakes; no real mic). */
export interface MediaStreamLike {
  getTracks: () => { stop: () => void }[];
}

/** Injected dependencies; tests pass fakes for every browser seam. */
export interface WebAudioRecorderDeps {
  /** Already clamped 30-60 (config.chunkSeconds). */
  chunkSeconds: number;
  getUserMedia?: (constraints: { audio: boolean }) => Promise<MediaStreamLike>;
  createRecorder?: (
    stream: MediaStreamLike,
    options: { mimeType: string },
  ) => MediaRecorderLike;
  createObjectURL?: (blob: Blob) => string;
  now?: () => number;
  setTimeoutFn?: (
    fn: () => void,
    ms: number,
  ) => ReturnType<typeof globalThis.setTimeout> | number;
  clearTimeoutFn?: (
    id: ReturnType<typeof globalThis.setTimeout> | number,
  ) => void;
  onChunk?: ChunkHandler;
  onError?: (error: Error) => void;
}

const blobByUri = new Map<string, Blob>();

/** Blob behind a web chunk URI. Input: a URI from WebAudioRecorder. Output: the exact Blob or undefined for an unknown URI. Side effects: none. */
export function getWebChunkBlob(uri: string): Blob | undefined {
  return blobByUri.get(uri);
}

/** Wrap any thrown value as an Error with a clear, prefixed message. Input: unknown error + context. Output: Error. Side effects: none. */
export function webRecorderError(context: string, cause: unknown): Error {
  const detail = cause instanceof Error ? cause.message : String(cause);
  return new Error(`WebAudioRecorder: ${context}: ${detail}`);
}

/** MediaRecorder mime for the web options. Output: opus webm when supported, else plain webm (still R9-legal). Side effects: none. */
export function webMimeType(): string {
  const MR = (globalThis as { MediaRecorder?: typeof MediaRecorder })
    .MediaRecorder;
  if (MR && typeof MR.isTypeSupported === "function") {
    if (MR.isTypeSupported("audio/webm;codecs=opus"))
      return "audio/webm;codecs=opus";
    if (MR.isTypeSupported("audio/webm")) return "audio/webm";
  }
  return "audio/webm;codecs=opus";
}

/**
 * Web recorder. Contract mirrors ExpoAudioRecorder: permission (via
 * getUserMedia) first, denied -> rejection + idle; rotation every
 * chunkSeconds of recorded time; Stop emits the final partial chunk.
 */
export class WebAudioRecorder implements AudioRecorder {
  private _state: RecorderState = "idle";
  private stream: MediaStreamLike | null = null;
  private recorder: MediaRecorderLike | null = null;
  private parts: Blob[] = [];
  private stopWaiter: (() => void) | null = null;
  private handler: ChunkHandler | null;
  private timer: (ReturnType<typeof globalThis.setTimeout> | number) | null =
    null;
  private chunkStartedAt = new Date();
  private accumulatedMs = 0;
  private segmentStartMs = 0;
  private chunkIndex = 0;
  private errorHandler: ((error: Error) => void) | null = null;

  /** Create with injected seams. Side effects: none until start(). */
  constructor(private readonly deps: WebAudioRecorderDeps) {
    this.handler = deps.onChunk ?? null;
  }

  /** Current lifecycle state. */
  get state(): RecorderState {
    return this._state;
  }

  /** Options this recorder uses (always the web row, R9). */
  get options(): RecorderOptions {
    return RECORDER_OPTIONS.web;
  }

  /** Mime passed to MediaRecorder. Output: webm/opus string. Side effects: none. */
  get mimeType(): string {
    return "audio/webm;codecs=opus";
  }

  /** Register (or clear) the finished-chunk sink. Output: none. Side effects: replaces the previous handler. */
  setChunkHandler(handler: ChunkHandler | null): void {
    this.handler = handler;
  }

  /** Register (or clear) the async-error sink. Side effects: replaces the previous one. */
  setErrorHandler(handler: ((error: Error) => void) | null): void {
    this.errorHandler = handler;
  }

  /**
   * A failure outside a caller's await (rotation, MediaRecorder error):
   * stop honestly — timer off, recorder and mic tracks stopped, state
   * stopped — then report. Chunks already handed over stay queued.
   */
  private failAsync(err: Error): void {
    this.cancelTimer();
    const rec = this.recorder;
    this.recorder = null;
    if (rec) {
      rec.onstop = null;
      try {
        if (rec.state !== "inactive") rec.stop();
      } catch {
        // Already failing; the error below is what the user sees.
      }
    }
    this.stopTracks();
    if (this._state === "recording" || this._state === "paused")
      this._state = transition(this._state, "stop");
    this.deps.onError?.(err);
    this.errorHandler?.(err);
  }

  private now(): number {
    return (this.deps.now ?? Date.now)();
  }

  private cancelTimer(): void {
    if (this.timer !== null) {
      (this.deps.clearTimeoutFn ?? globalThis.clearTimeout)(this.timer);
      this.timer = null;
    }
  }

  private recordedMs(): number {
    if (this._state === "recording")
      return this.accumulatedMs + (this.now() - this.segmentStartMs);
    return this.accumulatedMs;
  }

  private scheduleRotation(): void {
    this.cancelTimer();
    const remaining = this.deps.chunkSeconds * 1000 - this.recordedMs();
    const setFn = this.deps.setTimeoutFn ?? globalThis.setTimeout;
    this.timer = setFn(
      () => {
        void this.rotate().catch((e: unknown) => {
          this.failAsync(webRecorderError("chunk rotation failed", e));
        });
      },
      Math.max(0, remaining),
    );
  }

  private createRecorder(stream: MediaStreamLike): MediaRecorderLike {
    if (this.deps.createRecorder)
      return this.deps.createRecorder(stream, { mimeType: webMimeType() });
    const MR = (globalThis as { MediaRecorder?: typeof MediaRecorder })
      .MediaRecorder;
    if (!MR) throw new Error("WebAudioRecorder: MediaRecorder unavailable");
    return new MR(stream as MediaStream, {
      mimeType: webMimeType(),
    }) as unknown as MediaRecorderLike;
  }

  private beginChunk(): void {
    if (!this.stream) throw new Error("WebAudioRecorder: no microphone stream");
    const rec = this.createRecorder(this.stream);
    this.parts = [];
    rec.ondataavailable = (e) => {
      if (e.data && e.data.size > 0) this.parts.push(e.data);
    };
    rec.onstop = () => {
      const w = this.stopWaiter;
      this.stopWaiter = null;
      w?.();
    };
    rec.onerror = (e) => {
      this.failAsync(webRecorderError("MediaRecorder error", e));
    };
    this.recorder = rec;
    const t = this.now();
    this.chunkStartedAt = new Date(t);
    this.accumulatedMs = 0;
    this.segmentStartMs = t;
    try {
      rec.start();
    } catch (e) {
      throw webRecorderError("failed to start recording", e);
    }
  }

  /** Finish the current Blob and build its FinishedChunk. Output: chunk or null when idle. Side effects: stops the MediaRecorder for this chunk. Errors reject clearly. */
  async finishChunk(): Promise<FinishedChunk | null> {
    const rec = this.recorder;
    if (!rec || (this._state !== "recording" && this._state !== "paused"))
      return null;
    this.cancelTimer();
    const durationSec = this.recordedMs() / 1000;
    const startedAt = this.chunkStartedAt;
    try {
      if (rec.state !== "inactive") {
        const stopped = new Promise<void>((resolve) => {
          this.stopWaiter = resolve;
        });
        rec.stop();
        await stopped;
      }
    } catch (e) {
      throw webRecorderError("failed to finish chunk", e);
    }
    this.recorder = null;
    const blob = new Blob(this.parts, { type: "audio/webm" });
    this.parts = [];
    const makeUrl =
      this.deps.createObjectURL ?? ((b: Blob) => URL.createObjectURL(b));
    const uri = makeUrl(blob);
    blobByUri.set(uri, blob);
    const chunk: FinishedChunk = {
      uri,
      fileName: chunkFileName(this.chunkIndex, "web"),
      durationSec,
      startedAt,
      sampleRate: RECORDER_OPTIONS.web.sampleRate,
      codec: RECORDER_OPTIONS.web.codec,
    };
    this.chunkIndex += 1;
    this.accumulatedMs = 0;
    return chunk;
  }

  private async emit(chunk: FinishedChunk): Promise<void> {
    if (this.handler) await this.handler(chunk);
  }

  private async rotate(): Promise<void> {
    if (this._state !== "recording") return;
    const chunk = await this.finishChunk();
    if (chunk) await this.emit(chunk);
    if (this._state !== "recording") return;
    this.beginChunk();
    this.scheduleRotation();
  }

  /** Start recording. Output: resolves in recording state. Side effects: getUserMedia permission + first chunk + rotation timer. Errors: denied/hardware failures reject, state stays idle. */
  async start(): Promise<void> {
    if (this._state !== "idle" && this._state !== "stopped") return;
    if (this._state === "stopped")
      this._state = transition(this._state, "reset");
    const gum =
      this.deps.getUserMedia ??
      (async (c: { audio: boolean }) => {
        const nav = globalThis.navigator as
          | {
              mediaDevices?: {
                getUserMedia: (x: {
                  audio: boolean;
                }) => Promise<MediaStreamLike>;
              };
            }
          | undefined;
        if (!nav?.mediaDevices)
          throw new Error("WebAudioRecorder: getUserMedia unavailable");
        return nav.mediaDevices.getUserMedia(c);
      });
    let stream: MediaStreamLike;
    try {
      stream = await gum({ audio: true });
    } catch (e) {
      const name = (e as { name?: string })?.name;
      if (name === "NotAllowedError" || name === "PermissionDeniedError")
        throw new Error(
          "WebAudioRecorder: microphone permission denied (device.micDenied)",
        );
      throw webRecorderError("microphone request failed", e);
    }
    this.stream = stream;
    try {
      this.beginChunk();
    } catch (e) {
      this.stopTracks();
      throw e;
    }
    this._state = transition(this._state, "start");
    this.scheduleRotation();
  }

  private stopTracks(): void {
    try {
      this.stream?.getTracks().forEach((t) => t.stop());
    } catch {
      // Track cleanup is best-effort; the chunk already emitted stands.
    }
    this.stream = null;
  }

  /** Pause recording (rotation clock freezes). Output: none. Side effects: MediaRecorder pause when supported, timer cancelled. Errors reject clearly. */
  async pause(): Promise<void> {
    if (this._state !== "recording") return;
    this.accumulatedMs = this.recordedMs();
    this.cancelTimer();
    try {
      this.recorder?.pause?.();
    } catch (e) {
      throw webRecorderError("failed to pause recording", e);
    }
    this._state = transition(this._state, "pause");
  }

  /** Resume a paused recording. Output: none. Side effects: MediaRecorder resume, rotation timer rescheduled. Errors reject clearly. */
  async resume(): Promise<void> {
    if (this._state !== "paused") return;
    try {
      this.recorder?.resume?.();
    } catch (e) {
      throw webRecorderError("failed to resume recording", e);
    }
    this.segmentStartMs = this.now();
    this._state = transition(this._state, "resume");
    this.scheduleRotation();
  }

  /** Stop and emit the final partial chunk. Output: none. Side effects: finishes Blob, stops mic tracks, state -> stopped. Errors reject clearly after cleanup. */
  async stop(): Promise<void> {
    if (this._state !== "recording" && this._state !== "paused") return;
    let pending: unknown = null;
    try {
      const chunk = await this.finishChunk();
      if (chunk) await this.emit(chunk);
    } catch (e) {
      pending = e;
    }
    this._state = transition(this._state, "stop");
    this.stopTracks();
    if (pending) throw webRecorderError("failed to stop recording", pending);
  }
}

/**
 * Production factory: chunkSeconds + chunk sink in, recorder out.
 * Side effects: none until start(). Errors surface from start().
 */
export function createWebAudioRecorder(
  deps: WebAudioRecorderDeps,
): WebAudioRecorder {
  return new WebAudioRecorder(deps);
}
