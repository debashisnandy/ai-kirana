const configured = import.meta.env.VITE_API_BASE_URL;
const staging = import.meta.env.VITE_STAGING_API_BASE_URL;

/** The promoted image uses the staging API when served on the staging dashboard host. */
export const API_BASE_URL = (() => {
  if (staging && typeof location !== "undefined") {
    const hostname = new URL(staging).hostname.replace(/^api-staging\./, "");
    if (location.hostname === `app-staging.${hostname}`) return staging;
  }
  return (configured || "http://localhost:8080").replace(/\/$/, "");
})();

/** Existing fallback examples are confined to the original local development stack. */
export const showLocalExamples =
  !import.meta.env.VITE_V4_GATEWAY &&
  (!configured || configured === "http://localhost:8080");
