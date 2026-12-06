import { describe, expect, it, vi, beforeEach } from "vitest";
import { example } from "@/testing/v4-example";
import { ApiError, gql, uploadChunk } from "./api";

vi.stubGlobal("localStorage", {
  getItem: () => "tok",
  setItem: () => {},
  removeItem: () => {},
});
const meta = {
  deviceId: "device-1",
  shopId: "shop-1",
  chunkSeq: 1,
  startedAt: "2026-11-30T09:00:00Z",
  durationSec: 45,
};
const blob = new Blob(["abc"], { type: "audio/webm" });

describe("gql error surfacing (QA P1-5)", () => {
  beforeEach(() => vi.restoreAllMocks());
  it("throws ApiError with server message+code on GraphQL errors (never returns null)", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              errors: [
                { message: "not found", extensions: { code: "NOT_FOUND" } },
              ],
            }),
            { status: 200, headers: { "Content-Type": "application/json" } },
          ),
      ),
    );
    await expect(gql("query X{a}")).rejects.toMatchObject({
      message: "not found",
      code: "NOT_FOUND",
    });
    await expect(gql("query X{a}")).rejects.toBeInstanceOf(ApiError);
  });
  it("throws on HTTP errors and network failures", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("x", { status: 500 })),
    );
    await expect(gql("query X{a}")).rejects.toBeInstanceOf(ApiError);
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new Error("down");
      }),
    );
    await expect(gql("query X{a}")).rejects.toMatchObject({ code: "NETWORK" });
  });
  it("returns data on success", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(JSON.stringify({ data: { ok: 1 } }), { status: 200 }),
      ),
    );
    await expect(gql("query X{a}")).resolves.toEqual({ ok: 1 });
  });
});

describe("uploadChunk honesty (QA P1-5/P0-3)", () => {
  beforeEach(() => vi.restoreAllMocks());
  it("returns ok:false (never fake ok:true/mock) on HTTP 500", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              error: { code: "INTERNAL", message: "store failed" },
            }),
            { status: 500, headers: { "Content-Type": "application/json" } },
          ),
      ),
    );
    await expect(uploadChunk(blob, meta)).resolves.toEqual({
      ok: false,
      error: "store failed",
      code: "INTERNAL",
    });
  });
  it("returns ok:false on network failure", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new Error("down");
      }),
    );
    const r = await uploadChunk(blob, meta);
    expect(r.ok).toBe(false);
    expect(r.error).toContain("NOT stored");
  });
  const rest = (name: string) =>
    example<{ response: object; status: number }>(name);
  const response = ({ response, status }: ReturnType<typeof rest>) =>
    new Response(JSON.stringify(response), { status });
  const created = rest("r01-create-upload");
  const complete = rest("r03-complete-upload");

  it("returns success only after create, PUT, and a valid complete acknowledgement", async () => {
    const fetch = vi
      .fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(response(created))
      .mockResolvedValueOnce(new Response(null, { status: 200 }))
      .mockResolvedValueOnce(response(complete));
    vi.stubGlobal("fetch", fetch);
    const step = vi.fn();
    await expect(uploadChunk(blob, meta, "tok", step)).resolves.toEqual({
      ok: true,
      duplicate: false,
      chunkId: "ch-0001",
    });
    expect(step.mock.calls.flat()).toEqual(["create", "put", "complete"]);
    expect(JSON.parse(String(fetch.mock.calls[0][1]?.body))).toMatchObject({
      shopId: meta.shopId,
      deviceId: meta.deviceId,
      chunkSeq: 1,
      sizeBytes: blob.size,
      clientChunkId: expect.stringMatching(/^[A-Za-z0-9_-]{1,64}$/),
      codec: "audio/webm",
      checksum: expect.stringMatching(/^[a-f0-9]{64}$/),
    });
    expect(fetch.mock.calls[1][1]).toMatchObject({
      body: blob,
      method: "PUT",
      credentials: "omit",
      headers: {
        "Content-Type": "audio/mpeg",
        "x-goog-content-length-range": "680112,680112",
      },
    });
    expect(fetch.mock.calls[1][1]?.headers).not.toHaveProperty("Authorization");
    expect(fetch.mock.calls[2]).toEqual([
      expect.stringMatching(/\/v1\/uploads\/upl-0001\/complete$/),
      expect.objectContaining({
        headers: { Authorization: "Bearer tok" },
        method: "POST",
      }),
    ]);
  });

  it("short-circuits on a gateway-confirmed duplicate", async () => {
    const fetch = vi
      .fn()
      .mockResolvedValueOnce(response(rest("r02-create-upload-duplicate")));
    vi.stubGlobal("fetch", fetch);
    await expect(uploadChunk(blob, meta)).resolves.toMatchObject({
      ok: true,
      duplicate: true,
    });
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it("does not complete a rejected PUT or leak storage response details", async () => {
    const fetch = vi
      .fn()
      .mockResolvedValueOnce(response(created))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ error: { message: "signed details" } }), {
          status: 403,
        }),
      );
    vi.stubGlobal("fetch", fetch);
    await expect(uploadChunk(blob, meta)).resolves.toMatchObject({
      ok: false,
      error: "Upload failed (HTTP 403)",
    });
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it("retries transient PUT and complete errors on their original URLs", async () => {
    const fetch = vi
      .fn()
      .mockResolvedValueOnce(response(created))
      .mockRejectedValueOnce(new Error("offline"))
      .mockResolvedValueOnce(new Response(null, { status: 200 }))
      .mockResolvedValueOnce(new Response(null, { status: 503 }))
      .mockResolvedValueOnce(response(complete));
    vi.stubGlobal("fetch", fetch);
    await expect(uploadChunk(blob, meta)).resolves.toMatchObject({
      ok: true,
      chunkId: "ch-0001",
    });
    expect(fetch.mock.calls[1]).toEqual(fetch.mock.calls[2]);
    expect(fetch.mock.calls[3]).toEqual(fetch.mock.calls[4]);
  });

  it("returns the completion error and refuses a 201 with no acknowledgement", async () => {
    for (const reply of [
      response(rest("r04-complete-checksum-mismatch")),
      new Response("{}", { status: 201 }),
    ]) {
      const fetch = vi
        .fn()
        .mockResolvedValueOnce(response(created))
        .mockResolvedValueOnce(new Response(null, { status: 200 }))
        .mockResolvedValueOnce(reply);
      vi.stubGlobal("fetch", fetch);
      await expect(uploadChunk(blob, meta)).resolves.toMatchObject({
        ok: false,
      });
      expect(fetch).toHaveBeenCalledTimes(3);
    }
  });
});
