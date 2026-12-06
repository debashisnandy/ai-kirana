/**
 * Test doubles (guide §2, execution-plan §2.1). Responsibility: fake
 * ApiClient / AudioRecorder / Storage / Clock / file store so lib tests
 * never touch the network, a mic, or a native module.
 * Must never: fake a server acknowledgement the real client would not
 * produce, or be imported by production code.
 */
import type {
  ApiClient,
  ChunkFile,
  ChunkMeta,
  GoogleSignInResult,
  HealthzResult,
  LoginResult,
  UploadResult,
} from "../lib/api";
import type { AudioRecorder, RecorderState } from "../lib/recorder";
import { transition } from "../lib/recorder";
import { MemoryStorage } from "../lib/storage";
import type { ChunkFileStore, Clock } from "../lib/uploadQueue";

export { MemoryStorage };

/** Scripted ApiClient: queue upload results, stub gql/healthz/login. */
export class FakeApiClient implements ApiClient {
  uploadCalls: { file: ChunkFile; meta: ChunkMeta }[] = [];
  gqlCalls: { query: string; variables?: Record<string, unknown> }[] = [];
  private uploadScript: UploadResult[] = [];
  gqlResult: unknown = {};
  gqlError: Error | null = null;
  health: HealthzResult = { status: "ok", mock: false, gemini: "fake" };
  loginResult: LoginResult = {
    token: "tok-fake",
    expiresAt: "2026-12-11T16:18:23Z",
    shop: { id: "shop-1", name: "Mondal Store", preferredLanguage: "bn-IN" },
  };

  /** Script results consumed one per uploadChunk call (last repeats). */
  scriptUploads(...results: UploadResult[]): this {
    this.uploadScript = [...results];
    return this;
  }

  /** Health check stub. Side effects: none. */
  async healthz(): Promise<HealthzResult> {
    return this.health;
  }

  /** Google sign-in stub: SIGNED_IN with loginResult. Side effects: none. */
  async signInWithGoogle(): Promise<GoogleSignInResult> {
    return {
      status: "SIGNED_IN",
      email: "owner@example.test",
      displayName: null,
      auth: this.loginResult,
    };
  }

  async signInWithPassword(): Promise<LoginResult> {
    return this.loginResult;
  }

  /** registerShop stub returning loginResult. Side effects: none. */
  async registerShop(): Promise<LoginResult> {
    return this.loginResult;
  }

  /** GraphQL stub: throws gqlError when set, else returns gqlResult. */
  async gql<T>(query: string, variables?: Record<string, unknown>): Promise<T> {
    this.gqlCalls.push({ query, variables });
    if (this.gqlError) throw this.gqlError;
    return this.gqlResult as T;
  }

  /** Records the call, returns the next scripted result (default ack). */
  async uploadChunk(file: ChunkFile, meta: ChunkMeta): Promise<UploadResult> {
    this.uploadCalls.push({ file, meta });
    if (this.uploadScript.length > 1) return this.uploadScript.shift()!;
    return this.uploadScript[0] ?? { ok: true, status: 201, duplicate: false };
  }
}

/** Fake recorder driven by the real pure state machine. */
export class FakeRecorder implements AudioRecorder {
  state: RecorderState = "idle";
  calls: string[] = [];

  /** idle → recording. */
  async start(): Promise<void> {
    this.calls.push("start");
    this.state = transition(this.state, "start");
  }

  /** recording → paused. */
  async pause(): Promise<void> {
    this.calls.push("pause");
    this.state = transition(this.state, "pause");
  }

  /** paused → recording. */
  async resume(): Promise<void> {
    this.calls.push("resume");
    this.state = transition(this.state, "resume");
  }

  /** recording/paused → stopped. */
  async stop(): Promise<void> {
    this.calls.push("stop");
    this.state = transition(this.state, "stop");
  }
}

/** Deterministic clock: sleep() records the delay, never really waits. */
export class FakeClock implements Clock {
  sleeps: number[] = [];
  private t = 1_700_000_000_000;

  /** Current fake time (ms). */
  now(): number {
    return this.t;
  }

  /** Record a sleep and advance fake time. */
  async sleep(ms: number): Promise<void> {
    this.sleeps.push(ms);
    this.t += ms;
  }
}

/** In-memory chunk files: temp URIs move into a fake queue directory. */
export class FakeFileStore implements ChunkFileStore {
  files = new Map<string, Uint8Array>();
  removed: string[] = [];

  /** Seed a temp file. Returns its URI. */
  seedTemp(name: string, bytes: Uint8Array): string {
    const uri = `file:///tmp/${name}`;
    this.files.set(uri, bytes);
    return uri;
  }

  /** Move temp → file:///docs/chunks/<name>. Throws if temp missing. */
  async moveIntoQueue(tempUri: string, fileName: string): Promise<string> {
    const bytes = this.files.get(tempUri);
    if (!bytes) throw new Error(`missing temp file ${tempUri}`);
    const uri = `file:///docs/chunks/${fileName}`;
    this.files.set(uri, bytes);
    this.files.delete(tempUri);
    return uri;
  }

  /** Delete a file (records the URI). Missing file is a no-op. */
  async remove(uri: string): Promise<void> {
    this.removed.push(uri);
    this.files.delete(uri);
  }

  /** Exact bytes of a stored file. Throws if missing. */
  async readBytes(uri: string): Promise<Uint8Array> {
    const bytes = this.files.get(uri);
    if (!bytes) throw new Error(`missing file ${uri}`);
    return bytes;
  }
}
