import { useCallback } from "react";
import { uploadChunk } from "@/lib/api";
import { useSession } from "@/lib/session/session-context";
import type { ChunkItem } from "@/lib/types";

/**
 * Stores one recorded chunk as the owner who recorded it. Resolves with the failure;
 * it never rejects.
 */
export function useUploadChunk() {
  const { shop } = useSession();
  return useCallback(
    (blob: Blob, item: ChunkItem, token: string | null) =>
      uploadChunk(
        blob,
        {
          deviceId: "device-1",
          shopId: shop.id,
          chunkSeq: item.seq,
          startedAt: item.startedAt,
          durationSec: item.durationSec,
        },
        token,
      ),
    [shop.id],
  );
}
