import { useCallback } from "react";
import { gql, OPS, uploadChunk, type UploadStep } from "@/lib/api";
import { useSession } from "@/lib/session/session-context";
import type { ChunkItem } from "@/lib/types";

const registrations = new Map<string, Promise<string>>();

/** Reuse this browser's gateway device across reloads and concurrent chunks. */
function getDevice(shopId: string, token: string | null): Promise<string> {
  const pending = registrations.get(shopId);
  if (pending) return pending;
  const registration = (async () => {
    const key = "galla-recorder-id";
    const install = localStorage.getItem(key) ?? crypto.randomUUID();
    localStorage.setItem(key, install);
    const label = `Web recorder ${install}`;
    const { devices } = await gql<{ devices: { id: string; label: string }[] }>(
      OPS.devices,
      { shopId },
      token,
    );
    const existing = devices.find((device) => device.label === label);
    if (existing) return existing.id;
    const { registerDevice } = await gql<{ registerDevice: { id: string } }>(
      OPS.registerDevice,
      { shopId, label },
      token,
    );
    return registerDevice.id;
  })().finally(() => registrations.delete(shopId));
  registrations.set(shopId, registration);
  return registration;
}

/** Stores one recorded chunk using the session that recorded it. */
export function useUploadChunk() {
  const { shop } = useSession();
  return useCallback(
    async (
      blob: Blob,
      item: ChunkItem,
      token: string | null,
      onStep?: (step: UploadStep) => void,
    ) => {
      try {
        onStep?.("create");
        const deviceId = await getDevice(shop.id, token);
        return await uploadChunk(
          blob,
          {
            deviceId,
            shopId: shop.id,
            chunkSeq: item.seq,
            clientChunkId: item.id,
            startedAt: item.startedAt,
            durationSec: item.durationSec,
          },
          token,
          onStep,
        );
      } catch (error) {
        return {
          ok: false,
          error: error instanceof Error ? error.message : undefined,
        };
      }
    },
    [shop.id],
  );
}
