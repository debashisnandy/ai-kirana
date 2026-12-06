/**
 * Recorder state machine + per-platform recording formats (pure).
 * Responsibility: idle/recording/paused/stopped transitions and the one
 * codec table the chunker/uploader read.
 * Must never: record in M4A/AAC (backend 415), do I/O, or throw on an
 * illegal transition (illegal = no-op, guide §7.5).
 */
import { Platform } from "react-native";

/** Recorder lifecycle states (guide §7.5). */
export type RecorderState = "idle" | "recording" | "paused" | "stopped";

/** Events that drive the state machine. */
export type RecorderEvent = "start" | "pause" | "resume" | "stop" | "reset";

/**
 * Pure transition. Contract: idle-start→recording, recording-pause→
 * paused, paused-resume→recording, recording/paused-stop→stopped,
 * stopped-reset→idle; every other pair returns the same state (no-op).
 */
export function transition(
  state: RecorderState,
  event: RecorderEvent,
): RecorderState {
  switch (`${state}:${event}`) {
    case "idle:start":
      return "recording";
    case "recording:pause":
      return "paused";
    case "paused:resume":
      return "recording";
    case "recording:stop":
    case "paused:stop":
      return "stopped";
    case "stopped:reset":
      return "idle";
    default:
      return state;
  }
}

/** Platform key for the recording-options table. */
export type RecorderPlatform = "android" | "ios" | "web";

/** Recording options for one platform (guide §7.2). */
export interface RecorderOptions {
  /**
   * expo-audio outputFormat value: Android `AndroidOutputFormat`
   * ("webm"); iOS a 4-char Core Audio format code ("lpcm" = Linear
   * PCM, written as WAV because the file extension is .wav). Web
   * ignores it (MediaRecorder picks the mime).
   */
  outputFormat: string;
  /**
   * expo-audio audioEncoder value. Android "opus" needs the
   * patches/expo-audio+*.patch encoder (stock expo-audio has no Opus,
   * and WebM accepts only Opus/Vorbis). iOS/web: informational only.
   */
  audioEncoder: string;
  sampleRate: number;
  channels: 1;
  /** Value sent as the multipart `codec` field. */
  codec: "audio/webm" | "audio/wav";
  /** File extension without dot. */
  extension: "webm" | "wav";
  bitRate?: number;
}

/**
 * The one per-platform table (guide §7.2). Android/web: webm/opus
 * 48 kHz mono; iOS: Linear PCM WAV 16 kHz mono 16-bit. Never M4A.
 */
export const RECORDER_OPTIONS: Record<RecorderPlatform, RecorderOptions> = {
  android: {
    outputFormat: "webm",
    audioEncoder: "opus",
    sampleRate: 48000,
    channels: 1,
    codec: "audio/webm",
    extension: "webm",
  },
  ios: {
    outputFormat: "lpcm",
    audioEncoder: "pcm",
    sampleRate: 16000,
    channels: 1,
    codec: "audio/wav",
    extension: "wav",
    bitRate: 256000,
  },
  web: {
    outputFormat: "webm",
    audioEncoder: "opus",
    sampleRate: 48000,
    channels: 1,
    codec: "audio/webm",
    extension: "webm",
  },
};

/** Options for a platform key. Contract: unknown → web (webm/opus). */
export function recorderOptionsFor(
  platform: RecorderPlatform,
): RecorderOptions {
  return RECORDER_OPTIONS[platform] ?? RECORDER_OPTIONS.web;
}

/** Options for the running platform (Platform.OS). */
export function currentRecorderOptions(): RecorderOptions {
  const os = Platform.OS;
  return recorderOptionsFor(os === "android" || os === "ios" ? os : "web");
}

/** Chunk file name for a seq, e.g. chunk-3.webm (never M4A). */
export function chunkFileName(
  chunkSeq: number,
  platform: RecorderPlatform,
): string {
  return `chunk-${chunkSeq}.${recorderOptionsFor(platform).extension}`;
}

/**
 * File name a chunk is stored under in the upload queue, e.g.
 * chunk-3-6f1c…e2.webm. Inputs: seq, platform, the chunk's unique
 * clientChunkId. Pure. The id makes the name unique across days and
 * devices: seq restarts at 0 every shop-local day, so a seq-only name
 * would let today's chunk-0 overwrite yesterday's unacknowledged
 * chunk-0 (P1 audio loss). Characters outside [A-Za-z0-9-] are dropped
 * so the name is always a safe single path segment.
 */
export function queueFileName(
  chunkSeq: number,
  platform: RecorderPlatform,
  clientChunkId: string,
): string {
  const id = clientChunkId.replace(/[^A-Za-z0-9-]/g, "");
  return `chunk-${chunkSeq}-${id}.${recorderOptionsFor(platform).extension}`;
}

/** One finished chunk handed to the upload path (W3). */
export interface FinishedChunk {
  /** Temp file URI (native file:// or web blob: URL). */
  uri: string;
  /** Suggested temp file name from chunkFileName (queue seq is authoritative). */
  fileName: string;
  /** Recorded seconds in this chunk, pause time excluded. */
  durationSec: number;
  /** When this chunk's recording started. */
  startedAt: Date;
  sampleRate: number;
  codec: RecorderOptions["codec"];
}

/** Callback receiving each finished chunk (rotation or Stop). */
export type ChunkHandler = (chunk: FinishedChunk) => void | Promise<void>;

/**
 * Hardware seam (execution-plan §2.1): expo-audio implements this on
 * device; tests use the fake in src/testing. Methods mirror the state
 * machine events. Errors (mic denied) surface as rejections.
 * Optional W1 members: finishChunk() finishes the current file without
 * stopping the session conceptually (implementations rotate or stop);
 * setChunkHandler registers the rotation/Stop sink. Optional so the
 * existing FakeRecorder still satisfies this interface unchanged.
 */
export interface AudioRecorder {
  readonly state: RecorderState;
  start(): Promise<void>;
  pause(): Promise<void>;
  resume(): Promise<void>;
  stop(): Promise<void>;
  /** Finish current file and return it, or null when nothing is recording. Errors reject with a clear message. */
  finishChunk?(): Promise<FinishedChunk | null>;
  /** Register (or clear with null) the finished-chunk sink. Side effect: replaces any previous handler. */
  setChunkHandler?(handler: ChunkHandler | null): void;
  /**
   * Register (or clear) the sink for errors that happen outside a call
   * (chunk rotation, MediaRecorder errors). After such an error the
   * recorder has stopped; `state` tells the caller where it ended.
   */
  setErrorHandler?(handler: ((error: Error) => void) | null): void;
}
