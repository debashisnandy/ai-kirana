import { useAudioPlayer, useAudioPlayerStatus } from "expo-audio";
import React, { useEffect, useRef, useState } from "react";
import { Text, View } from "react-native";
import { Button } from "../../components/ui/Button";
import { font, scriptOf } from "../../design/fonts";
import { border, color, fs, radius, space } from "../../design/tokens";
import { translate } from "../../lib/i18n";

export interface Evidence {
  lineIds: string[];
  words: string;
  startSec: number | null;
  endSec: number | null;
  audioUrl: string | null;
}

/** Creates a player only after Play. Unmounting the player releases the signed source. */
function SpanPlayer({
  url,
  start,
  end,
  onFinish,
}: {
  url: string;
  start: number;
  end: number;
  onFinish: (failed?: boolean) => void;
}) {
  const player = useAudioPlayer(`${url}#t=${start},${end}`, {
    updateInterval: 50,
  });
  const status = useAudioPlayerStatus(player);
  const started = useRef(false);
  useEffect(() => {
    if (!status.isLoaded) {
      const timeout = setTimeout(() => onFinish(true), 12000);
      return () => clearTimeout(timeout);
    }
    let cancelled = false;
    void player
      .seekTo(start, 0, 0)
      .then(() => {
        if (!cancelled) {
          started.current = true;
          player.play();
        }
      })
      .catch(() => {
        if (!cancelled) onFinish(true);
      });
    return () => {
      cancelled = true;
    };
  }, [onFinish, player, start, status.isLoaded]);
  useEffect(() => {
    if (
      started.current &&
      (status.currentTime >= end ||
        status.didJustFinish ||
        status.playbackState === "error")
    ) {
      player.pause();
      onFinish(status.playbackState === "error");
    }
  }, [
    end,
    onFinish,
    player,
    status.currentTime,
    status.didJustFinish,
    status.playbackState,
  ]);
  return null;
}

export function EvidenceAudio({
  evidence,
  lang,
  refresh,
}: {
  evidence: Evidence;
  lang: string;
  refresh?: () => Promise<Evidence | undefined>;
}) {
  const [url, setUrl] = useState<string>();
  const [failed, setFailed] = useState(false);
  const [loading, setLoading] = useState(false);
  const finish = React.useCallback((error = false) => {
    setUrl(undefined);
    setFailed(error);
  }, []);
  const { startSec, endSec } = evidence;
  const hasTime =
    startSec !== null && endSec !== null && startSec >= 0 && endSec > startSec;
  const seconds = new Intl.NumberFormat(lang, { maximumFractionDigits: 2 });
  const script = scriptOf(evidence.words);
  const t = (key: string, values?: Record<string, string>) =>
    translate(lang, key, values);
  async function toggle() {
    if (url) {
      finish();
      return;
    }
    setLoading(true);
    try {
      const next =
        failed && refresh ? (await refresh())?.audioUrl : evidence.audioUrl;
      if (next) {
        setFailed(false);
        setUrl(next);
      } else finish(true);
    } catch {
      finish(true);
    } finally {
      setLoading(false);
    }
  }
  return (
    <View
      style={{
        gap: space[2],
        borderWidth: border.w,
        borderRadius: radius.md,
        borderColor: color.border,
        padding: space[3],
      }}
    >
      <Text
        style={{
          fontSize: fs[14],
          fontFamily: font("body", 700),
          color: color.text,
        }}
      >
        {t("review.evidence")}
      </Text>
      <Text
        style={{
          fontSize: fs[14],
          fontFamily: font(script === "latin" ? "body" : "indic", 400, script),
          color: color.text,
        }}
      >
        {evidence.words}
      </Text>
      <Text style={{ fontSize: fs[13], color: color.textMuted }}>
        {evidence.lineIds.join(", ")}
        {hasTime
          ? ` · ${t("review.time", { start: seconds.format(startSec), end: seconds.format(endSec) })}`
          : ""}
      </Text>
      {hasTime && evidence.audioUrl ? (
        <Button
          size="sm"
          variant="secondary"
          loading={loading}
          label={t(url ? "review.stopAudio" : "review.playAudio")}
          onPress={() => void toggle()}
        />
      ) : null}
      {hasTime && url ? (
        <SpanPlayer url={url} start={startSec} end={endSec} onFinish={finish} />
      ) : null}
      {failed ? (
        <Text
          accessibilityLiveRegion="polite"
          style={{ fontSize: fs[13], color: color.text }}
        >
          {t("review.audioFailed")}
        </Text>
      ) : null}
    </View>
  );
}
