import { example } from "./v4-example.test-helper";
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

function makeClient(
  fetchFn: typeof fetch,
  token: string | null = "tok-1",
  extra: Partial<Parameters<typeof createApiClient>[0]> = {},
) {
  const storage = new MemoryStorage();
  const tokenStore = createTokenStore(storage);
  const paused: string[] = [];
  const client = createApiClient({
    baseUrl: BASE,
    tokenStore,
    fetchFn,
    onUnauthenticated: () => paused.push("paused"),
    ...extra,
  });
  return { client, storage, tokenStore, paused, seed: tokenStore };
}

async function seeded(
  fetchFn: typeof fetch,
  extra: Partial<Parameters<typeof createApiClient>[0]> = {},
) {
  const ctx = makeClient(fetchFn, "tok-1", extra);
  await ctx.tokenStore.setToken("tok-1");
  return ctx;
}

// Protects: auth header on gql/upload, absent on healthz and sign-in (§7.1).
describe("auth header rules", () => {
  it("sends Bearer on authenticated gql and omits it on public operations", async () => {
    const seen: { url: string; auth: string | null }[] = [];
    const fetchFn = (async (url: string, init?: RequestInit) => {
      const headers = (init?.headers ?? {}) as Record<string, string>;
      seen.push({ url: String(url), auth: headers.Authorization ?? null });
      if (String(url).endsWith("/healthz"))
        return jsonResponse({ status: "ok", mock: false, gemini: "fake" });
      const auth = {
        token: "tok-2",
        expiresAt: "x",
        shop: { id: "shop-1", name: "S", preferredLanguage: "en-IN" },
      };
      return jsonResponse({
        data: {
          signInWithGoogle: {
            status: "SIGNED_IN",
            email: "a@b.c",
            displayName: null,
            auth,
          },
          registerShop: auth,
          signInWithPassword: auth,
        },
      });
    }) as typeof fetch;
    const { client } = await seeded(fetchFn);
    await client.healthz();
    await client.gql(OPS.dashboard, { shopId: "shop-1", date: "2026-12-04" });
    await client.signInWithGoogle("google-id-token");
    await client.registerShop("google-id-token", {
      shopName: "S",
      ownerName: "O",
      preferredLanguage: "en-IN",
      timezone: "Asia/Kolkata",
    });
    await client.signInWithPassword("password-id-token");
    expect(seen[0]).toEqual({ url: `${BASE}/healthz`, auth: null });
    expect(seen[1]?.auth).toBe("Bearer tok-1");
    expect(seen[2]?.auth).toBeNull();
    expect(seen[3]?.auth).toBeNull();
    expect(seen[4]?.auth).toBeNull();
  });

  it("stores the app token returned by a password ID token exchange", async () => {
    const session = {
      token: "app-token",
      expiresAt: "x",
      shop: { id: "shop-1", name: "S", preferredLanguage: "en-IN" },
    };
    const fetchFn = jest.fn(async (_url: string, _init?: RequestInit) =>
      jsonResponse({ data: { signInWithPassword: session } }),
    );
    const { client, tokenStore } = makeClient(fetchFn as typeof fetch, null);
    await expect(
      client.signInWithPassword("password-id-token"),
    ).resolves.toEqual(session);
    expect(JSON.parse(String(fetchFn.mock.calls[0]?.[1]?.body))).toEqual({
      query: OPS.signInWithPassword,
      variables: { idToken: "password-id-token" },
    });
    await expect(tokenStore.getToken()).resolves.toBe("app-token");
  });

  // Protects: a Google sign-in stores the returned token in the SecureStore-backed store.
  it("stores the token on SIGNED_IN and returns the shop", async () => {
    const bodies: unknown[] = [];
    const fetchFn = (async (_url: string, init?: RequestInit) => {
      bodies.push(JSON.parse(String(init?.body)));
      return jsonResponse({
        data: {
          signInWithGoogle: {
            status: "SIGNED_IN",
            email: "rina@example.test",
            displayName: "Rina",
            auth: {
              token: "tok-9",
              expiresAt: "2026-12-11T16:18:23Z",
              shop: {
                id: "shop-9",
                name: "Rina Store",
                preferredLanguage: "bn-IN",
              },
            },
          },
        },
      });
    }) as typeof fetch;
    const { client, tokenStore } = makeClient(fetchFn, null);
    const result = await client.signInWithGoogle("google-id-token");
    expect(result.auth?.shop.name).toBe("Rina Store");
    await expect(tokenStore.getToken()).resolves.toBe("tok-9");
    expect(bodies[0]).toEqual({
      query: OPS.signInWithGoogle,
      variables: { idToken: "google-id-token" },
    });
  });

  // Protects: NEEDS_REGISTRATION stores nothing (v3 §3.3: sign-in creates nothing).
  it("stores nothing for NEEDS_REGISTRATION", async () => {
    const fetchFn = (async () =>
      jsonResponse({
        data: {
          signInWithGoogle: {
            status: "NEEDS_REGISTRATION",
            email: "new@example.test",
            displayName: "New",
            auth: null,
          },
        },
      })) as typeof fetch;
    const { client, tokenStore } = makeClient(fetchFn, null);
    const result = await client.signInWithGoogle("google-id-token");
    expect(result).toMatchObject({ status: "NEEDS_REGISTRATION", auth: null });
    await expect(tokenStore.getToken()).resolves.toBeNull();
  });

  // Protects: a reply without a token is refused, never a half session.
  it.each([
    [{ signInWithGoogle: null }],
    [
      {
        signInWithGoogle: {
          status: "SIGNED_IN",
          email: "",
          displayName: null,
          auth: null,
        },
      },
    ],
  ])("refuses a sign-in reply without a token %j", async (data) => {
    const fetchFn = (async () => jsonResponse({ data })) as typeof fetch;
    const { client, tokenStore } = makeClient(fetchFn, null);
    await expect(client.signInWithGoogle("t")).rejects.toMatchObject({
      code: "UNAUTHENTICATED",
    });
    await expect(tokenStore.getToken()).resolves.toBeNull();
  });

  // Protects: registerShop sends the input as typed and stores the new shop's token.
  it("registerShop sends idToken + input and stores the token", async () => {
    const bodies: unknown[] = [];
    const fetchFn = (async (_url: string, init?: RequestInit) => {
      bodies.push(JSON.parse(String(init?.body)));
      return jsonResponse({
        data: {
          registerShop: {
            token: "tok-new",
            expiresAt: "x",
            shop: {
              id: "shop-abc",
              name: "Das Store",
              preferredLanguage: "bn-IN",
            },
          },
        },
      });
    }) as typeof fetch;
    const { client, tokenStore } = makeClient(fetchFn, null);
    const input = {
      shopName: "Das Store",
      ownerName: "Asha Das",
      preferredLanguage: "bn-IN",
      timezone: "Asia/Kolkata",
    };
    const r = await client.registerShop("google-id-token", input);
    expect(r.shop.id).toBe("shop-abc");
    expect(bodies[0]).toEqual({
      query: OPS.registerShop,
      variables: { idToken: "google-id-token", input },
    });
    await expect(tokenStore.getToken()).resolves.toBe("tok-new");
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

  const rest = (name: string) =>
    example<{ response: object; status: number }>(name);
  const response = ({ response, status }: ReturnType<typeof rest>) =>
    jsonResponse(response, status);
  const created = rest("r01-create-upload");
  const complete = rest("r03-complete-upload");
  it.each([
    [rest("r02-create-upload-duplicate"), true],
    [
      { response: { chunkId: "ch-0001", duplicate: false }, status: 200 },
      false,
    ],
    [
      { response: { chunkId: "ch-0001", status: "RECEIVED" }, status: 201 },
      false,
    ],
  ])("create %j can only acknowledge a duplicate", async (reply, want) => {
    const fetchFn = jest.fn().mockResolvedValueOnce(response(reply));
    const { client } = await seeded(fetchFn);
    expect(await client.uploadChunk(file, meta)).toMatchObject({
      ok: want,
      status: reply.status,
    });
    expect(fetchFn).toHaveBeenCalledTimes(1);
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

  it("sends JSON metadata and raw native-compatible PUT bytes, then authenticates completion", async () => {
    const fetchFn = jest
      .fn()
      .mockResolvedValueOnce(response(created))
      .mockResolvedValueOnce(new Response(null, { status: 200 }))
      .mockResolvedValueOnce(response(complete));
    const { client } = await seeded(fetchFn);
    const result = await client.uploadChunk(file, meta);
    const create = fetchFn.mock.calls[0][1] as RequestInit;
    expect(create.headers).toHaveProperty("Authorization", "Bearer tok-1");
    expect(JSON.parse(String(create.body))).toEqual({ ...meta, sizeBytes: 3 });
    const put = fetchFn.mock.calls[1][1] as RequestInit;
    expect(put.method).toBe("PUT");
    expect(put.body).toEqual(file.bytes);
    expect(put.body).not.toBeInstanceOf(Blob);
    expect(put.headers).not.toHaveProperty("Authorization");
    expect(fetchFn.mock.calls[2][1].headers).toHaveProperty(
      "Authorization",
      "Bearer tok-1",
    );
    expect(result).toEqual({
      ok: true,
      status: 201,
      duplicate: false,
      chunkId: "ch-0001",
    });
  });

  it("retries a lost PUT and returns failure for a bad completion", async () => {
    const fetchFn = jest
      .fn()
      .mockResolvedValueOnce(response(created))
      .mockRejectedValueOnce(new Error("offline"))
      .mockResolvedValueOnce(new Response(null, { status: 200 }))
      .mockResolvedValueOnce(response(rest("r04-complete-checksum-mismatch")));
    const { client } = await seeded(fetchFn);
    expect(await client.uploadChunk(file, meta)).toMatchObject({
      ok: false,
      status: 409,
      code: "CHECKSUM_MISMATCH",
    });
    expect(fetchFn.mock.calls[1]).toEqual(fetchFn.mock.calls[2]);
  });

  // Protects: the network error keeps its cause so a field failure is
  // diagnosable (it hid "Unsupported FormDataPart implementation").
  it("network failure text includes the underlying cause", async () => {
    const down = (async () => {
      throw new Error("Unsupported FormDataPart implementation");
    }) as typeof fetch;
    const { client } = await seeded(down);
    const r = await client.uploadChunk(file, meta);
    expect(r.error).toContain("Unsupported FormDataPart implementation");
    expect(r.code).toBe("NETWORK");
  });
});
