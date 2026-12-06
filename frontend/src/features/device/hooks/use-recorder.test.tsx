import { StrictMode } from "react";
import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { writeShop } from "@/lib/session/stored-shop";
import { TEST_SHOP } from "@/testing/render-page";
import { example } from "@/testing/v4-example";
import { TestProvider } from "@/testing/test-provider";
import { useRecorder } from "./use-recorder";

let failOn: "" | "construct" | "start" = "";
class FakeRecorder {
  static all: FakeRecorder[] = [];
  state = "inactive";
  mimeType = "audio/webm";
  ondataavailable: ((e: { data: Blob }) => void) | null = null;
  onstop: (() => void) | null = null;
  onerror: (() => void) | null = null;
  constructor() {
    if (failOn === "construct") throw new Error("unsupported");
    FakeRecorder.all.push(this);
  }
  start() {
    if (failOn === "start") throw new Error("device taken");
    this.state = "recording";
  }
  stop() {
    if (this.state !== "recording") throw new Error("InvalidStateError");
    this.state = "inactive";
    this.ondataavailable?.({ data: new Blob(["x"]) });
    this.ondataavailable?.({ data: new Blob([]) });
    this.onstop?.();
  }
}
const stopTrack = vi.fn();
const getUserMedia = vi.fn();
let uploads: {
  body: Record<string, unknown>;
  headers: Record<string, string>;
}[] = [];
let uploadReply: () => Promise<Response>;

const live = () => FakeRecorder.all.filter((r) => r.state === "recording");
const setup = () => renderHook(useRecorder, { wrapper: TestProvider });
const advance = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
const settle = async () => {
  // Checksums are real async work that fake timers don't drive.
  for (let i = 0; i < 20; i++)
    await act(async () => {
      await new Promise<void>((r) => setImmediate(r));
    });
};
const toast = () =>
  [...document.querySelectorAll('[role="alert"]')]
    .map((e) => e.textContent)
    .join();

beforeEach(() => {
  vi.useFakeTimers({
    now: new Date("2026-12-01T04:00:00Z"),
    toFake: [
      "setTimeout",
      "clearTimeout",
      "setInterval",
      "clearInterval",
      "Date",
    ],
  });
  writeShop(TEST_SHOP);
  localStorage.setItem("vbk_token", "token-9");
  failOn = "";
  FakeRecorder.all = [];
  uploads = [];
  const created = example<{ response: { url: string } }>(
    "r01-create-upload",
  ).response;
  const complete = example<{ response: object }>(
    "r03-complete-upload",
  ).response;
  uploadReply = async () =>
    new Response(JSON.stringify(complete), { status: 201 });
  stopTrack.mockReset();
  getUserMedia.mockReset().mockImplementation(async () => ({
    getTracks: () => [{ stop: stopTrack }],
  }));
  // jsdom has neither of these, and the real checksum isn't what's under test.
  Blob.prototype.arrayBuffer ??= async function (this: Blob) {
    return new ArrayBuffer(this.size);
  };
  vi.stubGlobal("crypto", {
    randomUUID: () => `id-${Math.random()}`,
    subtle: { digest: async () => new ArrayBuffer(32) },
  });
  vi.stubGlobal("MediaRecorder", FakeRecorder);
  vi.stubGlobal("navigator", { mediaDevices: { getUserMedia } });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init: RequestInit) => {
      if (url.endsWith("/graphql")) {
        const { query, variables } = JSON.parse(String(init.body));
        const data = query.includes("RegisterDevice")
          ? { registerDevice: { id: "dev-1" } }
          : { devices: [] };
        expect(variables.shopId).toBe("shop-9");
        return new Response(JSON.stringify({ data }));
      }
      if (url.endsWith("/complete")) return uploadReply();
      if (init.method === "PUT") return new Response(null, { status: 200 });
      uploads.push({
        body: JSON.parse(String(init.body)),
        headers: init.headers as Record<string, string>,
      });
      return new Response(JSON.stringify(created), { status: 201 });
    }),
  );
});

describe("useRecorder: recording", () => {
  it("rolls to a new chunk every 45s with one recorder at a time", async () => {
    const { result } = setup();
    act(() => result.current.start());
    await advance(0);
    expect(result.current.status).toBe("recording");
    for (let i = 1; i <= 6; i++) {
      expect(FakeRecorder.all).toHaveLength(i);
      expect(live()).toHaveLength(1);
      await advance(45_300);
    }
    expect(result.current.recording).toBe(true);
  });
  it("leaves one timer running, and none after Stop", async () => {
    const { result } = setup();
    act(() => result.current.start());
    await advance(45_300 * 4);
    expect(vi.getTimerCount()).toBe(1);
    act(() => result.current.stop());
    expect(vi.getTimerCount()).toBe(0);
  });
  it("stops for good, releasing the microphone", async () => {
    const { result } = setup();
    act(() => result.current.start());
    await advance(0);
    act(() => result.current.stop());
    await advance(200_000);
    expect(FakeRecorder.all).toHaveLength(1);
    expect(stopTrack).toHaveBeenCalledTimes(1);
    expect(result.current.recording).toBe(false);
  });
  it("can be stopped in the gap between two chunks", async () => {
    const { result } = setup();
    act(() => result.current.start());
    await advance(45_100);
    expect(live()).toHaveLength(0);
    act(() => result.current.stop());
    await advance(100_000);
    expect(FakeRecorder.all).toHaveLength(1);
  });
  it("starting twice keeps a single recorder", async () => {
    const { result } = setup();
    act(() => {
      result.current.start();
      result.current.start();
    });
    await advance(0);
    expect(live()).toHaveLength(1);
    await advance(45_300);
    expect(live()).toHaveLength(1);
  });
  it("turns the microphone off when the page is left", async () => {
    const { result, unmount } = setup();
    act(() => result.current.start());
    await advance(0);
    unmount();
    expect(live()).toHaveLength(0);
    expect(stopTrack).toHaveBeenCalledTimes(1);
    await advance(100_000);
    expect(FakeRecorder.all).toHaveLength(1);
  });
  it("works under StrictMode", async () => {
    const { result } = renderHook(useRecorder, {
      wrapper: ({ children }) => (
        <StrictMode>
          <TestProvider>{children}</TestProvider>
        </StrictMode>
      ),
    });
    act(() => result.current.start());
    await advance(0);
    expect(live()).toHaveLength(1);
  });
  it("drops the stream if stopped while the permission prompt is open", async () => {
    let allow = (_: unknown) => {};
    getUserMedia.mockImplementation(() => new Promise((r) => (allow = r)));
    const { result } = setup();
    act(() => result.current.start());
    act(() => result.current.stop());
    allow({ getTracks: () => [{ stop: stopTrack }] });
    await advance(0);
    expect(FakeRecorder.all).toHaveLength(0);
    expect(stopTrack).toHaveBeenCalledTimes(1);
  });
  it("closing the shop stops it, and a closed shop can't start", async () => {
    const { result } = setup();
    act(() => result.current.start());
    await advance(0);
    act(() => result.current.setOpen(false));
    expect(live()).toHaveLength(0);
    expect(result.current).toMatchObject({ open: false, recording: false });
    act(() => result.current.start());
    await advance(0);
    expect(result.current.error).toBe("Shop is closed");
    expect(FakeRecorder.all).toHaveLength(1);
    act(() => result.current.setOpen(true));
    act(() => result.current.start());
    await advance(0);
    expect(result.current.error).toBe("");
    expect(live()).toHaveLength(1);
  });
});

describe("useRecorder: failures are never silent", () => {
  const MIC = "Mic permission denied — please allow microphone and try again.";
  const REC =
    "This browser could not record. Check the microphone, or try another browser.";
  it("explains a denied microphone", async () => {
    getUserMedia.mockRejectedValue(new Error("denied"));
    const { result } = setup();
    act(() => result.current.start());
    await advance(0);
    expect(result.current).toMatchObject({ error: MIC, recording: false });
  });
  it.each(["construct", "start"] as const)(
    "explains a recorder that fails to %s and releases the microphone",
    async (step) => {
      failOn = step;
      const { result } = setup();
      act(() => result.current.start());
      await advance(0);
      expect(result.current).toMatchObject({ error: REC, recording: false });
      expect(stopTrack).toHaveBeenCalledTimes(1);
      expect(vi.getTimerCount()).toBe(0);
    },
  );
  it("explains a browser without MediaRecorder", async () => {
    vi.stubGlobal("MediaRecorder", undefined);
    const { result } = setup();
    act(() => result.current.start());
    await advance(0);
    expect(result.current).toMatchObject({ error: REC, recording: false });
  });
  it.each([
    ["the recorder", () => void (failOn = "start"), REC],
    ["the microphone", () => getUserMedia.mockRejectedValue(new Error()), MIC],
  ])(
    "stops claiming to record if %s fails at a rollover",
    async (_, fail, text) => {
      const { result } = setup();
      act(() => result.current.start());
      await advance(0);
      fail();
      await advance(45_300);
      expect(result.current).toMatchObject({ error: text, recording: false });
      expect(vi.getTimerCount()).toBe(0);
    },
  );
  it("stops when the recorder errors midway, keeping what was recorded", async () => {
    const { result } = setup();
    act(() => result.current.start());
    await advance(10_000);
    act(() => FakeRecorder.all[0].onerror?.());
    expect(result.current).toMatchObject({ error: REC, recording: false });
    await settle();
    expect(uploads).toHaveLength(1);
  });
  it("a failure after Stop says nothing", async () => {
    let deny = (_: unknown) => {};
    getUserMedia.mockImplementation(() => new Promise((_, r) => (deny = r)));
    const { result } = setup();
    act(() => result.current.start());
    act(() => result.current.stop());
    deny(new Error("denied"));
    await advance(0);
    expect(result.current.error).toBe("");
  });
});

describe("useRecorder: uploads", () => {
  it("sends each chunk with its details", async () => {
    const { result } = setup();
    act(() => result.current.start());
    await advance(45_300);
    await advance(40_000);
    act(() => result.current.stop());
    await settle();
    const field = (name: string) => uploads.map((u) => u.body[name]);
    expect(field("chunkSeq")).toEqual([0, 1]);
    // The shop's local time with its offset (TEST_SHOP is in Asia/Kolkata), so
    // the backend files each chunk under the shop's own day.
    expect(field("startedAt")).toEqual([
      "2026-12-01T09:30:00+05:30",
      "2026-12-01T09:30:45+05:30",
    ]);
    expect(field("durationSec")).toEqual([45, 40]);
    expect(field("shopId")).toEqual(["shop-9", "shop-9"]);
    expect(field("deviceId")).toEqual(["dev-1", "dev-1"]);
    expect(uploads[0].headers.Authorization).toBe("Bearer token-9");
    expect(result.current.chunks.map((c) => [c.seq, c.status])).toEqual([
      [1, "uploaded"],
      [0, "uploaded"],
    ]);
    expect(result.current.status).toBe("idle");
  });
  it("shows a chunk as uploading until the server has it", async () => {
    let finish = (_: Response) => {};
    uploadReply = () => new Promise((r) => (finish = r));
    const { result } = setup();
    act(() => result.current.start());
    await advance(40_000);
    act(() => result.current.stop());
    await settle();
    expect(result.current.chunks[0].status).toBe("uploading");
    expect(result.current.status).toBe("uploading");
    await act(async () =>
      finish(
        new Response(JSON.stringify({ chunkId: "ch-1", status: "RECEIVED" }), {
          status: 201,
        }),
      ),
    );
    await settle();
    expect(result.current.chunks[0].status).toBe("uploaded");
  });
  it("marks and reports a chunk that was not stored", async () => {
    uploadReply = async () =>
      new Response(JSON.stringify({ error: { message: "disk full" } }), {
        status: 500,
      });
    const { result } = setup();
    act(() => result.current.start());
    await advance(40_000);
    act(() => result.current.stop());
    await settle();
    expect(result.current.chunks[0].status).toBe("failed");
    expect(result.current.error + toast()).toContain(
      "Chunk #0 was NOT stored: disk full",
    );
  });
  it("uploads the last chunk as its owner even after signing out", async () => {
    const { result, unmount } = setup();
    act(() => result.current.start());
    await advance(40_000);
    localStorage.removeItem("vbk_token");
    unmount();
    await settle();
    expect(uploads).toHaveLength(1);
    expect(uploads[0].headers.Authorization).toBe("Bearer token-9");
  });
});
