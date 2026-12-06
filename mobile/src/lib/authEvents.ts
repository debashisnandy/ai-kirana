/**
 * Auth events. Responsibility: tell the session that the server
 * rejected the token (the API client has already cleared it), so the
 * root auth gate can show Login.
 * Must never: hold the token, do I/O, or be the place auth is decided.
 */

const listeners = new Set<() => void>();

/**
 * Subscribe to "token rejected". Input: listener. Output: the
 * unsubscribe function. Side effects: registers the listener.
 */
export function onUnauthenticated(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/**
 * Notify every subscriber that the token was rejected. Errors thrown
 * by one listener do not stop the others. Side effects: listener calls.
 */
export function emitUnauthenticated(): void {
  for (const listener of [...listeners]) {
    try {
      listener();
    } catch (error) {
      console.error("Auth listener failed", error);
    }
  }
}
