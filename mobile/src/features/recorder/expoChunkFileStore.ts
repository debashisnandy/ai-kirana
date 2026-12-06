/**
 * Native ChunkFileStore (guide §4 W2). Responsibility: move finished
 * recordings into <documentDirectory>/chunks/, read their exact bytes,
 * and delete them when the upload queue says so.
 * Must never: store chunks in the cache directory (the OS may clear it,
 * which would lose un-uploaded audio), copy instead of move on
 * moveIntoQueue, delete on read, or invent bytes for a missing file.
 * Installed version (package-lock): expo-file-system 19.0.24 (SDK 54).
 * The installed .d.ts could not be read on the dev host (node_modules is
 * an empty directory there, and Wave-1 forbids Docker), so the native
 * module is loaded lazily behind the ChunkFsBackend seam and accessed
 * through the structural types below, feature-detecting the SDK 54
 * File/Directory/Paths API first and the legacy functions second.
 * Tests inject an in-memory backend, so they never touch the native
 * module (R20, R23).
 */
import type { ChunkFileStore } from "../../lib/uploadQueue";

/** Name of the queue subdirectory inside the document directory. */
export const CHUNK_QUEUE_DIR_NAME = "chunks";

/**
 * Low-level file seam under ExpoChunkFileStore. Contract: URIs are
 * opaque strings; moveIntoQueueDir moves (never copies);
 * deleteFile is idempotent; a missing source makes move/read reject.
 * Errors from the backing file system propagate.
 */
export interface ChunkFsBackend {
  /** Permanent queue directory URI (document dir, never cache). */
  queueDirUri(): Promise<string>;
  /** Move tempUri into the queue dir as fileName; returns the new URI. */
  moveIntoQueueDir(tempUri: string, fileName: string): Promise<string>;
  /** Exact bytes at uri. Rejects when the file is missing. */
  readBytes(uri: string): Promise<Uint8Array>;
  /** Delete uri when present; a missing file is a no-op. */
  deleteFile(uri: string): Promise<void>;
  /** True when a file exists at uri. */
  exists(uri: string): Promise<boolean>;
}

/** Structural view of the SDK 54 (v19) File/Directory/Paths API. */
interface ExpoFileLike {
  readonly uri: string;
  readonly exists: boolean;
  move(destination: ExpoFileLike): void;
  delete(): void;
  bytes(): Promise<Uint8Array>;
}

/** Structural view of the SDK 54 Directory API. */
interface ExpoDirectoryLike {
  readonly uri: string;
  readonly exists: boolean;
  create(options?: { intermediates?: boolean; idempotent?: boolean }): void;
}

/** Structural view of the legacy functions, if the build exposes them. */
interface ExpoLegacyLike {
  documentDirectory: string | null;
  makeDirectoryAsync(
    uri: string,
    options?: { intermediates?: boolean },
  ): Promise<void>;
  moveAsync(options: { from: string; to: string }): Promise<void>;
  getInfoAsync(uri: string): Promise<{ exists: boolean }>;
  deleteAsync(uri: string, options?: { idempotent?: boolean }): Promise<void>;
  readAsStringAsync(
    uri: string,
    options?: { encoding?: string },
  ): Promise<string>;
  EncodingType?: { Base64: string };
}

/** Decode standard base64 into bytes without assuming Buffer/atob. */
function base64ToBytes(text: string): Uint8Array {
  const alphabet =
    "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  const clean = text.replace(/[^A-Za-z0-9+/=]/g, "");
  const out: number[] = [];
  for (let i = 0; i < clean.length; i += 4) {
    const a = alphabet.indexOf(clean[i] ?? "A");
    const b = alphabet.indexOf(clean[i + 1] ?? "A");
    const cChar = clean[i + 2] ?? "=";
    const dChar = clean[i + 3] ?? "=";
    const c = cChar === "=" ? 0 : alphabet.indexOf(cChar);
    const d = dChar === "=" ? 0 : alphabet.indexOf(dChar);
    out.push((a << 2) | (b >> 4));
    if (cChar !== "=") out.push(((b & 15) << 4) | (c >> 2));
    if (dChar !== "=") out.push(((c & 3) << 6) | d);
  }
  return new Uint8Array(out);
}

/** Join a directory URI and a file name with exactly one slash. */
function joinUri(dirUri: string, name: string): string {
  return dirUri.endsWith("/") ? `${dirUri}${name}` : `${dirUri}/${name}`;
}

/**
 * Default backend over the installed expo-file-system. The module is
 * imported lazily so importing this file in Jest (with an injected
 * backend) or on web never loads the native module. The document
 * directory is used, never the cache directory, so queued chunks
 * survive app restarts and OS cache purges.
 */
function createExpoBackend(): ChunkFsBackend {
  let modulePromise: Promise<Record<string, unknown>> | null = null;
  const loadModule = (): Promise<Record<string, unknown>> => {
    modulePromise ??= import("expo-file-system").then(
      (mod) => mod as unknown as Record<string, unknown>,
    );
    return modulePromise;
  };

  const newApi = async (): Promise<{
    File: new (...args: unknown[]) => ExpoFileLike;
    Directory: new (...args: unknown[]) => ExpoDirectoryLike;
    document: ExpoDirectoryLike;
  } | null> => {
    const mod = await loadModule();
    const paths = mod["Paths"] as { document?: ExpoDirectoryLike } | undefined;
    if (
      typeof mod["File"] === "function" &&
      typeof mod["Directory"] === "function" &&
      paths?.document
    ) {
      return {
        File: mod["File"] as new (...args: unknown[]) => ExpoFileLike,
        Directory: mod["Directory"] as new (
          ...args: unknown[]
        ) => ExpoDirectoryLike,
        document: paths.document,
      };
    }
    return null;
  };

  const legacyApi = async (): Promise<ExpoLegacyLike | null> => {
    const mod = (await loadModule()) as unknown as Partial<ExpoLegacyLike>;
    if (
      typeof mod.documentDirectory === "string" &&
      typeof mod.moveAsync === "function" &&
      typeof mod.readAsStringAsync === "function"
    ) {
      return mod as ExpoLegacyLike;
    }
    return null;
  };

  const queueDir = async (): Promise<ExpoDirectoryLike> => {
    const api = await newApi();
    if (!api) {
      throw new Error(
        "expo-file-system File/Directory API is unavailable in this build",
      );
    }
    return new api.Directory(api.document, CHUNK_QUEUE_DIR_NAME);
  };

  return {
    async queueDirUri(): Promise<string> {
      const api = await newApi();
      if (api) {
        return new api.Directory(api.document, CHUNK_QUEUE_DIR_NAME).uri;
      }
      const legacy = await legacyApi();
      if (legacy?.documentDirectory) {
        return joinUri(legacy.documentDirectory, CHUNK_QUEUE_DIR_NAME) + "/";
      }
      throw new Error("expo-file-system document directory is unavailable");
    },

    async moveIntoQueueDir(tempUri: string, fileName: string): Promise<string> {
      const api = await newApi();
      if (api) {
        const dir = await queueDir();
        if (!dir.exists) dir.create({ intermediates: true });
        const source = new api.File(tempUri);
        if (!source.exists) {
          throw new Error(`Chunk source file not found: ${tempUri}`);
        }
        const destination = new api.File(dir, fileName);
        if (destination.exists) {
          // Never replace a queued file: it may hold unacknowledged audio.
          throw new Error(
            `Refusing to overwrite queued chunk file: ${destination.uri}`,
          );
        }
        source.move(destination);
        return destination.uri;
      }
      const legacy = await legacyApi();
      if (legacy?.documentDirectory) {
        const dirUri =
          joinUri(legacy.documentDirectory, CHUNK_QUEUE_DIR_NAME) + "/";
        await legacy.makeDirectoryAsync(dirUri, { intermediates: true });
        const destination = joinUri(dirUri, fileName);
        await legacy.moveAsync({ from: tempUri, to: destination });
        return destination;
      }
      throw new Error("expo-file-system is unavailable in this build");
    },

    async readBytes(uri: string): Promise<Uint8Array> {
      const api = await newApi();
      if (api) {
        const file = new api.File(uri);
        if (!file.exists) throw new Error(`Chunk file not found: ${uri}`);
        return file.bytes();
      }
      const legacy = await legacyApi();
      if (legacy) {
        const base64 = await legacy.readAsStringAsync(uri, {
          encoding: legacy.EncodingType?.Base64 ?? "base64",
        });
        return base64ToBytes(base64);
      }
      throw new Error("expo-file-system is unavailable in this build");
    },

    async deleteFile(uri: string): Promise<void> {
      const api = await newApi();
      if (api) {
        const file = new api.File(uri);
        if (file.exists) file.delete();
        return;
      }
      const legacy = await legacyApi();
      if (legacy) {
        await legacy.deleteAsync(uri, { idempotent: true });
        return;
      }
      throw new Error("expo-file-system is unavailable in this build");
    },

    async exists(uri: string): Promise<boolean> {
      const api = await newApi();
      if (api) return new api.File(uri).exists;
      const legacy = await legacyApi();
      if (legacy) return (await legacy.getInfoAsync(uri)).exists;
      throw new Error("expo-file-system is unavailable in this build");
    },
  };
}

/** Reject names that could escape the queue directory. */
function assertValidFileName(fileName: string): void {
  if (
    fileName.length === 0 ||
    fileName.includes("/") ||
    fileName.includes("\\") ||
    fileName === "." ||
    fileName === ".."
  ) {
    throw new Error(`Invalid chunk file name: ${JSON.stringify(fileName)}`);
  }
}

/**
 * ChunkFileStore over expo-file-system. Contract matches
 * src/lib/uploadQueue.ts: moveIntoQueue moves (not copies) and
 * returns the permanent document-directory URI; readBytes returns
 * the exact bytes; remove deletes. Side effects: file-system moves,
 * reads and deletes under <documentDirectory>/chunks/ only.
 */
export class ExpoChunkFileStore implements ChunkFileStore {
  private backend: ChunkFsBackend | null;

  /** backend defaults to the lazy expo-file-system backend. */
  constructor(backend?: ChunkFsBackend) {
    this.backend = backend ?? null;
  }

  private files(): ChunkFsBackend {
    this.backend ??= createExpoBackend();
    return this.backend;
  }

  /**
   * Move a finished recording into the queue directory.
   * Inputs: temp file URI, plain file name (no separators).
   * Output: the permanent queue URI. Errors: invalid name, a clear
   * "not found" error when the temp file is missing, or a refusal when
   * a queued file already has this name (it is never overwritten); the
   * temp file no longer exists after a successful move.
   */
  async moveIntoQueue(tempUri: string, fileName: string): Promise<string> {
    assertValidFileName(fileName);
    const backend = this.files();
    if (!(await backend.exists(tempUri))) {
      throw new Error(`Cannot queue chunk: source file not found: ${tempUri}`);
    }
    const destination = joinUri(await backend.queueDirUri(), fileName);
    if (await backend.exists(destination)) {
      // A queued file may hold audio the server never acknowledged (R11).
      throw new Error(
        `Refusing to overwrite queued chunk file: ${destination}`,
      );
    }
    return backend.moveIntoQueueDir(tempUri, fileName);
  }

  /**
   * Exact bytes of a queued (or temp) file, as a copy the caller may
   * mutate. Errors: a clear "not found" error for a missing file;
   * never returns invented bytes.
   */
  async readBytes(uri: string): Promise<Uint8Array> {
    const backend = this.files();
    if (!(await backend.exists(uri))) {
      throw new Error(`Chunk file not found: ${uri}`);
    }
    return (await backend.readBytes(uri)).slice();
  }

  /**
   * Delete a queued file. Idempotent: deleting a missing file is a
   * no-op, matching FakeFileStore, so the queue's ack path can call
   * it without first checking existence.
   */
  async remove(uri: string): Promise<void> {
    await this.files().deleteFile(uri);
  }
}

/** Build an ExpoChunkFileStore, optionally over a test backend. */
export function createExpoChunkFileStore(
  backend?: ChunkFsBackend,
): ChunkFileStore {
  return new ExpoChunkFileStore(backend);
}

/** Shared native store (lazy: no native module loads at import). */
export const expoChunkFileStore: ChunkFileStore = new ExpoChunkFileStore();
