import { API_BASE_URL as BASE } from "./api-config";
import { OPS } from "../graphql/operations";
export { OPS };
export const getToken = () => localStorage.getItem("vbk_token");
export const setToken = (t: string) => localStorage.setItem("vbk_token", t);
export const clearToken = () => localStorage.removeItem("vbk_token");

/** Error surfaced to the UI. Never swallowed, never replaced with fake success (QA P1-5). */
export class ApiError extends Error {
  code: string;
  status?: number;
  constructor(message: string, code = "INTERNAL", status?: number) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.status = status;
  }
}

function serverMessage(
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

/** GraphQL call. Throws ApiError on HTTP, GraphQL, or network failure — callers must handle it visibly. */
export async function gql<T>(
  query: string,
  variables: Record<string, unknown> = {},
  token: string | null = getToken(),
): Promise<T> {
  let r: Response;
  try {
    r = await fetch(`${BASE}/graphql`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      body: JSON.stringify({ query, variables }),
    });
  } catch {
    throw new ApiError(
      `Cannot reach server at ${BASE} — is the backend running?`,
      "NETWORK",
    );
  }
  const j: unknown = await r.json().catch(() => null);
  if (!r.ok) {
    const e = serverMessage(j, `Request failed (HTTP ${r.status})`);
    throw new ApiError(e.message, e.code, r.status);
  }
  const errs = (j as { errors?: unknown[] } | null)?.errors;
  if (Array.isArray(errs) && errs.length) {
    const e = serverMessage(j, "Request failed");
    throw new ApiError(e.message, e.code, r.status);
  }
  return (j as { data: T }).data;
}
export async function sha256Hex(blob: Blob): Promise<string> {
  const buf = await blob.arrayBuffer();
  const h = await crypto.subtle.digest("SHA-256", buf);
  return [...new Uint8Array(h)]
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("");
}
export type UploadStep = "create" | "put" | "complete";

interface UploadIntent {
  uploadId: string;
  url: string;
  method: "PUT";
  headers: Record<string, string>;
  chunkId?: string;
  duplicate?: boolean;
}

/** Retry transient failures of the same PUT or completion. The gateway owns deduplication. */
async function uploadRequest(
  url: string,
  init: RequestInit,
  attempts = 1,
  gateway = true,
) {
  for (let attempt = 1; ; attempt++) {
    let response: Response;
    try {
      response = await fetch(url, init);
    } catch {
      if (attempt < attempts) continue;
      throw new ApiError(
        "Upload connection failed — chunk was NOT stored",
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
    if (!response.ok) {
      const e = serverMessage(
        gateway ? await response.json().catch(() => null) : null,
        `Upload failed (HTTP ${response.status})`,
      );
      throw new ApiError(e.message, e.code, response.status);
    }
    return response;
  }
}

/** Send the audio to storage using only the signed headers. A chunk is stored after the gateway acknowledges it. */
export async function uploadChunk(
  blob: Blob,
  meta: {
    deviceId: string;
    shopId: string;
    chunkSeq: number;
    clientChunkId?: string;
    startedAt: string;
    durationSec: number;
  },
  token: string | null = getToken(),
  onStep?: (step: UploadStep) => void,
): Promise<{
  ok: boolean;
  duplicate?: boolean;
  chunkId?: string;
  error?: string;
  code?: string;
}> {
  let checksum: string;
  try {
    checksum = await sha256Hex(blob);
  } catch {
    return {
      ok: false,
      error: "Could not checksum chunk in this browser",
      code: "CHECKSUM",
    };
  }

  const auth = token ? { Authorization: `Bearer ${token}` } : undefined;
  const codec = blob.type.split(";")[0]?.trim() || "audio/webm";
  try {
    onStep?.("create");
    const create = await uploadRequest(`${BASE}/v1/uploads`, {
      method: "POST",
      headers: { ...auth, "Content-Type": "application/json" },
      body: JSON.stringify({
        ...meta,
        clientChunkId:
          meta.clientChunkId ??
          `${meta.startedAt.replace(/[^A-Za-z0-9_-]/g, "")}-${meta.chunkSeq}`,
        codec,
        checksum,
        sampleRate: 48000,
        sizeBytes: blob.size,
      }),
    });
    const intent: Partial<UploadIntent> | null = await create
      .json()
      .catch(() => null);
    if (create.status === 200 && intent?.duplicate === true && intent.chunkId)
      return { ok: true, duplicate: true, chunkId: intent.chunkId };
    if (
      create.status !== 201 ||
      !intent?.uploadId ||
      !intent.url ||
      intent.method !== "PUT" ||
      !intent.headers
    )
      throw new ApiError("Invalid upload intent");

    onStep?.("put");
    const put = await uploadRequest(
      intent.url,
      {
        method: "PUT",
        body: blob,
        headers: intent.headers,
        credentials: "omit",
        redirect: "error",
      },
      3,
      false,
    );
    if (put.status !== 200)
      throw new ApiError("Storage did not acknowledge the upload");

    onStep?.("complete");
    const complete = await uploadRequest(
      `${BASE}/v1/uploads/${encodeURIComponent(intent.uploadId)}/complete`,
      {
        method: "POST",
        headers: auth,
      },
      3,
    );
    const ack = await complete.json().catch(() => null);
    if (complete.status !== 201 || ack?.status !== "RECEIVED" || !ack.chunkId)
      throw new ApiError("Gateway did not acknowledge the chunk");
    return { ok: true, duplicate: false, chunkId: ack.chunkId };
  } catch (error) {
    const e =
      error instanceof ApiError
        ? error
        : new ApiError("Could not upload chunk");
    return { ok: false, error: e.message, code: e.code };
  }
}
