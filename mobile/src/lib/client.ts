/**
 * ApiClient singleton. Responsibility: build the one fetch client from
 * config + SecureStore token store. Must never: read env (config owns it)
 * or keep a second client with different auth behaviour.
 */
import { createApiClient, type ApiClient } from "./api";
import { config } from "./config";
import { createTokenStore, secureStorage } from "./storage";

/** Shared token store (SecureStore on native). */
export const tokenStore = createTokenStore(secureStorage);

/** Shared API client for the whole app. */
export const api: ApiClient = createApiClient({
  baseUrl: config.apiUrl,
  tokenStore,
});
