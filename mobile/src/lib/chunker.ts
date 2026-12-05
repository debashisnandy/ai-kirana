/**
 * Chunk metadata (pure). Responsibility: chunk length clamping, SHA-256
 * checksums, startedAt/duration maths, and the per-device per-shop-day
 * sequence counter.
 * Must never: reset chunkSeq per session (same-day reuse gets 409
 * CHUNK_CONFLICT), checksum after queueing, or do network I/O.
 * Guide §7.3; checksum must equal backend Checksum (%x of sha256).
 */
import { sha256 } from "@noble/hashes/sha2";
import { isoWithOffset, shopDate } from "./dates";
import { clampChunkSec, normalizeChunkDurationSec } from "./helpers";
import type { Storage } from "./storage";

export { clampChunkSec, normalizeChunkDurationSec };

/**
 * Lowercase hex SHA-256 of the exact bytes (@noble/hashes, identical on
 * Android/iOS/web/Jest). Contract: equals backend
 * fmt.Sprintf("%x", sha256.Sum256(data)). Side effects: none.
 */
export function checksumHex(bytes: Uint8Array): string {
  const digest = sha256(bytes);
  return [...digest].map((b) => b.toString(16).padStart(2, "0")).join("");
}

/** Everything uploadChunk needs about one chunk (contract example 03). */
export interface ChunkMetaInput {
  deviceId: string;
  shopId: string;
  chunkSeq: number;
  /** Recording start instant. */
  startedAt: Date;
  /** Shop IANA zone, for the RFC 3339 offset. */
  timeZone: string;
  /** Measured seconds (rounded by normalizeChunkDurationSec). */
  durationSec: number;
  sampleRate: number;
  codec: string;
  /** Exact file bytes; checksummed before the chunk enters the queue. */
  bytes: Uint8Array;
  clientChunkId: string;
}

/** Multipart metadata for one chunk, checksum already computed. */
export interface BuiltChunkMeta {
  deviceId: string;
  shopId: string;
  chunkSeq: number;
  startedAt: string;
  durationSec: number;
  sampleRate: number;
  codec: string;
  checksum: string;
  clientChunkId: string;
}

/**
 * Build upload metadata. Contract: startedAt is isoWithOffset in the
 * shop zone; durationSec is normalised; checksum covers `bytes`.
 * Side effects: none.
 */
export function buildChunkMeta(input: ChunkMetaInput): BuiltChunkMeta {
  return {
    deviceId: input.deviceId,
    shopId: input.shopId,
    chunkSeq: input.chunkSeq,
    startedAt: isoWithOffset(input.startedAt, input.timeZone),
    durationSec: normalizeChunkDurationSec(input.durationSec),
    sampleRate: input.sampleRate,
    codec: input.codec,
    checksum: checksumHex(input.bytes),
    clientChunkId: input.clientChunkId,
  };
}

/** Persisted sequencer state: the shop day the counter belongs to. */
interface SeqState {
  day: string;
  next: number;
}

const seqKey = (deviceId: string) => `chunkSeqState:${deviceId}`;

/**
 * Monotonic chunkSeq per device per shop-day, persisted across restarts.
 * Contract: next() returns 0,1,2… within one shop-local day, persists
 * each step before returning, and resets to 0 only when the shop-local
 * date changes — never per session (§7.3). Storage errors propagate so
 * a chunk is never sent with an unpersisted seq.
 */
export class ChunkSequencer {
  constructor(
    private readonly storage: Storage,
    private readonly deviceId: string,
    private readonly timeZone: string,
  ) {}

  /** Shop-local day (YYYY-MM-DD) the counter currently belongs to. */
  async currentDay(now: Date = new Date()): Promise<string> {
    const state = await this.read();
    return state?.day ?? shopDate(this.timeZone, now).iso;
  }

  /**
   * Next seq for `now`'s shop-local day, persisted before return.
   * Side effects: one storage write.
   */
  async next(now: Date = new Date()): Promise<number> {
    const day = shopDate(this.timeZone, now).iso;
    const state = await this.read();
    const seq = state && state.day === day ? state.next : 0;
    await this.storage.set(
      seqKey(this.deviceId),
      JSON.stringify({ day, next: seq + 1 } satisfies SeqState),
    );
    return seq;
  }

  /** Peek the next seq without consuming it. Side effects: none. */
  async peek(now: Date = new Date()): Promise<number> {
    const day = shopDate(this.timeZone, now).iso;
    const state = await this.read();
    return state && state.day === day ? state.next : 0;
  }

  private async read(): Promise<SeqState | null> {
    const raw = await this.storage.get(seqKey(this.deviceId));
    if (!raw) return null;
    try {
      const parsed = JSON.parse(raw) as SeqState;
      return typeof parsed.day === "string" &&
        Number.isInteger(parsed.next) &&
        parsed.next >= 0
        ? parsed
        : null;
    } catch {
      return null;
    }
  }
}
