/**
 * Backend transport. Responsibility: the ApiClient interface and its
 * fetch implementation — healthz, login, GraphQL, chunk upload.
 * Must never: fake a success, swallow an error, send the auth header to
 * healthz/login, store a chunk as uploaded without a server ack, or read
 * env (base URL arrives via config, execution-plan §2.1).
 * Port of frontend/src/lib/api.ts (guide §7.1, contract §11).
 */
import { OPS } from "./operations";
import type { TokenStore } from "./storage";

export { OPS };

/** GET /healthz body (contract example 01). */
export interface HealthzResult {
  status: string;
  mock: boolean;
  gemini: string;
}

/** Session payload (contract AuthPayload, examples 14 and 15). */
export interface LoginResult {
  token: string;
  expiresAt: string;
  shop: {
    id: string;
    name: string;
    preferredLanguage: string;
    timezone?: string;
    ownerName?: string;
  };
}

/** signInWithGoogle reply (example 14): a session, or a request to register. */
export interface GoogleSignInResult {
  status: "SIGNED_IN" | "NEEDS_REGISTRATION";
  email: string;
  displayName: string | null;
  auth: LoginResult | null;
}

/** "Set up your shop" values (contract RegisterShopInput). */
export interface RegisterShopInput {
  shopName: string;
  ownerName: string;
  preferredLanguage: string;
  timezone: string;
}

/** Recorded bytes to send to the signed URL. Native and web file stores read the bytes before upload. */
export interface ChunkFile {
  /**
   * File reference used by earlier callers. A signed upload requires bytes.
   */
  uri?: string;
  /** Raw bytes of the chunk. */
  bytes?: Uint8Array;
  /** File name, e.g. chunk-3.webm. */
  name: string;
}

/** Signed upload metadata (v4 create-upload request). */
export interface ChunkMeta {
  deviceId: string;
  shopId: string;
  chunkSeq: number;
  /** RFC 3339 with shop offset (chunker isoWithOffset). */
  startedAt: string;
  durationSec: number;
  sampleRate: number;
  /** audio/webm | audio/wav (recorder platform table). */
  codec: string;
  /** Lowercase hex SHA-256 of the exact file bytes. */
  checksum: string;
  clientChunkId: string;
}

/**
 * Upload outcome. `ok` is true only on HTTP 201, or 200 with
 * duplicate:true — the only two acknowledgements (§7.4). `status` is the
 * HTTP status when a response arrived. uploadChunk never throws.
 */
export interface UploadResult {
  ok: boolean;
  status?: number;
  duplicate?: boolean;
  chunkId?: string;
  error?: string;
  code?: string;
}

/**
 * The data-layer transport (guide §7.1).
 * Contract: gql/sign-in throw ApiError on failure; uploadChunk never
 * throws; healthz and the account mutations send no Authorization header; every other call
 * sends `Bearer <token>` when a token exists. UNAUTHENTICATED anywhere
 * clears the token, fires onUnauthenticated, and keeps the upload queue.
 */
export interface ApiClient {
  healthz(): Promise<HealthzResult>;
  /** Google ID token → session (stored) or NEEDS_REGISTRATION (nothing stored). */
  signInWithGoogle(idToken: string): Promise<GoogleSignInResult>;
  /** Exchanges an Identity Platform password sign-in ID token for an app session. */
  signInWithPassword(idToken: string): Promise<LoginResult>;
  /** Creates the shop for a new Google account; stores and returns its session. */
  registerShop(idToken: string, input: RegisterShopInput): Promise<LoginResult>;
  gql<T>(query: string, variables?: Record<string, unknown>): Promise<T>;
  uploadChunk(file: ChunkFile, meta: ChunkMeta): Promise<UploadResult>;
}

/** Error surfaced to the UI. Never swallowed, never fake success. */
export class ApiError extends Error {
  code: string;
  status?: number;

  /**
   * Contract: message is owner-displayable; code is the server code
   * (extensions.code / error.code) or NETWORK/INTERNAL; status is the
   * HTTP status when known.
   */
  constructor(message: string, code = "INTERNAL", status?: number) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.status = status;
  }
}

/**
 * Extract {message, code} from a GraphQL or REST error body.
 * Contract: GraphQL errors[0] wins, then REST error{}, else fallback
 * with code INTERNAL. Port of the web serverMessage.
 */
export function serverMessage(
  j: unknown,
  fallback: string,
): { message: string; code: string } {
  const o = j as {
    errors?: { message?: string; extensions?: { code?: string } }[];
    error?: { message?: string; code?: string };
  } | null;
  if (o?.errors?.[0]?.message)
    return {
      message: o.errors[0].message,
      code: o.errors[0].extensions?.code || "INTERNAL",
    };
  if (o?.error?.message)
    return { message: o.error.message, code: o.error.code || "INTERNAL" };
  return { message: fallback, code: "INTERNAL" };
}

type FetchFn = typeof fetch;

/** Dependencies for createApiClient (all injected; no globals read). */
export interface ApiClientDeps {
  baseUrl: string;
  tokenStore: TokenStore;
  fetchFn?: FetchFn;
  /** Fired after the token is cleared on UNAUTHENTICATED (go to Login). */
  onUnauthenticated?: () => void;
  /** Maps the install id in persisted queue entries to an active gateway device. */
  resolveUploadDevice?: (
    meta: ChunkMeta,
    gql: ApiClient["gql"],
  ) => Promise<string>;
}

/**
 * Build the fetch ApiClient.
 * Side effects: a sign-in stores the token; UNAUTHENTICATED clears it.
 * Errors: gql/sign-in/healthz throw ApiError (NETWORK names the base URL);
 * uploadChunk returns {ok:false} instead of throwing.
 */
export function createApiClient(deps: ApiClientDeps): ApiClient {
  const base = deps.baseUrl.replace(/\/$/, "");
  const doFetch: FetchFn = deps.fetchFn ?? ((...a) => fetch(...a));

  async function handleUnauthenticated(): Promise<void> {
    await deps.tokenStore.clearToken().catch(() => undefined);
    deps.onUnauthenticated?.();
  }

  async function gql<T>(
    query: string,
    variables: Record<string, unknown> = {},
    withAuth = true,
    capturedToken?: string | null,
  ): Promise<T> {
    const token = withAuth
      ? capturedToken === undefined
        ? await deps.tokenStore.getToken()
        : capturedToken
      : null;
    let r: Response;
    try {
      r = await doFetch(`${base}/graphql`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
        body: JSON.stringify({ query, variables }),
      });
    } catch {
      throw new ApiError(
        `Cannot reach server at ${base} — is the backend running?`,
        "NETWORK",
      );
    }
    const j: unknown = await r.json().catch(() => null);
    if (!r.ok) {
      const e = serverMessage(j, `Request failed (HTTP ${r.status})`);
      if (e.code === "UNAUTHENTICATED" || r.status === 401)
        await handleUnauthenticated();
      throw new ApiError(e.message, e.code, r.status);
    }
    const errs = (j as { errors?: unknown[] } | null)?.errors;
    if (Array.isArray(errs) && errs.length) {
      const e = serverMessage(j, "Request failed");
      if (e.code === "UNAUTHENTICATED") await handleUnauthenticated();
      throw new ApiError(e.message, e.code, r.status);
    }
    return (j as { data: T }).data;
  }

  // Read JSON errors only from the gateway. Storage responses can contain signed request details.
  async function request(
    url: string,
    init: RequestInit,
    attempts = 1,
    gateway = true,
  ) {
    for (let attempt = 1; ; attempt++) {
      let response: Response;
      try {
        response = await doFetch(url, init);
      } catch (error) {
        if (attempt < attempts) continue;
        const cause =
          gateway && error instanceof Error ? ` (${error.message})` : "";
        const destination = gateway ? base : "audio storage";
        throw new ApiError(
          `Cannot reach ${destination}${cause} — chunk was NOT stored`,
          "NETWORK",
        );
      }
      if (
        (response.status >= 500 ||
          response.status === 408 ||
          response.status === 429) &&
        attempt < attempts
      )
        continue;
      if (response.ok) return response;
      const fallback = `Upload failed (HTTP ${response.status})`;
      const e = serverMessage(
        gateway ? await response.json().catch(() => null) : null,
        fallback,
      );
      if (gateway && (e.code === "UNAUTHENTICATED" || response.status === 401))
        await handleUnauthenticated();
      // Storage authorization errors may be expired URLs. Let the queue request a fresh intent.
      throw new ApiError(
        e.message,
        e.code,
        gateway ? response.status : undefined,
      );
    }
  }

  return {
    /** Liveness; no auth header. Throws ApiError on failure. */
    async healthz(): Promise<HealthzResult> {
      let r: Response;
      try {
        r = await doFetch(`${base}/healthz`);
      } catch {
        throw new ApiError(
          `Cannot reach server at ${base} — is the backend running?`,
          "NETWORK",
        );
      }
      const j: unknown = await r.json().catch(() => null);
      if (!r.ok) {
        const e = serverMessage(j, `Request failed (HTTP ${r.status})`);
        throw new ApiError(e.message, e.code, r.status);
      }
      return j as HealthzResult;
    },

    /** Google sign-in; no auth header. Stores the token when SIGNED_IN. */
    async signInWithGoogle(idToken: string): Promise<GoogleSignInResult> {
      const data = await gql<{ signInWithGoogle: GoogleSignInResult | null }>(
        OPS.signInWithGoogle,
        { idToken },
        false,
      );
      const r = data?.signInWithGoogle;
      if (r?.status === "NEEDS_REGISTRATION") return { ...r, auth: null };
      if (r?.status !== "SIGNED_IN" || !r.auth?.token)
        throw new ApiError("Server returned no token", "UNAUTHENTICATED");
      await deps.tokenStore.setToken(r.auth.token);
      return r;
    },

    async signInWithPassword(idToken: string): Promise<LoginResult> {
      const data = await gql<{ signInWithPassword: LoginResult | null }>(
        OPS.signInWithPassword,
        { idToken },
        false,
      );
      const session = data?.signInWithPassword;
      if (!session?.token || !session.shop?.id)
        throw new ApiError("Server returned no session", "UNAUTHENTICATED");
      await deps.tokenStore.setToken(session.token);
      return session;
    },

    /** registerShop; no auth header. Stores the new shop's token. */
    async registerShop(
      idToken: string,
      input: RegisterShopInput,
    ): Promise<LoginResult> {
      const data = await gql<{ registerShop: LoginResult | null }>(
        OPS.registerShop,
        { idToken, input },
        false,
      );
      if (!data?.registerShop?.token)
        throw new ApiError("Server returned no token", "UNAUTHENTICATED");
      await deps.tokenStore.setToken(data.registerShop.token);
      return data.registerShop;
    },

    gql,

    /** Send bytes to storage and acknowledge them through the gateway before returning success. */
    async uploadChunk(file: ChunkFile, meta: ChunkMeta): Promise<UploadResult> {
      const token = await deps.tokenStore.getToken().catch(() => null);
      const auth = token ? { Authorization: `Bearer ${token}` } : undefined;
      const bytes = file.bytes;
      if (!bytes?.length)
        return {
          ok: false,
          code: "BAD_AUDIO",
          error: "Chunk has no audio bytes",
        };
      try {
        const deviceId = deps.resolveUploadDevice
          ? await deps.resolveUploadDevice(meta, (query, variables) =>
              gql(query, variables, true, token),
            )
          : meta.deviceId;
        const create = await request(`${base}/v1/uploads`, {
          method: "POST",
          headers: { ...auth, "Content-Type": "application/json" },
          body: JSON.stringify({
            ...meta,
            deviceId,
            sizeBytes: bytes.byteLength,
          }),
        });
        const intent = await create.json().catch(() => null);
        if (
          create.status === 200 &&
          intent?.duplicate === true &&
          intent.chunkId
        )
          return {
            ok: true,
            status: 200,
            duplicate: true,
            chunkId: intent.chunkId,
          };
        if (
          create.status !== 201 ||
          !intent?.uploadId ||
          !intent.url ||
          intent.method !== "PUT" ||
          !intent.headers
        )
          throw new ApiError(
            "Invalid upload intent",
            "INTERNAL",
            create.status,
          );

        const put = await request(
          intent.url,
          {
            method: "PUT",
            body: new Uint8Array(bytes),
            headers: intent.headers,
            credentials: "omit",
            redirect: "error",
          },
          3,
          false,
        );
        if (put.status !== 200)
          throw new ApiError(
            "Storage did not acknowledge the upload",
            "INTERNAL",
            put.status,
          );
        const complete = await request(
          `${base}/v1/uploads/${encodeURIComponent(intent.uploadId)}/complete`,
          {
            method: "POST",
            headers: auth,
          },
          3,
        );
        const ack = await complete.json().catch(() => null);
        if (
          complete.status !== 201 ||
          ack?.status !== "RECEIVED" ||
          !ack.chunkId
        )
          throw new ApiError(
            "Gateway did not acknowledge the chunk",
            "INTERNAL",
            complete.status,
          );
        return {
          ok: true,
          status: 201,
          duplicate: false,
          chunkId: ack.chunkId,
        };
      } catch (error) {
        const e =
          error instanceof ApiError
            ? error
            : new ApiError("Could not upload chunk");
        return { ok: false, status: e.status, error: e.message, code: e.code };
      }
    },
  };
}
