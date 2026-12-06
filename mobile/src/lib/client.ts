/**
 * ApiClient singleton. Responsibility: build the one fetch client from
 * config + SecureStore token store. Must never: read env (config owns it)
 * or keep a second client with different auth behaviour.
 */
import { Platform } from "react-native";

import { createApiClient, type ApiClient } from "./api";
import { emitUnauthenticated } from "./authEvents";
import { config } from "./config";
import { createTokenStore, secureStorage } from "./storage";

/** Shared token store (SecureStore on native). */
export const tokenStore = createTokenStore(secureStorage);

/** Shared API client for the whole app. */
export const api: ApiClient = createApiClient({
  baseUrl: config.apiUrl,
  tokenStore,
  onUnauthenticated: emitUnauthenticated,
  binaryPart: Platform.OS === "web" ? "blob" : "bytes",
});
