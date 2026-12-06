/**
 * Recorder tests (guide §9.2): state machine + per-platform codec table.
 * Must never: allow .m4a/AAC or throw on an illegal transition.
 */
import {
  chunkFileName,
  RECORDER_OPTIONS,
  recorderOptionsFor,
  transition,
  type RecorderState,
} from "./recorder";

// Protects: legal transitions follow idle→recording⇄paused→stopped→idle.
describe("recorder state machine", () => {
  it.each([
    ["idle", "start", "recording"],
    ["recording", "pause", "paused"],
    ["paused", "resume", "recording"],
    ["recording", "stop", "stopped"],
    ["paused", "stop", "stopped"],
    ["stopped", "reset", "idle"],
  ] as [RecorderState, string, RecorderState][])(
    "%s + %s → %s",
    (state, event, want) => {
      expect(transition(state, event as never)).toBe(want);
    },
  );

  // Protects: illegal transitions are no-ops returning the same state.
  it.each([
    ["idle", "pause"],
    ["idle", "stop"],
    ["idle", "resume"],
    ["recording", "start"],
    ["recording", "resume"],
    ["paused", "start"],
    ["paused", "pause"],
    ["stopped", "start"],
    ["stopped", "pause"],
  ] as [RecorderState, string][])(
    "%s + %s is ignored (no-op)",
    (state, event) => {
      expect(transition(state, event as never)).toBe(state);
    },
  );

  // Protects: a full session walks the whole lifecycle.
  it("walks idle → recording → paused → recording → stopped → idle", () => {
    let s: RecorderState = "idle";
    s = transition(s, "start");
    s = transition(s, "pause");
    s = transition(s, "resume");
    s = transition(s, "stop");
    expect(s).toBe("stopped");
    expect(transition(s, "reset")).toBe("idle");
  });
});

// Protects: per-platform codec/extension table (§7.2), never .m4a.
describe("per-platform recording options", () => {
  it.each([
    ["android", "audio/webm", "webm", 48000],
    ["ios", "audio/wav", "wav", 16000],
    ["web", "audio/webm", "webm", 48000],
  ] as const)("%s → codec %s, .%s, %s Hz mono", (os, codec, ext, rate) => {
    const opts = recorderOptionsFor(os);
    expect(opts.codec).toBe(codec);
    expect(opts.extension).toBe(ext);
    expect(opts.sampleRate).toBe(rate);
    expect(opts.channels).toBe(1);
  });

  // Protects: no platform ever records .m4a/AAC (backend 415).
  it("never uses .m4a on any platform", () => {
    for (const opts of Object.values(RECORDER_OPTIONS))
      expect(opts.extension).not.toBe("m4a");
    expect(chunkFileName(3, "android")).toBe("chunk-3.webm");
    expect(chunkFileName(3, "ios")).toBe("chunk-3.wav");
  });
});
