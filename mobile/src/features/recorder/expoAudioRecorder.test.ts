/**
 * ExpoAudioRecorder tests (W1): fake clock + fake native module only.
 * Must never: touch a real mic, network, or expo-audio native code.
 */
import { chunkFileName, RECORDER_OPTIONS } from "../../lib/recorder";
import {
  ExpoAudioRecorder,
  expoRecordingOptions,
  type NativeAudioModule,
  type NativeRecorderLike,
} from "./expoAudioRecorder";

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

/**
 * expo-audio's JS shim on AudioRecorder.prototype.prepareToRecordAsync
 * (build/ExpoAudio.js): options given there go through
 * createRecordingOptions, which keeps the common keys plus only the
 * nested options[platform] keys; no options = the constructor's.
 */
function expoPrepareShim(
  o: Record<string, unknown>,
  platform: "android" | "ios",
): Record<string, unknown> {
  return {
    extension: o.extension,
    sampleRate: o.sampleRate,
    numberOfChannels: o.numberOfChannels,
    bitRate: o.bitRate,
    isMeteringEnabled: o.isMeteringEnabled ?? false,
    directory: o.directory,
    fileName: o.fileName,
    ...(o[platform] as Record<string, unknown> | undefined),
  };
}

/** One fake native recording session. */
class FakeNative implements NativeRecorderLike {
  uri: string | null = null;
  /** Options the native recorder really prepares with (after the shim). */
  effective: Record<string, unknown> | null = null;
  recordCalls = 0;
  pauseCalls = 0;
  released = 0;
  constructor(
    private readonly ext: string,
    private readonly n: number,
    private readonly ctorOpts: Record<string, unknown>,
    private readonly platform: "android" | "ios",
  ) {}
  async prepareToRecordAsync(o?: Record<string, unknown>): Promise<void> {
    this.effective = o ? expoPrepareShim(o, this.platform) : this.ctorOpts;
  }
  release(): void {
    this.released++;
  }
  record(): void {
    this.recordCalls++;
  }
  pause(): void {
    this.pauseCalls++;
  }
  async stop(): Promise<void> {
    this.uri = `file:///tmp/rec-${this.n}.${this.ext}`;
  }
}

function harness(platform: "android" | "ios", chunkSeconds = 30) {
  const time = new FakeTime();
  const createdOpts: unknown[] = [];
  const natives: FakeNative[] = [];
  const chunks: {
    uri: string;
    fileName: string;
    durationSec: number;
    codec: string;
  }[] = [];
  const modes: Record<string, unknown>[] = [];
  let keepAwake = 0;
  let keepReleased = 0;
  let granted = true;
  const rec = new ExpoAudioRecorder({
    platform,
    chunkSeconds,
    now: time.now,
    setTimeoutFn: time.setTimeoutFn as never,
    clearTimeoutFn: time.clearTimeoutFn as never,
    onChunk: (c) => {
      chunks.push(c);
    },
    // Same shape as the installed expo-audio 58 index exports: the
    // recorder class lives on AudioModule, the helpers are top-level.
    loadModule: (): NativeAudioModule => ({
      AudioModule: {
        AudioRecorder: class {
          constructor(opts: Record<string, unknown>) {
            createdOpts.push(opts);
            const n = new FakeNative(
              String(opts.extension),
              natives.length,
              opts,
              platform,
            );
            natives.push(n);
            return n;
          }
        } as unknown as new (o: Record<string, unknown>) => NativeRecorderLike,
      },
      requestRecordingPermissionsAsync: async () => ({ granted }),
      setAudioModeAsync: async (m) => {
        modes.push(m);
      },
    }),
    loadKeepAwake: () => ({
      activateKeepAwakeAsync: async () => {
        keepAwake++;
      },
      deactivateKeepAwake: () => {
        keepReleased++;
      },
    }),
  });
  return {
    time,
    rec,
    createdOpts,
    natives,
    chunks,
    modes,
    keep: () => ({ keepAwake, keepReleased }),
    deny: () => {
      granted = false;
    },
  };
}

describe("ExpoAudioRecorder", () => {
  it("rotates after chunkSeconds of recorded time, excluding pause", async () => {
    const h = harness("android", 30);
    await h.rec.start();
    h.time.advance(10_000);
    await h.rec.pause();
    h.time.advance(60_000);
    await flush();
    expect(h.chunks).toHaveLength(0);
    await h.rec.resume();
    h.time.advance(19_999);
    await flush();
    expect(h.chunks).toHaveLength(0);
    h.time.advance(1);
    await flush();
    expect(h.chunks).toHaveLength(1);
    expect(h.chunks[0]!.durationSec).toBeCloseTo(30, 5);
    expect(h.rec.state).toBe("recording");
    await h.rec.stop();
  });

  it("emits the final partial chunk on Stop", async () => {
    const h = harness("android", 30);
    await h.rec.start();
    h.time.advance(7_000);
    await h.rec.stop();
    expect(h.chunks).toHaveLength(1);
    expect(h.chunks[0]!.durationSec).toBeCloseTo(7, 5);
    expect(h.rec.state).toBe("stopped");
    expect(h.keep()).toEqual({ keepAwake: 1, keepReleased: 1 });
  });

  it("stays idle and rejects clearly when mic permission is denied", async () => {
    const h = harness("android");
    h.deny();
    await expect(h.rec.start()).rejects.toThrow(/permission denied/);
    expect(h.rec.state).toBe("idle");
    expect(h.natives).toHaveLength(0);
    expect(h.keep().keepAwake).toBe(0);
  });

  it.each(["android", "ios"] as const)(
    "passes RECORDER_OPTIONS[%s] and chunkFileName names, never m4a",
    async (platform) => {
      const h = harness(platform);
      await h.rec.start();
      expect(h.createdOpts[0]).toEqual(expoRecordingOptions(platform));
      // What native really prepares with must still carry the container
      // and encoder. Pre-fix the flat options were handed to
      // prepareToRecordAsync, whose shim dropped them: Android recorded
      // 3GP/AMR and iOS lost its LPCM/WAV settings.
      expect(h.natives[0]!.effective).toEqual(expoRecordingOptions(platform));
      expect(h.natives[0]!.effective).toMatchObject({
        extension: `.${RECORDER_OPTIONS[platform].extension}`,
        sampleRate: RECORDER_OPTIONS[platform].sampleRate,
        numberOfChannels: 1,
        outputFormat: RECORDER_OPTIONS[platform].outputFormat,
      });
      h.time.advance(30_000);
      await flush();
      expect(h.chunks[0]!.fileName).toBe(chunkFileName(0, platform));
      expect(h.chunks[0]!.fileName).not.toContain("m4a");
      expect(h.modes[0]).toMatchObject({ allowsRecording: true });
      await h.rec.stop();
      expect(h.chunks[h.chunks.length - 1]!.fileName).toBe(
        chunkFileName(1, platform),
      );
    },
  );

  // Protects: the options match what expo-audio's native side parses.
  // iOS AVFormatIDKey comes from a 4-char code and the file extension
  // must include the dot; Android needs webm + opus (patched encoder).
  it("builds expo-audio native options: iOS lpcm .wav, Android webm/opus", () => {
    expect(expoRecordingOptions("ios")).toMatchObject({
      extension: ".wav",
      outputFormat: "lpcm",
      sampleRate: 16000,
      numberOfChannels: 1,
      audioQuality: 127,
      linearPCMBitDepth: 16,
      linearPCMIsFloat: false,
      linearPCMIsBigEndian: false,
    });
    expect(String(expoRecordingOptions("ios").outputFormat)).toHaveLength(4);
    expect(expoRecordingOptions("android")).toMatchObject({
      extension: ".webm",
      outputFormat: "webm",
      audioEncoder: "opus",
      sampleRate: 48000,
      numberOfChannels: 1,
    });
    for (const p of ["ios", "android"] as const)
      expect(JSON.stringify(expoRecordingOptions(p))).not.toMatch(
        /m4a|aac|mpeg4/,
      );
  });

  // Protects: a missing recorder class is a clear rejection, never a crash.
  it("rejects clearly when expo-audio has no AudioModule.AudioRecorder", async () => {
    const rec = new ExpoAudioRecorder({
      platform: "ios",
      chunkSeconds: 30,
      loadModule: () => ({
        requestRecordingPermissionsAsync: async () => ({ granted: true }),
        setAudioModeAsync: async () => undefined,
      }),
      loadKeepAwake: () => ({}),
    });
    await expect(rec.start()).rejects.toThrow(
      /AudioModule.AudioRecorder unavailable/,
    );
    expect(rec.state).toBe("idle");
  });

  // Protects: every finished native recorder is released (no leak per chunk).
  it("releases each native recorder after its chunk is finished", async () => {
    const h = harness("android", 30);
    await h.rec.start();
    h.time.advance(30_000);
    await flush();
    await h.rec.stop();
    expect(h.natives).toHaveLength(2);
    expect(h.natives.map((n) => n.released)).toEqual([1, 1]);
  });
});
