/**
 * Shared error text helper. Responsibility: turn an unknown thrown value
 * into owner-safe display text.
 * Must never: swallow an error, invent a success message, or leak internals.
 * Port of frontend/src/lib/errors.ts (execution-plan §2.2, guide §6/§7.1).
 */

/**
 * Text for a failed request, safe to show next to a translated prefix.
 * Contract: returns `e.message` for Error values, else `fallback`.
 * Errors: never throws. Side effects: none.
 */
export const errorMessage = (e: unknown, fallback = "Request failed") =>
  e instanceof Error ? e.message : fallback;
