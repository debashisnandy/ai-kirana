import { memo } from "react";
import { Sticker, type StickerTone } from "@/components/ui/sticker/sticker";
import { shopTime } from "@/lib/dates";
import { formatBytes, formatDurationSec } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import type { ChunkItem } from "@/lib/types";
import s from "./chunk-row.module.scss";

const TONES: Record<ChunkItem["status"], StickerTone> = {
  recording: "danger",
  queued: "neutral",
  uploading: "info",
  uploaded: "ok",
  failed: "danger",
};

/** One recorded chunk: when, how long, how big, and whether the server has it. */
export const ChunkRow = memo(function ChunkRow({
  chunk,
}: {
  chunk: ChunkItem;
}) {
  const { t, lang } = useLanguage();
  const { shop } = useSession();
  return (
    <div className={s["chunk-row"]}>
      <span className={s["chunk-row__facts"]}>
        {shopTime(chunk.startedAt, shop.timezone, lang)} ·{" "}
        {formatDurationSec(chunk.durationSec)} · {formatBytes(chunk.size)}
      </span>
      <Sticker tone={TONES[chunk.status]}>
        {chunk.status === "uploading" && chunk.uploadStep
          ? t(`upload.${chunk.uploadStep}`)
          : t(`device.chunk.${chunk.status}`)}
      </Sticker>
    </div>
  );
});
