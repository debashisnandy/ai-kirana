/**
 * Api tests (guide §9.2): auth headers, error-code parsing, honesty.
 * Must never: send auth to healthz/login or fake an upload ack.
 */
import { ApiError, createApiClient, serverMessage } from "./api";
import { OPS } from "./operations";
import { createTokenStore, MemoryStorage } from "./storage";

const BASE = "http://10.0.2.2:8080";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function makeClient(fetchFn: typeof fetch, token: string | null = "tok-1") {
  const storage = new MemoryStorage();
  const tokenStore = createTokenStore(storage);
  const paused: string[] = [];
  const client = createApiClient({
    baseUrl: BASE,
    tokenStore,
    fetchFn,
    onUnauthenticated: () => paused.push("paused"),
  });
  return { client, storage, tokenStore, paused, seed: tokenStore };
}

async function seeded(fetchFn: typeof fetch) {
  const ctx = makeClient(fetchFn);
  await ctx.tokenStore.setToken("tok-1");
  return ctx;
}

// Protects: auth header on gql/upload, absent on healthz/login (§7.1).
describe("auth header rules", () => {
  it("sends Bearer on gql, omits it on healthz and login", async () => {
    const seen: { url: string; auth: string | null }[] = [];
    const fetchFn = (async (url: string, init?: RequestInit) => {
      const headers = (init?.headers ?? {}) as Record<string, string>;
      seen.push({ url: String(url), auth: headers.Authorization ?? null });
      if (String(url).endsWith("/healthz"))
        return jsonResponse({ status: "ok", mock: false, gemini: "fake" });
      return jsonResponse({
        data: {
          login: {
            token: "tok-2",
            expiresAt: "x",
            shop: { id: "shop-1", name: "S", preferredLanguage: "en-IN" },
          },
        },
      });
    }) as typeof fetch;
    const { client } = await seeded(fetchFn);
    await client.healthz();
    await client.gql(OPS.dashboard, { shopId: "shop-1", date: "2026-12-04" });
    await client.login("owner@mondal.store", "demo1234");
    expect(seen[0]).toEqual({ url: `${BASE}/healthz`, auth: null });
    expect(seen[1]?.auth).toBe("Bearer tok-1");
    expect(seen[2]?.auth).toBeNull();
  });

  // Protects: login stores the returned token in SecureStore-backed store.
  it("stores the token on login and returns the shop", async () => {
    const fetchFn = (async () =>
      jsonResponse({
        data: {
          login: {
            token: "tok-9",
            expiresAt: "2026-12-11T16:18:23Z",
            shop: {
              id: "shop-1",
              name: "Mondal Store",
              preferredLanguage: "bn-IN",
            },
          },
        },
      })) as typeof fetch;
    const { client, tokenStore } = makeClient(fetchFn, null);
    const result = await client.login("owner@mondal.store", "demo1234");
    expect(result.shop.name).toBe("Mondal Store");
    await expect(tokenStore.getToken()).resolves.toBe("tok-9");
  });
});

// Protects: GraphQL/REST codes parsed; network errors name the base URL.
describe("error parsing", () => {
  it.each([
    [
      { errors: [{ message: "not found", extensions: { code: "NOT_FOUND" } }] },
      200,
      "not found",
      "NOT_FOUND",
    ],
    [
      { error: { message: "shop mismatch", code: "FORBIDDEN" } },
      403,
      "shop mismatch",
      "FORBIDDEN",
    ],
  ])("serverMessage parses %j", (body, status, message, code) => {
    void status;
    expect(serverMessage(body, "fallback")).toEqual({ message, code });
    expect(serverMessage(null, "fallback")).toEqual({
      message: "fallback",
      code: "INTERNAL",
    });
  });

  // Protects: gql throws ApiError with server code, never returns fake data.
  it("throws ApiError with server message+code on GraphQL errors", async () => {
    const fetchFn = (async () =>
      jsonResponse({
        errors: [{ message: "not found", extensions: { code: "NOT_FOUND" } }],
      })) as typeof fetch;
    const { client } = await seeded(fetchFn);
    await expect(
      client.gql(OPS.dues, { shopId: "shop-1" }),
    ).rejects.toMatchObject({
      message: "not found",
      code: "NOT_FOUND",
    });
    await expect(
      client.gql(OPS.dues, { shopId: "shop-1" }),
    ).rejects.toBeInstanceOf(ApiError);
  });

  // Protects: HTTP and network failures throw; network names the base URL.
  it("throws on HTTP errors and network failures", async () => {
    const httpFail = (async () =>
      new Response("x", { status: 500 })) as typeof fetch;
    const { client: c1 } = await seeded(httpFail);
    await expect(c1.gql(OPS.dues, { shopId: "shop-1" })).rejects.toBeInstanceOf(
      ApiError,
    );
    const down = (async () => {
      throw new Error("down");
    }) as typeof fetch;
    const { client: c2 } = await seeded(down);
    const err = await c2.gql(OPS.dues, { shopId: "shop-1" }).catch((e) => e);
    expect(err).toMatchObject({ code: "NETWORK" });
    expect((err as Error).message).toContain(BASE);
  });

  // Protects: UNAUTHENTICATED clears the token and fires the callback.
  it("clears token and notifies on UNAUTHENTICATED", async () => {
    const fetchFn = (async () =>
      jsonResponse({
        errors: [
          {
            message: "unauthenticated",
            extensions: { code: "UNAUTHENTICATED" },
          },
        ],
      })) as typeof fetch;
    const { client, tokenStore, paused } = await seeded(fetchFn);
    await expect(
      client.gql(OPS.dues, { shopId: "shop-1" }),
    ).rejects.toMatchObject({
      code: "UNAUTHENTICATED",
    });
    await expect(tokenStore.getToken()).resolves.toBeNull();
    expect(paused).toEqual(["paused"]);
  });

  // Protects: gql returns data on success.
  it("returns data on success", async () => {
    const fetchFn = (async () =>
      jsonResponse({
        data: { dashboard: { needsReviewCount: 2 } },
      })) as typeof fetch;
    const { client } = await seeded(fetchFn);
    await expect(
      client.gql(OPS.dashboard, { shopId: "shop-1", date: "2026-12-04" }),
    ).resolves.toEqual({ dashboard: { needsReviewCount: 2 } });
  });
});

// Protects: uploadChunk never throws and acks only 201 / 200 duplicate.
describe("uploadChunk honesty", () => {
  const meta = {
    deviceId: "mobile-1",
    shopId: "shop-1",
    chunkSeq: 1,
    startedAt: "2026-12-04T10:00:00+05:30",
    durationSec: 30,
    sampleRate: 48000,
    codec: "audio/webm",
    checksum: "abc",
    clientChunkId: "c-1",
  };
  const file = { bytes: new Uint8Array([1, 2, 3]), name: "chunk-1.webm" };

  it.each([
    [{ chunkId: "chunk-9", duplicate: false }, 201, true],
    [{ chunkId: "chunk-9", duplicate: true }, 200, true],
    [{ chunkId: "chunk-9", duplicate: false }, 200, false],
  ])("ack rule for body %j status %s → ok=%s", async (body, status, want) => {
    const fetchFn = (async () => jsonResponse(body, status)) as typeof fetch;
    const { client } = await seeded(fetchFn);
    const r = await client.uploadChunk(file, meta);
    expect(r.ok).toBe(want);
    expect(r.status).toBe(status);
  });

  // Protects: HTTP 500 returns ok:false with the server message.
  it("returns ok:false (never fake ok) on HTTP 500", async () => {
    const fetchFn = (async () =>
      jsonResponse(
        { error: { code: "INTERNAL", message: "store failed" } },
        500,
      )) as typeof fetch;
    const { client } = await seeded(fetchFn);
    await expect(client.uploadChunk(file, meta)).resolves.toEqual({
      ok: false,
      status: 500,
      error: "store failed",
      code: "INTERNAL",
    });
  });

  // Protects: network failure says the chunk was NOT stored.
  it("returns ok:false on network failure naming NOT stored", async () => {
    const down = (async () => {
      throw new Error("down");
    }) as typeof fetch;
    const { client } = await seeded(down);
    const r = await client.uploadChunk(file, meta);
    expect(r.ok).toBe(false);
    expect(r.error).toContain("NOT stored");
    expect(r.error).toContain(BASE);
  });

  // Protects: upload sends multipart fields + Bearer header.
  it("sends checksum/codec/seq fields with Bearer", async () => {
    let body: FormData | undefined;
    let auth: string | null = null;
    const fetchFn = (async (_url: string, init?: RequestInit) => {
      body = init?.body as FormData;
      auth =
        ((init?.headers ?? {}) as Record<string, string>).Authorization ?? null;
      return jsonResponse({ chunkId: "chunk-1", duplicate: false }, 201);
    }) as typeof fetch;
    const { client } = await seeded(fetchFn);
    await client.uploadChunk(file, meta);
    expect(auth).toBe("Bearer tok-1");
    expect(body?.get("checksum")).toBe("abc");
    expect(body?.get("codec")).toBe("audio/webm");
    expect(body?.get("chunkSeq")).toBe("1");
    expect(body?.get("clientChunkId")).toBe("c-1");
  });
});
