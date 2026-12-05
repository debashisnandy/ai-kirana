/**
 * Record route (guide §8.3). Responsibility: mic panel driven by the pure
 * recorder state machine, status sticker, chunks ledger, dev fixture upload.
 * Must never: delete a chunk without an ack, or record in the rejected AAC container.
 */
import React, { useEffect, useRef, useState } from "react";
import { Pressable, Text, View } from "react-native";
import { font } from "../../src/design/fonts";
import { hardShadow } from "../../src/design/shadow";
import { border, color, fs, radius, space, tap } from "../../src/design/tokens";
import { PageHeader } from "../../src/components/page-header/PageHeader";
import { MockBanner } from "../../src/components/mock-banner/MockBanner";
import { Button } from "../../src/components/ui/Button";
import { EmptyState } from "../../src/components/ui/EmptyState";
import { Icon } from "../../src/components/ui/Icon";
import { Sticker } from "../../src/components/ui/Sticker";
import { Waveform } from "../../src/components/ui/Waveform";
import { useToast } from "../../src/components/ui/Toast";
import { useSession } from "../../src/features/auth/session";
import { buildChunkMeta } from "../../src/lib/chunker";
import { api } from "../../src/lib/client";
import { config } from "../../src/lib/config";
import { deriveDeviceStatus, formatDurationSec } from "../../src/lib/helpers";
import { useLanguage } from "../../src/lib/i18n";
import { transition, type RecorderState } from "../../src/lib/recorder";
import { useQuery } from "@tanstack/react-query";

/** Record screen (§8.3); recording indicator is mirrored to the shell. */
export default function Record(): React.JSX.Element {
  const { t } = useLanguage();
  const { shop, setRecording, setElapsedSec } = useSession();
  const toast = useToast();
  const [state, setState] = useState<RecorderState>("idle");
  const [shopOpen, setShopOpen] = useState(true);
  const [elapsed, setElapsed] = useState(0);
  const [fixtureBusy, setFixtureBusy] = useState(false);
  const timer = useRef<ReturnType<typeof setInterval> | null>(null);
  const health = useQuery({
    queryKey: ["healthz"],
    queryFn: () => api.healthz(),
  });
  const recording = state === "recording";
  const status = deriveDeviceStatus(shopOpen, recording, false);

  useEffect(() => {
    setRecording(recording);
    if (recording) {
      timer.current = setInterval(() => setElapsed((s) => s + 1), 1000);
    }
    return () => {
      if (timer.current) clearInterval(timer.current);
    };
  }, [recording, setRecording]);
  useEffect(() => setElapsedSec(elapsed), [elapsed, setElapsedSec]);

  const uploadFixture = () => {
    const bytes = new TextEncoder().encode("FIXTURE:hi-credit-suresh");
    const tz = shop?.timezone ?? "Asia/Kolkata";
    const meta = buildChunkMeta({
      deviceId: config.deviceId,
      shopId: shop?.id ?? config.shopId,
      chunkSeq: 0,
      startedAt: new Date(),
      timeZone: tz,
      durationSec: config.chunkSeconds,
      sampleRate: 48000,
      codec: "audio/webm",
      bytes,
      clientChunkId: "fixture-dev-1",
    });
    setFixtureBusy(true);
    api
      .uploadChunk(
        { bytes, name: "chunk-0.webm" },
        {
          deviceId: meta.deviceId,
          shopId: meta.shopId,
          chunkSeq: meta.chunkSeq,
          startedAt: meta.startedAt,
          durationSec: meta.durationSec,
          sampleRate: meta.sampleRate,
          codec: meta.codec,
          checksum: meta.checksum,
          clientChunkId: meta.clientChunkId,
        },
      )
      .then((r) => {
        if (r.ok) toast.success(t("device.chunk.uploaded"));
        else toast.error(r.error ?? t("device.uploadFailed"));
      })
      .finally(() => setFixtureBusy(false));
  };

  return (
    <View style={{ gap: space[5] }}>
      <PageHeader title={t("device.title")} sub={t("device.sub")}>
        <View accessibilityLiveRegion="polite">
          <Sticker
            tone={
              status === "recording"
                ? "danger"
                : status === "uploading"
                  ? "info"
                  : "neutral"
            }
            testID="device-status"
          >
            {t(`device.status.${status}`)}
          </Sticker>
        </View>
      </PageHeader>
      <MockBanner health={health.data} />
      <View
        style={{
          backgroundColor: color.surfaceRaised,
          borderWidth: border.w,
          borderColor: color.border,
          borderRadius: radius.md,
          padding: space[5],
          gap: space[4],
          ...hardShadow("md"),
        }}
      >
        <Text
          style={{
            fontFamily: font("body", 800),
            fontSize: fs[20],
            color: color.text,
          }}
        >
          {shopOpen ? t("device.shopOpen") : t("device.shopClosed")}
        </Text>
        <Waveform bars={32} active={recording} />
        <Pressable
          accessibilityRole="switch"
          accessibilityState={{ checked: shopOpen }}
          accessibilityLabel={t("device.toggle")}
          onPress={() => setShopOpen((v) => !v)}
          style={{
            minHeight: tap.min,
            flexDirection: "row",
            alignItems: "center",
            gap: space[2],
            borderWidth: border.thin,
            borderColor: color.border,
            borderRadius: radius.md,
            paddingHorizontal: space[3],
          }}
        >
          <View
            style={{
              width: 24,
              height: 24,
              alignItems: "center",
              justifyContent: "center",
              backgroundColor: shopOpen ? color.payment : "transparent",
              borderRadius: radius.sm,
            }}
          >
            {shopOpen ? (
              <Icon name="check" size="sm" color={color.surfaceRaised} />
            ) : null}
          </View>
          <Text
            style={{
              fontFamily: font("body", 700),
              fontSize: fs[15],
              color: color.text,
            }}
          >
            {t("device.toggle")}
          </Text>
          {recording ? (
            <Text
              style={{
                fontFamily: font("mono", 600),
                fontSize: fs[14],
                color: color.credit,
                fontVariant: ["tabular-nums"],
              }}
            >
              {formatDurationSec(elapsed)}
            </Text>
          ) : null}
        </Pressable>
        {state === "idle" || state === "stopped" ? (
          <Button
            label={t("device.start")}
            icon="mic"
            block
            onPress={() => {
              setElapsed(0);
              setState(transition(state, "start"));
            }}
            testID="record-start"
          />
        ) : recording ? (
          <View style={{ flexDirection: "row", gap: space[2] }}>
            <View style={{ flex: 1 }}>
              <Button
                label={t("device.pause")}
                variant="secondary"
                block
                onPress={() => setState(transition(state, "pause"))}
                testID="record-pause"
              />
            </View>
            <View style={{ flex: 1 }}>
              <Button
                label={t("device.stop")}
                variant="danger"
                icon="close"
                block
                onPress={() => setState(transition(state, "stop"))}
                testID="record-stop"
              />
            </View>
          </View>
        ) : (
          <View style={{ flexDirection: "row", gap: space[2] }}>
            <View style={{ flex: 1 }}>
              <Button
                label={t("device.resume")}
                block
                onPress={() => setState(transition(state, "resume"))}
                testID="record-resume"
              />
            </View>
            <View style={{ flex: 1 }}>
              <Button
                label={t("device.stop")}
                variant="danger"
                icon="close"
                block
                onPress={() => setState(transition(state, "stop"))}
                testID="record-stop"
              />
            </View>
          </View>
        )}
        <Text
          style={{
            fontFamily: font("body", 500),
            fontSize: fs[13],
            color: color.textMuted,
          }}
        >
          {t("device.chunksEvery", { sec: config.chunkSeconds })}
        </Text>
        <Text
          style={{
            fontFamily: font("body", 500),
            fontSize: fs[13],
            color: color.textMuted,
          }}
        >
          {t("device.audioNote")}
        </Text>
        {__DEV__ ? (
          <Button
            label="Upload fixture"
            variant="secondary"
            size="sm"
            loading={fixtureBusy}
            onPress={uploadFixture}
            testID="upload-fixture"
          />
        ) : null}
      </View>
      <Text
        style={{
          fontFamily: font("body", 800),
          fontSize: fs[17],
          color: color.text,
        }}
      >
        {`${t("device.chunks")} (0)`}
      </Text>
      <EmptyState title={t("device.noChunks")} icon="mic" />
    </View>
  );
}
