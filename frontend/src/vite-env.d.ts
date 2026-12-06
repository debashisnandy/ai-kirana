/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string;
  readonly VITE_STAGING_API_BASE_URL?: string;
  readonly VITE_V4_GATEWAY?: string;
  /** Google sign-in (Identity Platform web settings; public, not secrets). */
  readonly VITE_FIREBASE_API_KEY?: string;
  readonly VITE_FIREBASE_AUTH_DOMAIN?: string;
  readonly VITE_FIREBASE_PROJECT_ID?: string;
  /** Local stack only: Firebase Auth emulator, e.g. http://localhost:9099. */
  readonly VITE_IDENTITY_EMULATOR_URL?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
