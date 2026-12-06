import { cleanup } from "@testing-library/react";
import { afterEach, vi } from "vitest";
import { resetTestIdentity } from "./fake-identity";

// Vitest globals are off, so Testing Library cannot register its own cleanup.
afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  resetTestIdentity();
});
