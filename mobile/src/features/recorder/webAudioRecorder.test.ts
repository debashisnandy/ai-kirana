/**
 * WebAudioRecorder tests (W1): fake clock + fake MediaRecorder only.
 * Must never: touch a real mic, network, or browser MediaRecorder.
 */
import { RECORDER_OPTIONS } from "../../lib/recorder";
import {
  getWebChunkBlob,
  WebAudioRecorder,
  type MediaRecorderLike,
} from "./webAudioRecorder";

/** Manual clock + timer wheel: advance() fires due timers in order. */
class FakeTime {
  t = 1_700_000_000_000;
  private timers: { id: number; at: number; fn: () => void }[] = [];
  private nextId = 1;
  now = (): number => this.t;
  setTimeoutFn = (fn: () => void, ms: number): number => {
    const id = this.nextId++;
    this.timers.push({ id, at: this.t + ms, fn });
    return id as never;
  };
  clearTimeoutFn = (id: number): void => {
    this.timers = this.timers.filter((x) => x.id !== (id as unknown as number));
  };
  advance(ms: number): void {
    const target = this.t + ms;
    for (;;) {
      const due = this.timers
        .filter((x) => x.at <= target)
        .sort((a, b) => a.at - b.at)[0];
      if (!due) break;
      this.t = due.at;
      this.timers = this.timers.filter((x) => x.id !== due.id);
      due.fn();
    }
    this.t = target;
  }
}

/** Flush pending microtasks after firing fake timers. */
async function flush(): Promise<void> {
  for (let i = 0; i < 10; i++) await Promise.resolve();
}

/** Fake MediaRecorder: stop emits one blob part then onstop. */
class FakeMR implements MediaRecorderLike {
  state = "inactive";
  ondataavailable: MediaRecorderLike["ondataavailable"] = null;
  onstop: MediaRecorderLike["onstop"] = null;
  onerror: MediaRecorderLike["onerror"] = null;
  start(): void {
    this.state = "recording";
  }
  pause(): void {
    this.state = "paused";
  }
  resume(): void {
    this.state = "recording";
  }
  stop(): void {
    this.state = "inactive";
    this.ondataavailable?.({ data: new Blob(["x"], { type: "audio/webm" }) });
    this.onstop?.();
  }
}

function harness(chunkSeconds = 30) {
  const time = new FakeTime();
  const mimeSeen: string[] = [];
  const chunks: { uri: string; fileName: string; durationSec: number; codec: string }[] = [];
  let trackStops = 0;
  let denied: Error | null = null;
  const rec = new WebAudioRecorder({
    chunkSeconds,
    now: time.now,
    setTimeoutFn: time.setTimeoutFn as never,
    clearTimeoutFn: time.clearTimeoutFn as never,
    onChunk: (c) => {
      chunks.push(c);
    },
    getUserMedia: async () => {
      if (denied) throw denied;
      return {
        getTracks: () => [
          {
            stop: () => {
              trackStops++;
            },
          },
        ],
      };
    },
    createRecorder: (_s, o) => {
      mimeSeen.push(o.mimeType);
      return new FakeMR();
    },
    createObjectURL: () => `blob:chunk-${mimeSeen.length}`,
  });
  return {
    time,
    rec,
    mimeSeen,
    chunks,
    tracks: () => trackStops,
    deny: (e: Error) => {
      denied = e;
    },
  };
}

describe("WebAudioRecorder", () => {
  it("rotates after chunkSeconds of recorded time, excluding pause", async () => {
    const h = harness(30);
    await h.rec.start();
    h.time.advance(10_000);
    await h.rec.pause();
    h.time.advance(60_000);
    await flush();
    expect(h.chunks).toHaveLength(0);
    await h.rec.resume();
    h.time.advance(20_000);
    await flush();
    expect(h.chunks).toHaveLength(1);
    expect(h.chunks[0]!.durationSec).toBeCloseTo(30, 5);
    expect(h.chunks[0]!.fileName).toBe("chunk-0.webm");
    expect(h.rec.state).toBe("recording");
    await h.rec.stop();
  });

  it("emits the final partial chunk on Stop and stops mic tracks", async () => {
    const h = harness(30);
    await h.rec.start();
    h.time.advance(5_000);
    await h.rec.stop();
    expect(h.chunks).toHaveLength(1);
    expect(h.chunks[0]!.durationSec).toBeCloseTo(5, 5);
    expect(h.rec.state).toBe("stopped");
    expect(h.tracks()).toBe(1);
    expect(getWebChunkBlob(h.chunks[0]!.uri)?.size).toBeGreaterThan(0);
  });

  it("stays idle and rejects clearly when mic permission is denied", async () => {
    const h = harness();
    const err = new Error("denied");
    err.name = "NotAllowedError";
    h.deny(err);
    await expect(h.rec.start()).rejects.toThrow(/permission denied/);
    expect(h.rec.state).toBe("idle");
    expect(h.mimeSeen).toHaveLength(0);
  });

  it("uses web RECORDER_OPTIONS (webm/opus, 48kHz mono), never m4a", async () => {
    const h = harness();
    await h.rec.start();
    expect(h.mimeSeen[0]).toContain("audio/webm");
    expect(h.rec.options).toEqual(RECORDER_OPTIONS.web);
    h.time.advance(30_000);
    await flush();
    expect(h.chunks[0]!.codec).toBe("audio/webm");
    expect(h.chunks[0]!.fileName).not.toContain("m4a");
    await h.rec.stop();
  });
});
