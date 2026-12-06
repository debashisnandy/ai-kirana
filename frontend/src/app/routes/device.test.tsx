import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { example } from "@/testing/v4-example";
import { renderPage } from "@/testing/render-page";
import { DeviceRoute } from "./device";

class FakeRecorder {
  state = "inactive";
  mimeType = "audio/webm";
  ondataavailable: ((e: { data: Blob }) => void) | null = null;
  onstop: (() => void) | null = null;
  start() {
    this.state = "recording";
  }
  stop() {
    this.state = "inactive";
    this.ondataavailable?.({ data: new Blob(["x"]) });
    this.onstop?.();
  }
}
const getUserMedia = vi.fn();
const click = (name: RegExp) =>
  act(async () => void fireEvent.click(screen.getByRole("button", { name })));

function setupGateway() {
  const create = example<{ response: object }>("r01-create-upload").response;
  const complete = example<{ response: object }>(
    "r03-complete-upload",
  ).response;
  const fetch = vi.fn(async (url: string, init: RequestInit) => {
    if (url.endsWith("/graphql")) {
      return new Response(
        JSON.stringify({
          data: String(init.body).includes("registerDevice")
            ? { registerDevice: { id: "dev-1" } }
            : { devices: [] },
        }),
      );
    }
    if (init.method === "PUT") return new Response(null, { status: 200 });
    return new Response(
      JSON.stringify(url.endsWith("/complete") ? complete : create),
      { status: 201 },
    );
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

beforeEach(() => {
  getUserMedia
    .mockReset()
    .mockResolvedValue({ getTracks: () => [{ stop: () => {} }] });
  Blob.prototype.arrayBuffer ??= async function (this: Blob) {
    return new ArrayBuffer(this.size);
  };
  vi.stubGlobal("crypto", {
    randomUUID: () => "id",
    subtle: { digest: async () => new ArrayBuffer(32) },
  });
  vi.stubGlobal("MediaRecorder", FakeRecorder);
  vi.stubGlobal("navigator", { mediaDevices: { getUserMedia } });
  setupGateway();
});

describe("DeviceRoute", () => {
  it("starts, stops and lists the uploaded chunk", async () => {
    renderPage(<DeviceRoute />);
    expect(screen.getByText(/No chunks yet/)).toBeTruthy();
    expect(screen.getByRole("status").textContent).toBe("Idle");
    await click(/Start Recording/);
    expect(screen.getByRole("status").textContent).toBe("Recording");
    await click(/Stop/);
    expect(await screen.findByText("Stored")).toBeTruthy();
    expect(screen.getByText("#0")).toBeTruthy();
    expect(
      screen.getByRole("button", { name: /Start Recording/ }),
    ).toBeTruthy();
  });
  it("closing the shop stops the recording and blocks a new one", async () => {
    renderPage(<DeviceRoute />);
    await click(/Start Recording/);
    await act(async () => void fireEvent.click(screen.getByRole("checkbox")));
    await waitFor(() =>
      expect(screen.getByRole("status").textContent).not.toBe("Recording"),
    );
    expect(screen.getByRole("heading", { name: "Shop Closed" })).toBeTruthy();
    await click(/Start Recording/);
    expect(screen.getByText("Shop is closed")).toBeTruthy();
    expect(getUserMedia).toHaveBeenCalledTimes(1);
  });
  it("shows why recording failed", async () => {
    getUserMedia.mockRejectedValue(new Error("denied"));
    renderPage(<DeviceRoute />);
    await click(/Start Recording/);
    expect(screen.getByText(/Mic permission denied/)).toBeTruthy();
  });
  it("files a chunk under the shop's own day: startedAt carries its offset", async () => {
    const fetch = setupGateway();
    renderPage(<DeviceRoute />);
    await click(/Start Recording/);
    await click(/Stop/);
    await screen.findByText("Stored");
    const init = fetch.mock.calls.find(([url]) =>
      url.endsWith("/v1/uploads"),
    )?.[1];
    // TEST_SHOP is in Asia/Kolkata.
    expect(JSON.parse(String(init?.body)).startedAt).toMatch(/\+05:30$/);
  });
  it("the waveform moves only while recording (§6.3)", async () => {
    renderPage(<DeviceRoute />);
    const wave = () => document.querySelector("[data-active]");
    expect(wave()).toBeNull();
    await click(/Start Recording/);
    expect(wave()).not.toBeNull();
    await click(/Stop/);
    expect(wave()).toBeNull();
  });
});
