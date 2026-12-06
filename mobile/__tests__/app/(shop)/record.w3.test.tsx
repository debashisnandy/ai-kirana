/**
 * W3 tests: Record screen wiring (guide §4 W3).
 * Responsibility: pin Start disabled while the shop is closed, the
 * Uploading sticker from the real queue, the failed-row Retry button
 * and the __DEV__ fixture going through the queue (seq 0 then 1).
 * Must never: hit the network or a native module (fakes only, R23).
 */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react-native";
import React from "react";
import { SafeAreaProvider } from "react-native-safe-area-context";
import Record from "../../../app/(shop)/record";
import { ToastProvider } from "../../../src/components/ui/Toast";
import { SessionProvider } from "../../../src/features/auth/session";
import {
  RecorderSessionProvider,
  type RecorderSessionDeps,
} from "../../../src/features/recorder/useRecorderSession";
import { buildChunkMeta } from "../../../src/lib/chunker";
import { LanguageProvider } from "../../../src/lib/i18n";
import type { QueueEntry } from "../../../src/lib/uploadQueue";
import { MemoryStorage } from "../../../src/lib/storage";
import {
  FakeApiClient,
  FakeClock,
  FakeFileStore,
  FakeRecorder,
} from "../../../src/testing/fakes";

jest.mock("expo-router", () => ({
  useRouter: () => ({ push: jest.fn(), replace: jest.fn() }),
  usePathname: () => "/(shop)/record",
}));

jest.mock("../../../src/lib/client", () => ({
  api: {
    healthz: jest.fn(async () => ({
      status: "ok",
      mock: false,
      gemini: "live",
    })),
    login: jest.fn(),
    gql: jest.fn(),
    uploadChunk: jest.fn(async () => ({ ok: true, status: 201 })),
  },
  tokenStore: {
    getToken: async () => "tok-1",
    setToken: async () => undefined,
    clearToken: async () => undefined,
  },
}));

const QUEUE_KEY = "uploadQueue:v1";
const SHOP = { id: "shop-1", timezone: "Asia/Kolkata" };
const ACK = { ok: true, status: 201, duplicate: false } as const;

interface Harness {
  deps: RecorderSessionDeps;
  api: FakeApiClient;
  files: FakeFileStore;
  storage: MemoryStorage;
  recorder: FakeRecorder;
}

function makeHarness(): Harness {
  const api = new FakeApiClient();
  const files = new FakeFileStore();
  const storage = new MemoryStorage();
  const recorder = new FakeRecorder();
  let ids = 0;
  let tempFiles = 0;
  const deps: RecorderSessionDeps = {
    api,
    storage,
    files,
    clock: new FakeClock(),
    recorder,
    platform: "web",
    deviceId: "mobile-1",
    fallbackShopId: "shop-1",
    chunkSeconds: 30,
    getShop: () => SHOP,
    writeTempFile: async (bytes) => {
      tempFiles += 1;
      return files.seedTemp(`fixture-temp-${tempFiles}.webm`, bytes);
    },
    newId: () => `client-${++ids}`,
  };
  return { deps, api, files, storage, recorder };
}

async function seedEntry(
  h: Harness,
  state: QueueEntry["state"],
  lastError?: string,
): Promise<void> {
  const bytes = new TextEncoder().encode("seeded-chunk");
  const meta = buildChunkMeta({
    deviceId: "mobile-1",
    shopId: "shop-1",
    chunkSeq: 0,
    startedAt: new Date("2026-12-06T04:30:00.000Z"),
    timeZone: "Asia/Kolkata",
    durationSec: 30,
    sampleRate: 48000,
    codec: "audio/webm",
    bytes,
    clientChunkId: "client-seed",
  });
  h.files.files.set("file:///docs/chunks/chunk-0.webm", bytes);
  await h.storage.set(
    QUEUE_KEY,
    JSON.stringify([
      {
        id: "client-seed",
        seq: 0,
        fileUri: "file:///docs/chunks/chunk-0.webm",
        fileName: "chunk-0.webm",
        meta,
        state,
        attempts: 0,
        checksumResent: false,
        createdAt: 1,
        ...(lastError ? { lastError } : {}),
      },
    ]),
  );
}

function wrap(h: Harness, node: React.ReactNode): React.JSX.Element {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false, networkMode: "always" } },
  });
  return (
    <SafeAreaProvider
      initialMetrics={{
        insets: { top: 0, bottom: 0, left: 0, right: 0 },
        frame: { x: 0, y: 0, width: 390, height: 844 },
      }}
    >
      <QueryClientProvider client={qc}>
        <LanguageProvider storage={new MemoryStorage()}>
          <SessionProvider>
            <ToastProvider>
              <RecorderSessionProvider deps={h.deps}>
                {node}
              </RecorderSessionProvider>
            </ToastProvider>
          </SessionProvider>
        </LanguageProvider>
      </QueryClientProvider>
    </SafeAreaProvider>
  );
}

describe("Record screen (W3)", () => {
  it("disables Start while the shop switch is off and never starts", async () => {
    const h = makeHarness();
    await render(wrap(h, <Record />));
    await fireEvent.press(screen.getByLabelText("Shop open"));
    await waitFor(() => {
      expect(
        screen.getByTestId("record-start").props.accessibilityState.disabled,
      ).toBe(true);
    });
    await fireEvent.press(screen.getByTestId("record-start"));
    expect(h.recorder.calls).not.toContain("start");
  });

  it("stops recording and drains when the shop switch turns off mid-recording", async () => {
    const h = makeHarness();
    h.api.scriptUploads({ ok: false, status: 500, error: "down" }, ACK);
    await render(wrap(h, <Record />));
    await fireEvent.press(screen.getByTestId("upload-fixture"));
    await waitFor(() => expect(h.api.uploadCalls).toHaveLength(1));
    await fireEvent.press(await screen.findByTestId("record-start"));
    await screen.findByTestId("record-stop");
    await fireEvent.press(screen.getByLabelText("Shop open"));
    await waitFor(() => {
      expect(h.recorder.calls).toContain("stop");
    });
    await waitFor(() => expect(h.api.uploadCalls).toHaveLength(2));
  });

  it("shows the Uploading sticker while the queue has pending chunks", async () => {
    const h = makeHarness();
    h.api.scriptUploads({ ok: false, status: 500, error: "down" });
    await seedEntry(h, "queued");
    await render(wrap(h, <Record />));
    await waitFor(() => {
      expect(screen.getByTestId("device-status")).toBeTruthy();
      expect(screen.getByText("Uploading")).toBeTruthy();
    });
  });

  it("shows Retry on a failed chunk row and pressing it uploads again", async () => {
    const h = makeHarness();
    h.api.scriptUploads(ACK);
    await seedEntry(h, "failed", "bad codec");
    await render(wrap(h, <Record />));
    const retry = await screen.findByTestId("chunk-retry-0");
    expect(screen.getByText(/bad codec/)).toBeTruthy();
    await fireEvent.press(retry);
    await waitFor(() => {
      expect(h.api.uploadCalls).toHaveLength(1);
    });
    await waitFor(() => {
      expect(screen.queryByTestId("chunk-retry-0")).toBeNull();
    });
  });

  it("sends two fixture taps through the queue as seq 0 then 1", async () => {
    const h = makeHarness();
    await render(wrap(h, <Record />));
    await fireEvent.press(screen.getByTestId("upload-fixture"));
    await waitFor(() => expect(h.api.uploadCalls).toHaveLength(1));
    await fireEvent.press(screen.getByTestId("upload-fixture"));
    await waitFor(() => expect(h.api.uploadCalls).toHaveLength(2));
    expect(h.api.uploadCalls.map((c) => c.meta.chunkSeq)).toEqual([0, 1]);
    expect(h.api.uploadCalls[0]?.meta.clientChunkId).not.toBe(
      h.api.uploadCalls[1]?.meta.clientChunkId,
    );
  });
});
