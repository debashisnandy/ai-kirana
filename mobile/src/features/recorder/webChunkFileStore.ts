/**
 * Web ChunkFileStore (guide §4 W2). Responsibility: keep finished web
 * recordings in IndexedDB under the file name the queue gives them,
 * read their exact bytes back, and delete them on queue request.
 * Must never: keep queued chunks only in memory or in a blob: URL
 * (both die with the page, losing un-uploaded audio), add an npm
 * dependency (R2 — the tiny IndexedDB wrapper below is inline
 * because no wrapper package is installed), or invent bytes for a
 * missing chunk. R2 note: writing the ~60-line IndexedDB open/put/
 * get/delete wrapper inline is the "tiny wrapper" the guide allows;
 * it is written here rather than installed, so no dependency is
 * added at all.
 * Tests inject an in-memory WebChunkDb and fetchBytes, so they never
 * touch IndexedDB or the network (R20, R23).
 */
import type { ChunkFileStore } from "../../lib/uploadQueue";

/** URI prefix for chunks persisted in IndexedDB. */
export const WEB_CHUNK_URI_PREFIX = "galla-chunk://";

/** IndexedDB database and object-store names for queued chunks. */
export const WEB_CHUNK_DB_NAME = "voice-book-keeper-chunks";
export const WEB_CHUNK_STORE_NAME = "chunks";

/**
 * Byte-store seam under WebChunkFileStore (IndexedDB in production,
 * an in-memory map in tests). Contract: put overwrites by name;
 * get returns undefined for a missing name; delete is idempotent.
 * Errors from the backing store propagate.
 */
export interface WebChunkDb {
  /** Store bytes under name. Side effect: one IndexedDB write. */
  put(name: string, bytes: Uint8Array): Promise<void>;
  /** Stored bytes for name, or undefined when missing. */
  get(name: string): Promise<Uint8Array | undefined>;
  /** Delete name when present; missing names are a no-op. */
  delete(name: string): Promise<void>;
}

/** True when uri names a chunk persisted by this store. */
export function isWebChunkUri(uri: string): boolean {
  return uri.startsWith(WEB_CHUNK_URI_PREFIX);
}

/** File name inside a web chunk URI, or null for foreign URIs. */
export function webChunkName(uri: string): string | null {
  if (!isWebChunkUri(uri)) return null;
  const name = decodeURIComponent(uri.slice(WEB_CHUNK_URI_PREFIX.length));
  return name.length > 0 ? name : null;
}

/** Permanent web URI for a queued file name. */
function uriForName(fileName: string): string {
  return `${WEB_CHUNK_URI_PREFIX}${encodeURIComponent(fileName)}`;
}

/** Reject names that are empty (they could not be keyed safely). */
function assertValidFileName(fileName: string): void {
  if (fileName.length === 0 || fileName === "." || fileName === "..") {
    throw new Error(`Invalid chunk file name: ${JSON.stringify(fileName)}`);
  }
}

/**
 * Minimal inline IndexedDB wrapper (R2: no new dependency). Opens
 * the database lazily on first use, so importing this module in Jest
 * or during server rendering never touches IndexedDB. Values are
 * stored as Uint8Array via structured clone, so bytes survive a
 * page reload exactly.
 */
/** Structural IndexedDB views: keeps this module free of DOM-lib assumptions. */
interface IdbRequestLike<T> {
  result: T;
  error: Error | null;
  onsuccess: (() => void) | null;
  onerror: (() => void) | null;
}
interface IdbStoreLike {
  put(value: unknown, key: string): IdbRequestLike<unknown>;
  get(key: string): IdbRequestLike<unknown>;
  delete(key: string): IdbRequestLike<unknown>;
}
interface IdbDatabaseLike {
  objectStoreNames: { contains(name: string): boolean };
  createObjectStore(name: string): void;
  transaction(
    name: string,
    mode: "readonly" | "readwrite",
  ): {
    error: Error | null;
    onerror: (() => void) | null;
    oncomplete: (() => void) | null;
    onabort: (() => void) | null;
    objectStore(name: string): IdbStoreLike;
  };
}
interface IdbOpenRequestLike extends IdbRequestLike<IdbDatabaseLike> {
  onupgradeneeded: (() => void) | null;
}

/** The page's IndexedDB factory, or undefined outside a browser. */
function indexedDbFactory():
  { open(name: string, version: number): IdbOpenRequestLike } | undefined {
  return (
    globalThis as unknown as {
      indexedDB?: {
        open(name: string, version: number): IdbOpenRequestLike;
      };
    }
  ).indexedDB;
}

export class IndexedDbChunkDb implements WebChunkDb {
  private dbPromise: Promise<IdbDatabaseLike> | null = null;

  private open(): Promise<IdbDatabaseLike> {
    this.dbPromise ??= new Promise<IdbDatabaseLike>((resolve, reject) => {
      const factory = indexedDbFactory();
      if (!factory) {
        reject(
          new Error("IndexedDB is not available, so chunks cannot persist"),
        );
        return;
      }
      const request = factory.open(WEB_CHUNK_DB_NAME, 1);
      request.onupgradeneeded = () => {
        if (!request.result.objectStoreNames.contains(WEB_CHUNK_STORE_NAME)) {
          request.result.createObjectStore(WEB_CHUNK_STORE_NAME);
        }
      };
      request.onsuccess = () => resolve(request.result);
      request.onerror = () =>
        reject(request.error ?? new Error("Failed to open IndexedDB"));
    }).catch((error: unknown) => {
      // A failed open must not poison later attempts after, say, the
      // user unblocks storage; surface the error to this caller.
      this.dbPromise = null;
      throw error;
    });
    return this.dbPromise;
  }

  private async run<T>(
    mode: "readonly" | "readwrite",
    operation: (store: IdbStoreLike) => IdbRequestLike<T>,
  ): Promise<T> {
    const db = await this.open();
    return new Promise<T>((resolve, reject) => {
      const transaction = db.transaction(WEB_CHUNK_STORE_NAME, mode);
      const request = operation(transaction.objectStore(WEB_CHUNK_STORE_NAME));
      // Resolve only when the transaction commits: a request can
      // succeed and its transaction still abort (quota, tab close), and
      // a chunk must never be reported queued unless it is on disk.
      transaction.oncomplete = () => resolve(request.result);
      request.onerror = () =>
        reject(request.error ?? new Error("IndexedDB operation failed"));
      transaction.onerror = () =>
        reject(transaction.error ?? new Error("IndexedDB transaction failed"));
      transaction.onabort = () =>
        reject(transaction.error ?? new Error("IndexedDB transaction aborted"));
    });
  }

  /** Store bytes under name. Side effect: one IndexedDB write. */
  async put(name: string, bytes: Uint8Array): Promise<void> {
    await this.run("readwrite", (store) => store.put(bytes, name));
  }

  /** Stored bytes for name, or undefined when missing. */
  async get(name: string): Promise<Uint8Array | undefined> {
    const value: unknown = await this.run("readonly", (store) =>
      store.get(name),
    );
    return value instanceof Uint8Array ? value : undefined;
  }

  /** Delete name when present; missing names are a no-op. */
  async delete(name: string): Promise<void> {
    await this.run("readwrite", (store) => store.delete(name));
  }
}

/** Fetch the exact bytes behind a temp URI (blob:, data:, http(s):). */
async function fetchBytesDefault(uri: string): Promise<Uint8Array> {
  let response: Response;
  try {
    response = await fetch(uri);
  } catch (cause) {
    throw new Error(
      `Cannot read chunk file ${uri}: ${cause instanceof Error ? cause.message : String(cause)}`,
    );
  }
  if (!response.ok) {
    throw new Error(`Cannot read chunk file ${uri}: HTTP ${response.status}`);
  }
  return new Uint8Array(await response.arrayBuffer());
}

/** Revoke a blob: temp URL when the platform supports it. */
function revokeBlobUrlDefault(uri: string): void {
  if (uri.startsWith("blob:") && typeof URL !== "undefined") {
    URL.revokeObjectURL(uri);
  }
}

/** Dependencies for WebChunkFileStore (all injectable for tests). */
export interface WebChunkFileStoreDeps {
  /** Byte store; defaults to IndexedDbChunkDb (persistent). */
  db?: WebChunkDb;
  /** Reads a temp URI's bytes; defaults to fetch(). */
  fetchBytes?: (uri: string) => Promise<Uint8Array>;
  /** Releases a temp URL after a move; defaults to revokeObjectURL. */
  revokeTempUrl?: (uri: string) => void;
}

/**
 * ChunkFileStore over IndexedDB. Contract matches
 * src/lib/uploadQueue.ts: moveIntoQueue persists the temp file's
 * bytes under fileName and returns the permanent galla-chunk:// URI;
 * readBytes returns the exact bytes for queue URIs and for temp
 * URIs (blob:/data:) alike; remove deletes. Side effects: IndexedDB
 * writes/deletes and revoking the temp blob: URL after a move.
 */
export class WebChunkFileStore implements ChunkFileStore {
  private readonly db: WebChunkDb;
  private readonly fetchBytes: (uri: string) => Promise<Uint8Array>;
  private readonly revokeTempUrl: (uri: string) => void;

  /** deps default to IndexedDB + fetch (production web build). */
  constructor(deps: WebChunkFileStoreDeps = {}) {
    this.db = deps.db ?? new IndexedDbChunkDb();
    this.fetchBytes = deps.fetchBytes ?? fetchBytesDefault;
    this.revokeTempUrl = deps.revokeTempUrl ?? revokeBlobUrlDefault;
  }

  /**
   * Persist a finished temp recording under fileName.
   * Output: the permanent galla-chunk:// URI. Errors: invalid name,
   * a refusal when a queued chunk already has this name (never
   * overwritten), or the readBytes error when the temp file cannot be read (the
   * chunk is never reported queued without its bytes). After a
   * successful move the temp blob: URL is revoked, so the bytes
   * live only in IndexedDB (move, not copy).
   */
  async moveIntoQueue(tempUri: string, fileName: string): Promise<string> {
    assertValidFileName(fileName);
    if (webChunkName(tempUri) !== fileName && (await this.db.get(fileName))) {
      // A queued chunk may hold audio the server never acknowledged (R11).
      throw new Error(
        `Refusing to overwrite queued chunk: ${uriForName(fileName)}`,
      );
    }
    const bytes = await this.readBytes(tempUri);
    await this.db.put(fileName, bytes);
    const previousName = webChunkName(tempUri);
    if (previousName !== null && previousName !== fileName) {
      await this.db.delete(previousName);
    }
    if (previousName === null) this.revokeTempUrl(tempUri);
    return uriForName(fileName);
  }

  /**
   * Exact bytes of a queued chunk (galla-chunk:// URI) or of a temp
   * recording (blob:/data: URI, read through fetchBytes), returned
   * as a copy. Errors: a clear "not found" error for a missing
   * queued chunk; temp-read failures propagate with the URI named.
   */
  async readBytes(uri: string): Promise<Uint8Array> {
    const name = webChunkName(uri);
    if (name !== null) {
      const bytes = await this.db.get(name);
      if (!bytes) throw new Error(`Chunk file not found: ${uri}`);
      return bytes.slice();
    }
    return (await this.fetchBytes(uri)).slice();
  }

  /**
   * Delete a queued chunk. Idempotent, matching FakeFileStore:
   * deleting a missing chunk (or a URI this store does not own)
   * is a no-op.
   */
  async remove(uri: string): Promise<void> {
    const name = webChunkName(uri);
    if (name !== null) await this.db.delete(name);
  }
}

/** Build a WebChunkFileStore, optionally over test doubles. */
export function createWebChunkFileStore(
  deps?: WebChunkFileStoreDeps,
): ChunkFileStore {
  return new WebChunkFileStore(deps);
}

/** Shared web store (lazy: IndexedDB opens only on first use). */
export const webChunkFileStore: ChunkFileStore = new WebChunkFileStore();
