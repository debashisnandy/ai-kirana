/**
 * Review actions. Responsibility: confirm/dismiss mutations with the exact
 * contract variables. Must never: send a kind other than KHATA, or drop a
 * row on failure (callers keep it and toast the server message).
 */
import type { ApiClient } from "../../lib/api";
import { OPS } from "../../lib/operations";

/** Confirm one extraction. Throws ApiError on failure. */
export async function confirmExtraction(
  api: ApiClient,
  id: string,
): Promise<unknown> {
  return api.gql(OPS.confirm, { id, kind: "KHATA" });
}

/** Dismiss one extraction (call only after the owner confirms). Throws on failure. */
export async function dismissExtraction(
  api: ApiClient,
  id: string,
): Promise<unknown> {
  return api.gql(OPS.dismiss, { id, kind: "KHATA" });
}
