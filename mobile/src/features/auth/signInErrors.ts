/**
 * Sign-in error text. Responsibility: map a failed "Continue with Google" or registerShop to
 * an i18n key. Must never: show text for a cancelled sign-in, or show a token.
 */
import { ApiError } from "../../lib/api";
import { IdentityError } from "./identity/identity";

/** i18n key for a failed sign-in, "" when nothing should be shown (cancelled). */
export function signInErrorKey(e: unknown): string {
  if (e instanceof IdentityError)
    return {
      CANCELLED: "",
      POPUP_BLOCKED: "login.popupBlocked",
      PLAY_SERVICES: "login.playServices",
      NOT_CONFIGURED: "login.notConfigured",
      INVALID_CREDENTIALS: "login.invalidCredentials",
      NETWORK: "login.network",
      FAILED: "login.failed",
    }[e.code];
  if (e instanceof ApiError && e.code === "NETWORK") return "login.network";
  if (e instanceof ApiError && e.code === "UNAUTHENTICATED")
    return "login.refused";
  return "login.failed";
}

/** Localized password errors with the same response for invalid account credentials. */
export function passwordSignInErrorKey(e: unknown): string {
  if (e instanceof IdentityError && e.code === "NOT_CONFIGURED")
    return "login.emailNotConfigured";
  if (
    e instanceof ApiError &&
    (e.code === "UNAUTHENTICATED" || e.code === "FORBIDDEN")
  )
    return "login.emailRefused";
  return signInErrorKey(e) || "login.failed";
}

/** i18n key for a failed registerShop; BAD_USER_INPUT/INTERNAL append the server text. */
export function registerErrorKey(e: unknown): {
  key: string;
  detail: boolean;
} {
  if (e instanceof ApiError && e.code === "NETWORK")
    return { key: "login.network", detail: false };
  if (e instanceof ApiError && e.code === "UNAUTHENTICATED")
    return { key: "register.expired", detail: false };
  if (e instanceof ApiError && e.code === "BAD_USER_INPUT")
    return { key: "register.invalid", detail: true };
  return { key: "register.failed", detail: true };
}

/** The zone, trimmed, if Intl knows it; otherwise null (same rule as the web). */
export function checkedZone(zone: string): string | null {
  const trimmed = zone.trim();
  if (!trimmed) return null;
  try {
    new Intl.DateTimeFormat("en", { timeZone: trimmed });
    return trimmed;
  } catch {
    return null;
  }
}

/** Name rule of RegisterShopInput: 1–80 characters after trim, counted as the server does. */
export function nameErrorKey(value: string): string {
  const v = value.trim();
  if (!v) return "register.required";
  return [...v].length > 80 ? "register.tooLong" : "";
}
