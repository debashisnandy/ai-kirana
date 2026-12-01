import { OPS } from "../graphql/operations";
export { OPS };
const BASE = import.meta.env.VITE_API_BASE_URL || "http://localhost:8080";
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
): Promise<T> {
  let r: Response;
  try {
    r = await fetch(`${BASE}/graphql`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        ...(getToken() ? { Authorization: `Bearer ${getToken()}` } : {}),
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
export async function uploadChunk(
  blob: Blob,
  meta: {
    deviceId: string;
    shopId: string;
    chunkSeq: number;
    startedAt: string;
    durationSec: number;
  },
  token: string | null = getToken(),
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
  const fd = new FormData();
  fd.append("file", blob, `chunk-${meta.chunkSeq}.webm`);
  fd.append("deviceId", meta.deviceId);
  fd.append("shopId", meta.shopId);
  fd.append("chunkSeq", String(meta.chunkSeq));
  fd.append("startedAt", meta.startedAt);
  fd.append("durationSec", String(meta.durationSec));
  fd.append("sampleRate", "48000");
  fd.append("codec", blob.type || "audio/webm");
  fd.append("checksum", checksum);
  let r: Response;
  try {
    r = await fetch(`${BASE}/api/upload/chunk`, {
      method: "POST",
      headers: {
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      body: fd,
    });
  } catch {
    return {
      ok: false,
      error: `Cannot reach server at ${BASE} — chunk was NOT stored`,
      code: "NETWORK",
    };
  }
  const j: unknown = await r.json().catch(() => null);
  if (r.ok) {
    const o = j as { duplicate?: boolean; chunkId?: string } | null;
    return { ok: true, duplicate: !!o?.duplicate, chunkId: o?.chunkId };
  }
  const e = serverMessage(
    j,
    `Upload failed (HTTP ${r.status}) — chunk was NOT stored`,
  );
  return { ok: false, error: e.message, code: e.code };
}
