import { describe, expect, it, vi, beforeEach } from "vitest";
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
  it("returns ok:true only on a real 201", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({ chunkId: "chunk-9", duplicate: false }),
            { status: 201 },
          ),
      ),
    );
    await expect(uploadChunk(blob, meta)).resolves.toEqual({
      ok: true,
      duplicate: false,
      chunkId: "chunk-9",
    });
  });
});
