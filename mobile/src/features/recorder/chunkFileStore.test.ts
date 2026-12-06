/**
 * ChunkFileStore tests (guide §4 W2, R23). Responsibility: prove the
 * native (expo-file-system seam) and web (IndexedDB seam) stores move
 * — not copy — a finished chunk into the queue, return its exact
 * bytes, delete on remove, survive a restart, and fail clearly on a
 * missing file, all against in-memory fakes.
 * Must never: touch the network, a native module, or real IndexedDB.
 */
import type { ChunkFileStore } from "../../lib/uploadQueue";
import { queueFileName } from "../../lib/recorder";
import {
  createExpoChunkFileStore,
  type ChunkFsBackend,
} from "./expoChunkFileStore";
import {
  createWebChunkFileStore,
  isWebChunkUri,
  type WebChunkDb,
} from "./webChunkFileStore";

const BYTES = new Uint8Array([0, 1, 2, 127, 128, 250, 255]);

/** In-memory ChunkFsBackend: a fake device file system (document dir). */
class MemoryChunkFs implements ChunkFsBackend {
  readonly files = new Map<string, Uint8Array>();
  readonly queueDir = "file:///device/documents/chunks/";

  /** Seed a temp recording file. Returns its URI. */
  seedTemp(name: string, bytes: Uint8Array): string {
    const uri = `file:///device/cache/recorder/${name}`;
    this.files.set(uri, bytes);
    return uri;
  }

  async queueDirUri(): Promise<string> {
    return this.queueDir;
  }

  async moveIntoQueueDir(tempUri: string, fileName: string): Promise<string> {
    const bytes = this.files.get(tempUri);
    if (!bytes) throw new Error(`missing source ${tempUri}`);
    const uri = `${this.queueDir}${fileName}`;
    this.files.set(uri, bytes);
    this.files.delete(tempUri);
    return uri;
  }

  async readBytes(uri: string): Promise<Uint8Array> {
    const bytes = this.files.get(uri);
    if (!bytes) throw new Error(`missing file ${uri}`);
    return bytes;
  }

  async deleteFile(uri: string): Promise<void> {
    this.files.delete(uri);
  }

  async exists(uri: string): Promise<boolean> {
    return this.files.has(uri);
  }
}

/** In-memory WebChunkDb: the IndexedDB seam without IndexedDB. */
class MemoryWebDb implements WebChunkDb {
  readonly entries = new Map<string, Uint8Array>();

  async put(name: string, bytes: Uint8Array): Promise<void> {
    this.entries.set(name, bytes);
  }

  async get(name: string): Promise<Uint8Array | undefined> {
    return this.entries.get(name);
  }

  async delete(name: string): Promise<void> {
    this.entries.delete(name);
  }
}

function expoSetup(): { fs: MemoryChunkFs; store: ChunkFileStore } {
  const fs = new MemoryChunkFs();
  return { fs, store: createExpoChunkFileStore(fs) };
}

function webSetup(): {
  db: MemoryWebDb;
  temps: Map<string, Uint8Array>;
  revoked: string[];
  store: ChunkFileStore;
} {
  const db = new MemoryWebDb();
  const temps = new Map<string, Uint8Array>();
  const revoked: string[] = [];
  const store = createWebChunkFileStore({
    db,
    fetchBytes: async (uri) => {
      const bytes = temps.get(uri);
      if (!bytes) throw new Error(`Cannot read chunk file ${uri}: gone`);
      return bytes;
    },
    revokeTempUrl: (uri) => {
      revoked.push(uri);
      temps.delete(uri);
    },
  });
  return { db, temps, revoked, store };
}

describe("ExpoChunkFileStore (document-directory chunks/)", () => {
  it("moveIntoQueue returns a permanent URI inside the document chunks directory", async () => {
    const { fs, store } = expoSetup();
    const temp = fs.seedTemp("take-1.webm", BYTES);

    const uri = await store.moveIntoQueue(temp, "chunk-0.webm");

    expect(uri).toBe("file:///device/documents/chunks/chunk-0.webm");
    expect(uri.startsWith(fs.queueDir)).toBe(true);
    expect(uri).not.toContain("cache");
  });

  it("move then read returns the exact bytes", async () => {
    const { fs, store } = expoSetup();
    const temp = fs.seedTemp("take-1.webm", BYTES);

    const uri = await store.moveIntoQueue(temp, "chunk-0.webm");

    await expect(store.readBytes(uri)).resolves.toEqual(BYTES);
  });

  it("moveIntoQueue moves rather than copies: the temp file is gone afterwards", async () => {
    const { fs, store } = expoSetup();
    const temp = fs.seedTemp("take-1.webm", BYTES);

    await store.moveIntoQueue(temp, "chunk-0.webm");

    expect(await fs.exists(temp)).toBe(false);
    await expect(store.readBytes(temp)).rejects.toThrow(/not found/);
  });

  it("remove deletes the queued file", async () => {
    const { fs, store } = expoSetup();
    const temp = fs.seedTemp("take-1.webm", BYTES);
    const uri = await store.moveIntoQueue(temp, "chunk-0.webm");

    await store.remove(uri);

    expect(await fs.exists(uri)).toBe(false);
    await expect(store.readBytes(uri)).rejects.toThrow(/not found/);
  });

  it("reading a missing file rejects with a clear error", async () => {
    const { store } = expoSetup();

    await expect(
      store.readBytes("file:///device/documents/chunks/chunk-9.webm"),
    ).rejects.toThrow(
      "Chunk file not found: file:///device/documents/chunks/chunk-9.webm",
    );
  });

  it("moving a missing temp file rejects with a clear error", async () => {
    const { store } = expoSetup();

    await expect(
      store.moveIntoQueue(
        "file:///device/cache/recorder/gone.webm",
        "chunk-0.webm",
      ),
    ).rejects.toThrow(/source file not found/);
  });

  it("queued files survive a restart: a new store over the same file system reads them back", async () => {
    const { fs, store } = expoSetup();
    const temp = fs.seedTemp("take-1.webm", BYTES);
    const uri = await store.moveIntoQueue(temp, "chunk-0.webm");

    const afterRestart = createExpoChunkFileStore(fs);

    await expect(afterRestart.readBytes(uri)).resolves.toEqual(BYTES);
  });

  it("remove of a missing file is a no-op", async () => {
    const { store } = expoSetup();

    await expect(
      store.remove("file:///device/documents/chunks/chunk-9.webm"),
    ).resolves.toBeUndefined();
  });

  it("a file name with a path separator is rejected before anything is moved", async () => {
    const { fs, store } = expoSetup();
    const temp = fs.seedTemp("take-1.webm", BYTES);

    await expect(store.moveIntoQueue(temp, "../chunk-0.webm")).rejects.toThrow(
      /Invalid chunk file name/,
    );
    expect(await fs.exists(temp)).toBe(true);
  });
});

describe("WebChunkFileStore (IndexedDB)", () => {
  it("moveIntoQueue returns a persistent web chunk URI and read returns the exact bytes", async () => {
    const { temps, store } = webSetup();
    temps.set("blob:temp-1", BYTES);

    const uri = await store.moveIntoQueue("blob:temp-1", "chunk-0.webm");

    expect(isWebChunkUri(uri)).toBe(true);
    await expect(store.readBytes(uri)).resolves.toEqual(BYTES);
  });

  it("moveIntoQueue moves rather than copies: the temp blob URL is revoked", async () => {
    const { temps, revoked, store } = webSetup();
    temps.set("blob:temp-1", BYTES);

    await store.moveIntoQueue("blob:temp-1", "chunk-0.webm");

    expect(revoked).toEqual(["blob:temp-1"]);
    await expect(store.readBytes("blob:temp-1")).rejects.toThrow(
      /Cannot read chunk file/,
    );
  });

  it("remove deletes the queued chunk", async () => {
    const { temps, store } = webSetup();
    temps.set("blob:temp-1", BYTES);
    const uri = await store.moveIntoQueue("blob:temp-1", "chunk-0.webm");

    await store.remove(uri);

    await expect(store.readBytes(uri)).rejects.toThrow(/not found/);
  });

  it("reading a missing chunk rejects with a clear error", async () => {
    const { store } = webSetup();

    await expect(store.readBytes("galla-chunk://chunk-9.webm")).rejects.toThrow(
      "Chunk file not found: galla-chunk://chunk-9.webm",
    );
  });

  it("moving a missing temp file rejects with a clear error and queues nothing", async () => {
    const { db, store } = webSetup();

    await expect(
      store.moveIntoQueue("blob:gone", "chunk-0.webm"),
    ).rejects.toThrow(/Cannot read chunk file/);
    expect(db.entries.size).toBe(0);
  });

  it("queued chunks survive a restart: a new store over the same database reads them back", async () => {
    const { db, temps, store } = webSetup();
    temps.set("blob:temp-1", BYTES);
    const uri = await store.moveIntoQueue("blob:temp-1", "chunk-0.webm");

    const afterRestart = createWebChunkFileStore({
      db,
      fetchBytes: async () => {
        throw new Error("temp files do not survive a restart");
      },
    });

    await expect(afterRestart.readBytes(uri)).resolves.toEqual(BYTES);
  });

  it("remove of a missing chunk is a no-op", async () => {
    const { store } = webSetup();

    await expect(
      store.remove("galla-chunk://chunk-9.webm"),
    ).resolves.toBeUndefined();
  });

  it("an empty file name is rejected before anything is stored", async () => {
    const { db, temps, store } = webSetup();
    temps.set("blob:temp-1", BYTES);

    await expect(store.moveIntoQueue("blob:temp-1", "")).rejects.toThrow(
      /Invalid chunk file name/,
    );
    expect(db.entries.size).toBe(0);
  });
});

// Protects (P1 audio loss): a queued chunk is never overwritten, even
// when a new chunk arrives with the same name (e.g. seq-only names
// after the daily seq reset). The older, unacknowledged bytes stay.
describe("queued chunks are never overwritten", () => {
  const OLD = new Uint8Array([1, 1, 1]);
  const NEW = new Uint8Array([2, 2, 2]);

  it("native: a second move to an existing name is refused and the old bytes stay", async () => {
    const { fs, store } = expoSetup();
    const first = await store.moveIntoQueue(
      fs.seedTemp("a.webm", OLD),
      "chunk-0.webm",
    );
    const temp2 = fs.seedTemp("b.webm", NEW);
    await expect(store.moveIntoQueue(temp2, "chunk-0.webm")).rejects.toThrow(
      /Refusing to overwrite/,
    );
    await expect(store.readBytes(first)).resolves.toEqual(OLD);
    expect(await fs.exists(temp2)).toBe(true);
  });

  it("web: a second move to an existing name is refused and the old bytes stay", async () => {
    const { temps, store } = webSetup();
    temps.set("blob:a", OLD);
    temps.set("blob:b", NEW);
    const first = await store.moveIntoQueue("blob:a", "chunk-0.webm");
    await expect(store.moveIntoQueue("blob:b", "chunk-0.webm")).rejects.toThrow(
      /Refusing to overwrite/,
    );
    await expect(store.readBytes(first)).resolves.toEqual(OLD);
  });
});

// Protects: queue file names are unique per chunk, safe path segments.
describe("queueFileName", () => {
  it("includes seq and the clientChunkId, so day-2 seq 0 cannot reuse day-1's name", () => {
    const a = queueFileName(
      0,
      "android",
      "11111111-aaaa-4bbb-8ccc-000000000001",
    );
    const b = queueFileName(
      0,
      "android",
      "22222222-aaaa-4bbb-8ccc-000000000002",
    );
    expect(a).toBe("chunk-0-11111111-aaaa-4bbb-8ccc-000000000001.webm");
    expect(a).not.toBe(b);
    expect(queueFileName(5, "ios", "x/../y")).toBe("chunk-5-xy.wav");
  });
});
