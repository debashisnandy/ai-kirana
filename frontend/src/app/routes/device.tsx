import { PageHead } from "@/components/page-head/page-head";
import { ChunkRow } from "@/features/device/components/chunk-row";
import { useRecorder } from "@/features/device/hooks/use-recorder";
import { CHUNK_TARGET_SEC } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";

export function DeviceRoute() {
  const { t } = useLanguage();
  const {
    recording: rec,
    open,
    setOpen,
    chunks,
    error: err,
    status,
    start,
    stop,
  } = useRecorder();
  return (
    <div className="device-simulator">
      <PageHead title={t("device.title")} sub={t("device.sub")} />
      <div className="device-simulator__stage">
        <span className={`status-pill status-pill--${status}`}>
          {status === "recording"
            ? "● Recording"
            : status === "uploading"
              ? "↑ Uploading"
              : "○ Idle"}
        </span>
        <div
          className={"mic-orb mic-orb--lg" + (rec ? " mic-orb--recording" : "")}
          aria-hidden="true"
        >
          {rec ? "🎙️" : "🎤"}
        </div>
        <div
          className={"waveform" + (rec ? " waveform--live" : "")}
          style={{ justifyContent: "center", margin: "6px 0 10px" }}
          aria-hidden="true"
        >
          {Array.from({ length: 32 }, (_, i) => (
            <span
              key={i}
              className="waveform__bar"
              style={{
                animationDelay: `${(i % 8) * 80}ms`,
                height: rec ? undefined : `${10 + ((i * 7) % 18)}px`,
              }}
            />
          ))}
        </div>
        <h2>{open ? t("device.shopOpen") : t("device.shopClosed")}</h2>
        <label style={{ fontWeight: 700 }}>
          <input
            type="checkbox"
            checked={open}
            onChange={(e) => {
              setOpen(e.target.checked);
            }}
          />{" "}
          {t("device.toggle")}
        </label>
        <div
          style={{
            display: "flex",
            gap: 10,
            justifyContent: "center",
            marginTop: 16,
            flexWrap: "wrap",
          }}
        >
          {!rec ? (
            <button className="btn" onClick={start}>
              ● {t("device.start")}
            </button>
          ) : (
            <button className="btn btn--danger" onClick={stop}>
              ■ {t("device.stop")}
            </button>
          )}
          <span className="badge">
            {t("device.chunksEvery", { sec: CHUNK_TARGET_SEC })}
          </span>
        </div>
        {err && (
          <p
            className="badge badge--red"
            style={{ display: "block", padding: 10, marginTop: 12 }}
          >
            {err}
          </p>
        )}
        <p style={{ color: "#9aa7b4", fontSize: 13 }}>
          {t("device.audioNote")}
        </p>
      </div>
      <h3>
        {t("device.chunks")} ({chunks.length})
      </h3>
      <div className="grid">
        {chunks.length === 0 && (
          <div className="card">{t("device.noChunks")}</div>
        )}
        {chunks.map((c) => (
          <ChunkRow key={c.id} chunk={c} />
        ))}
      </div>
    </div>
  );
}
