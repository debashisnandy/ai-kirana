/** Text for a failed request, safe to show next to a translated prefix. */
export const errorMessage = (e: unknown, fallback = "Request failed") =>
  e instanceof Error ? e.message : fallback;
