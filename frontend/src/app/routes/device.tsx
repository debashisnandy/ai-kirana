import { Link } from "@/components/link/link";
import { useId } from "react";
import { PageHeader } from "@/components/page-header/page-header";
import { Button } from "@/components/ui/button/button";
import { EmptyState } from "@/components/ui/empty-state/empty-state";
import { Ledger } from "@/components/ui/ledger/ledger";
import { Sticker, type StickerTone } from "@/components/ui/sticker/sticker";
import { Waveform } from "@/components/ui/waveform/waveform";
import { ChunkRow } from "@/features/device/components/chunk-row";
import { useRecorder } from "@/features/device/hooks/use-recorder";
import { CHUNK_TARGET_SEC } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import s from "./device.module.scss";

const STATUS_TONE: Record<string, StickerTone> = {
  recording: "danger",
  uploading: "info",
  idle: "neutral",
};

export function DeviceRoute() {
  const { t } = useLanguage();
  const { recording, open, setOpen, chunks, status, start, stop } =
    useRecorder();
  const switchId = useId();
  const micId = useId();
  const chunksId = useId();
  return (
    <div className={s.device}>
      <PageHeader title={t("device.title")} sub={t("device.sub")}>
        {/* Announced when it changes: recording, uploading, idle. */}
        <span role="status">
          <Sticker tone={STATUS_TONE[status]}>
            {t(`device.status.${status}`)}
          </Sticker>
        </span>
      </PageHeader>
      <Link to="/dashboard/transcripts">{t("nav.transcripts")}</Link>
      <div className={s.device__cols}>
        <section className={s.device__mic} aria-labelledby={micId}>
          <h2 id={micId} className={s.device__title}>
            {open ? t("device.shopOpen") : t("device.shopClosed")}
          </h2>
          {/* Moves only while the microphone is on (§6.3). */}
          <Waveform bars={32} active={recording} />
          <label htmlFor={switchId} className={s.device__switch}>
            <input
              id={switchId}
              type="checkbox"
              checked={open}
              onChange={(e) => setOpen(e.target.checked)}
            />
            {t("device.toggle")}
          </label>
          {recording ? (
            <Button variant="danger" icon="close" block onClick={stop}>
              {t("device.stop")}
            </Button>
          ) : (
            <Button icon="mic" block onClick={start}>
              {t("device.start")}
            </Button>
          )}
          <p className={s.device__note}>
            {t("device.chunksEvery", { sec: CHUNK_TARGET_SEC })}
          </p>
          <p className={s.device__note}>{t("device.audioNote")}</p>
        </section>
        <section className={s.device__chunks} aria-labelledby={chunksId}>
          <h2 id={chunksId} className={s.device__title}>
            {t("device.chunks")} ({chunks.length})
          </h2>
          {chunks.length === 0 ? (
            <EmptyState icon="mic" title={t("device.noChunks")} />
          ) : (
            <Ledger label={t("device.chunks")}>
              {chunks.map((c) => (
                <Ledger.Row key={c.id} entryId={c.id} margin={`#${c.seq}`}>
                  <ChunkRow chunk={c} />
                </Ledger.Row>
              ))}
            </Ledger>
          )}
        </section>
      </div>
    </div>
  );
}
