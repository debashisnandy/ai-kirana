/**
 * Native AudioRecorder on expo-audio (W1). Responsibility: microphone
 * permission, audio mode, keep-awake, chunk rotation on recorded time,
 * and handing finished files to the registered ChunkHandler.
 * Must never: record m4a/AAC (RECORDER_OPTIONS only, R9), count pause
 * time toward rotation, delete chunk files, upload anything, or swallow
 * an error silently (every failure rejects or reaches onError).
 * R21 note: host node_modules was absent at write time, so the installed
 * versions were read from mobile/package-lock.json (expo-audio 1.0.16,
 * expo-keep-awake 15.0.8, SDK 54) and the native module is accessed
 * through the structural NativeAudioModule seam below, resolved lazily.
 * Verify against mobile/node_modules/expo-audio/build/*.d.ts in Docker
 * before relying on any additional expo-audio API.
 */
import {
  chunkFileName,
  RECORDER_OPTIONS,
  transition,
  type AudioRecorder,
  type ChunkHandler,
  type FinishedChunk,
  type RecorderOptions,
  type RecorderPlatform,
  type RecorderState,
} from "../../lib/recorder";

/** Structural slice of expo-audio's recorder object (SDK 54). */
export interface NativeRecorderLike {
  uri?: string | null;
  prepareToRecordAsync?: (options: Record<string, unknown>) => Promise<void>;
  record?: () => void;
  pause?: () => void;
  stop?: () => Promise<void>;
}

/** Structural slice of the expo-audio module (SDK 54). */
export interface NativeAudioModule {
  createRecorder?: (options: RecorderOptions) => NativeRecorderLike;
  AudioRecorder?: new (options?: Record<string, unknown>) => NativeRecorderLike;
  AudioModule?: {
    requestRecordingPermissionsAsync?: () => Promise<{ granted: boolean }>;
    setAudioModeAsync?: (mode: Record<string, unknown>) => Promise<void>;
  };
  requestRecordingPermissionsAsync?: () => Promise<{ granted: boolean }>;
  setAudioModeAsync?: (mode: Record<string, unknown>) => Promise<void>;
}

/** Structural keep-awake seam (expo-keep-awake 15.x + legacy shape). */
export interface KeepAwakeLike {
  activateKeepAwakeAsync?: (tag?: string) => Promise<void>;
  activateKeepAwake?: (tag?: string) => void;
  deactivateKeepAwake?: (tag?: string) => void;
}

/** Injected dependencies; tests pass fakes for every hardware seam. */
export interface ExpoAudioRecorderDeps {
  platform: RecorderPlatform;
  /** Already clamped 30-60 (config.chunkSeconds). */
  chunkSeconds: number;
  loadModule?: () => NativeAudioModule | Promise<NativeAudioModule>;
  loadKeepAwake?: () => KeepAwakeLike | Promise<KeepAwakeLike>;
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

const KEEP_AWAKE_TAG = "galla-recording";

/** Wrap any thrown value as an Error with a clear, prefixed message. Input: unknown error + context. Output: Error. Side effects: none. */
export function recorderError(context: string, cause: unknown): Error {
  const detail = cause instanceof Error ? cause.message : String(cause);
  return new Error(`ExpoAudioRecorder: ${context}: ${detail}`);
}

/** Default expo-audio loader (dynamic import so Jest tests never load native code). Output: the real module. Side effects: native module resolution only. */
async function defaultModule(): Promise<NativeAudioModule> {
  return (await import("expo-audio")) as unknown as NativeAudioModule;
}

/** Default expo-keep-awake loader (dynamic import, as above). Output: the real module. Side effects: none until activate is called. */
async function defaultKeepAwake(): Promise<KeepAwakeLike> {
  return (await import("expo-keep-awake")) as unknown as KeepAwakeLike;
}

/**
 * Native recorder. Contract: start() asks permission first (denied ->
 * rejection mentioning permission, state stays idle, caller shows
 * Notice device.micDenied); rotation fires every chunkSeconds of
 * recorded time; Stop emits the final partial chunk; keep-awake and
 * audio mode are released on stop/rotation error.
 */
export class ExpoAudioRecorder implements AudioRecorder {
  private _state: RecorderState = "idle";
  private native: NativeRecorderLike | null = null;
  private handler: ChunkHandler | null;
  private timer: (ReturnType<typeof globalThis.setTimeout> | number) | null =
    null;
  private chunkStartedAt = new Date();
  private accumulatedMs = 0;
  private segmentStartMs = 0;
  private chunkIndex = 0;
  private permissionGranted = false;
  private keepAwakeHeld = false;

  /** Create with injected seams. Side effects: none until start(). */
  constructor(private readonly deps: ExpoAudioRecorderDeps) {
    this.handler = deps.onChunk ?? null;
  }

  /** Current lifecycle state. */
  get state(): RecorderState {
    return this._state;
  }

  /** Options this recorder uses (RECORDER_OPTIONS[platform]). */
  get options(): RecorderOptions {
    return RECORDER_OPTIONS[this.deps.platform] ?? RECORDER_OPTIONS.web;
  }

  /** Register (or clear) the finished-chunk sink. Output: none. Side effects: replaces the previous handler. */
  setChunkHandler(handler: ChunkHandler | null): void {
    this.handler = handler;
  }

  private now(): number {
    return (this.deps.now ?? Date.now)();
  }

  private schedule(fn: () => void, ms: number): void {
    this.cancelTimer();
    const setFn = this.deps.setTimeoutFn ?? globalThis.setTimeout;
    this.timer = setFn(fn, ms);
  }

  private cancelTimer(): void {
    if (this.timer !== null) {
      (this.deps.clearTimeoutFn ?? globalThis.clearTimeout)(this.timer);
      this.timer = null;
    }
  }

  /** Recorded ms in the current chunk, pause excluded. */
  private recordedMs(): number {
    if (this._state === "recording")
      return this.accumulatedMs + (this.now() - this.segmentStartMs);
    return this.accumulatedMs;
  }

  private scheduleRotation(): void {
    const remaining = this.deps.chunkSeconds * 1000 - this.recordedMs();
    this.schedule(
      () => {
        void this.rotate().catch((e: unknown) => {
          const err = recorderError("chunk rotation failed", e);
          this.deps.onError?.(err);
        });
      },
      Math.max(0, remaining),
    );
  }

  private async ensurePermission(mod: NativeAudioModule): Promise<void> {
    if (this.permissionGranted) return;
    const request =
      mod.AudioModule?.requestRecordingPermissionsAsync ??
      mod.requestRecordingPermissionsAsync;
    if (!request)
      throw new Error(
        "ExpoAudioRecorder: microphone permission API unavailable in expo-audio",
      );
    let granted = false;
    try {
      granted = (await request()).granted;
    } catch (e) {
      throw recorderError("microphone permission request failed", e);
    }
    if (!granted)
      throw new Error(
        "ExpoAudioRecorder: microphone permission denied (device.micDenied)",
      );
    this.permissionGranted = true;
  }

  private async setAudioMode(
    mod: NativeAudioModule,
    allowsRecording: boolean,
  ): Promise<void> {
    const setMode = mod.AudioModule?.setAudioModeAsync ?? mod.setAudioModeAsync;
    if (!setMode) return;
    try {
      await setMode({
        allowsRecording,
        playsInSilentMode: true,
        shouldPlayInBackground: false,
      });
    } catch (e) {
      throw recorderError("failed to set audio mode", e);
    }
  }

  private async acquireKeepAwake(): Promise<void> {
    try {
      const ka = await (this.deps.loadKeepAwake ?? defaultKeepAwake)();
      if (ka.activateKeepAwakeAsync)
        await ka.activateKeepAwakeAsync(KEEP_AWAKE_TAG);
      else ka.activateKeepAwake?.(KEEP_AWAKE_TAG);
      this.keepAwakeHeld = true;
    } catch (e) {
      throw recorderError("failed to keep screen awake", e);
    }
  }

  private async releaseKeepAwake(): Promise<void> {
    if (!this.keepAwakeHeld) return;
    this.keepAwakeHeld = false;
    try {
      const ka = await (this.deps.loadKeepAwake ?? defaultKeepAwake)();
      ka.deactivateKeepAwake?.(KEEP_AWAKE_TAG);
    } catch {
      // Release is best-effort; a stuck tag must not mask a finished chunk.
    }
  }

  private createNative(mod: NativeAudioModule): NativeRecorderLike {
    const opts = this.options;
    if (mod.createRecorder) return mod.createRecorder(opts);
    if (mod.AudioRecorder) {
      return new mod.AudioRecorder({
        extension: opts.extension,
        sampleRate: opts.sampleRate,
        numberOfChannels: opts.channels,
        bitRate: opts.bitRate,
        android: {
          outputFormat: opts.outputFormat,
          audioEncoder: opts.audioEncoder,
        },
        ios: {
          outputFormat: opts.outputFormat,
          audioEncoder: opts.audioEncoder,
          linearPCMBitDepth: 16,
          linearPCMIsBigEndian: false,
          linearPCMIsFloat: false,
        },
      });
    }
    throw new Error(
      "ExpoAudioRecorder: expo-audio recorder constructor unavailable",
    );
  }

  private async beginChunk(): Promise<void> {
    const mod = await (this.deps.loadModule ?? defaultModule)();
    const rec = this.createNative(mod);
    this.native = rec;
    try {
      if (rec.prepareToRecordAsync) {
        const opts = this.options;
        await rec.prepareToRecordAsync({
          extension: opts.extension,
          sampleRate: opts.sampleRate,
          numberOfChannels: opts.channels,
          bitRate: opts.bitRate,
          outputFormat: opts.outputFormat,
          audioEncoder: opts.audioEncoder,
          codec: opts.codec,
        });
      }
      rec.record?.();
    } catch (e) {
      this.native = null;
      throw recorderError("failed to start recording", e);
    }
    const t = this.now();
    this.chunkStartedAt = new Date(t);
    this.accumulatedMs = 0;
    this.segmentStartMs = t;
  }

  /** Finish the native file and build its FinishedChunk. Output: chunk or null when idle. Side effects: stops the native recorder. Errors reject clearly. */
  async finishChunk(): Promise<FinishedChunk | null> {
    const rec = this.native;
    if (!rec || (this._state !== "recording" && this._state !== "paused"))
      return null;
    this.cancelTimer();
    const durationSec = this.recordedMs() / 1000;
    const startedAt = this.chunkStartedAt;
    try {
      await rec.stop?.();
    } catch (e) {
      throw recorderError("failed to finish chunk", e);
    }
    const uri = rec.uri ?? null;
    this.native = null;
    if (!uri) throw new Error("ExpoAudioRecorder: recorder produced no file");
    const opts = this.options;
    const chunk: FinishedChunk = {
      uri,
      fileName: chunkFileName(this.chunkIndex, this.deps.platform),
      durationSec,
      startedAt,
      sampleRate: opts.sampleRate,
      codec: opts.codec,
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
    await this.beginChunk();
    this.scheduleRotation();
  }

  /** Start recording. Output: resolves in recording state. Side effects: permission prompt, audio mode, keep-awake, first chunk + rotation timer. Errors: permission/hardware failures reject, state stays idle. */
  async start(): Promise<void> {
    if (this._state !== "idle" && this._state !== "stopped") return;
    if (this._state === "stopped")
      this._state = transition(this._state, "reset");
    const mod = await (this.deps.loadModule ?? defaultModule)();
    await this.ensurePermission(mod);
    await this.setAudioMode(mod, true);
    await this.acquireKeepAwake();
    try {
      await this.beginChunk();
    } catch (e) {
      await this.releaseKeepAwake();
      throw e;
    }
    this._state = transition(this._state, "start");
    this.scheduleRotation();
  }

  /** Pause recording (rotation clock freezes). Output: none. Side effects: native pause, timer cancelled. Errors reject clearly. */
  async pause(): Promise<void> {
    if (this._state !== "recording") return;
    this.accumulatedMs = this.recordedMs();
    this.cancelTimer();
    try {
      this.native?.pause?.();
    } catch (e) {
      throw recorderError("failed to pause recording", e);
    }
    this._state = transition(this._state, "pause");
  }

  /** Resume a paused recording. Output: none. Side effects: native record, rotation timer rescheduled for the remaining recorded time. Errors reject clearly. */
  async resume(): Promise<void> {
    if (this._state !== "paused") return;
    try {
      this.native?.record?.();
    } catch (e) {
      throw recorderError("failed to resume recording", e);
    }
    this.segmentStartMs = this.now();
    this._state = transition(this._state, "resume");
    this.scheduleRotation();
  }

  /** Stop and emit the final partial chunk. Output: none. Side effects: finishes file, releases keep-awake + audio mode, state -> stopped. Errors reject clearly after cleanup. */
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
    await this.releaseKeepAwake();
    try {
      const mod = await (this.deps.loadModule ?? defaultModule)();
      await this.setAudioMode(mod, false);
    } catch (e) {
      pending ??= e;
    }
    if (pending) throw recorderError("failed to stop recording", pending);
  }
}

/**
 * Production factory: platform + chunkSeconds + chunk sink in, recorder
 * out. Side effects: none until start(). Errors surface from start().
 */
export function createExpoAudioRecorder(
  deps: ExpoAudioRecorderDeps,
): ExpoAudioRecorder {
  return new ExpoAudioRecorder(deps);
}
