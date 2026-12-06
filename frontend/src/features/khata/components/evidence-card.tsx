import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button/button";
import { useLanguage } from "@/lib/i18n";
import type { EvidenceSpan } from "@/lib/types";
import s from "./review-details.module.scss";

/** Limit playback to the cited interval, even in browsers that ignore media fragments. */
export function EvidenceCard({
  evidence,
  refresh,
}: {
  evidence: EvidenceSpan;
  refresh: () => Promise<EvidenceSpan | undefined>;
}) {
  const { t, lang } = useLanguage();
  const [state, setState] = useState<"idle" | "loading" | "playing" | "failed">(
    "idle",
  );
  const player = useRef<HTMLAudioElement | null>(null);
  const cancel = useRef<(() => void) | null>(null);
  useEffect(() => () => cancel.current?.(), []);
  const { startSec, endSec } = evidence;
  const hasTime =
    startSec !== null && endSec !== null && startSec >= 0 && endSec > startSec;
  const seconds = new Intl.NumberFormat(lang, { maximumFractionDigits: 2 });

  async function play() {
    if (!hasTime || !evidence.audioUrl) return;
    let stopped = false;
    cancel.current = () => {
      stopped = true;
      const audio = player.current;
      player.current = null;
      if (audio) {
        audio.pause();
        audio.removeAttribute("src");
        audio.load();
      }
    };
    setState("loading");
    try {
      const url =
        state === "failed" ? (await refresh())?.audioUrl : evidence.audioUrl;
      if (stopped) return;
      if (!url) throw new Error();
      const audio = new Audio();
      player.current = audio;
      function finish(failed = false) {
        if (stopped) return;
        cancel.current?.();
        setState(failed ? "failed" : "idle");
      }
      audio.addEventListener("loadedmetadata", () => {
        if (!stopped) audio.currentTime = startSec!;
      });
      audio.addEventListener("timeupdate", () => {
        if (audio.currentTime >= endSec!) finish();
      });
      audio.addEventListener("ended", () => finish());
      audio.addEventListener("error", () => finish(true));
      // Assign the URL on play, so signed audio never loads while reading the ledger.
      audio.src = `${url}#t=${startSec},${endSec}`;
      await audio.play();
      if (!stopped) setState("playing");
    } catch {
      if (!stopped) {
        cancel.current?.();
        setState("failed");
      }
    }
  }
  return (
    <figure className={s["review-details__evidence"]}>
      <figcaption>{t("review.evidence")}</figcaption>
      <blockquote dir="auto">{evidence.words}</blockquote>
      <small>
        {evidence.lineIds.join(", ")}
        {hasTime
          ? ` · ${t("review.time", { start: seconds.format(startSec), end: seconds.format(endSec) })}`
          : ""}
      </small>
      {hasTime && evidence.audioUrl ? (
        <div>
          <Button
            size="sm"
            variant="secondary"
            loading={state === "loading"}
            icon={state === "playing" ? undefined : "play"}
            onClick={() => {
              if (state === "playing") {
                cancel.current?.();
                setState("idle");
              } else void play();
            }}
          >
            {t(state === "playing" ? "review.stopAudio" : "review.playAudio")}
          </Button>
        </div>
      ) : null}
      {state === "failed" ? (
        <small role="alert">{t("review.audioFailed")}</small>
      ) : null}
    </figure>
  );
}
