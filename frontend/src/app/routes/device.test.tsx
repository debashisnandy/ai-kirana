import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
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
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response("{}", { status: 201 })),
  );
});

describe("DeviceRoute", () => {
  it("starts, stops and lists the uploaded chunk", async () => {
    renderPage(<DeviceRoute />);
    expect(screen.getByText(/No chunks yet/)).toBeTruthy();
    expect(screen.getByText("○ Idle")).toBeTruthy();
    await click(/Start Recording/);
    expect(screen.getByText("● Recording")).toBeTruthy();
    await click(/Stop/);
    expect(await screen.findByText("uploaded")).toBeTruthy();
    expect(screen.getByText("#0")).toBeTruthy();
    expect(
      screen.getByRole("button", { name: /Start Recording/ }),
    ).toBeTruthy();
  });
  it("closing the shop stops the recording and blocks a new one", async () => {
    renderPage(<DeviceRoute />);
    await click(/Start Recording/);
    await act(async () => void fireEvent.click(screen.getByRole("checkbox")));
    await waitFor(() => expect(screen.queryByText("● Recording")).toBeNull());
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
});
