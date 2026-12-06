/** Builds the shared transport and resolves queued install IDs through the gateway. */
import { createApiClient, OPS, type ApiClient } from "./api";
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
  async resolveUploadDevice({ shopId, deviceId }, gql) {
    const label = `Mobile recorder ${deviceId}`;
    const { devices } = await gql<{ devices: { id: string; label: string }[] }>(
      OPS.devices,
      { shopId },
    );
    // Queued chunks keep their original install id, even across an app upgrade.
    const existing = devices.find(
      (device) => device.id === deviceId || device.label === label,
    );
    if (existing) return existing.id;
    const { registerDevice } = await gql<{ registerDevice: { id: string } }>(
      OPS.registerDevice,
      { shopId, label },
    );
    return registerDevice.id;
  },
});
