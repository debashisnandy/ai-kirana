/**
 * Record route (guide §4 W3). Responsibility: mic panel driven by the
 * real recorder session, status sticker from deriveDeviceStatus, the
 * chunk Ledger from queue.snapshot(), and the __DEV__ fixture button
 * through the same queue path.
 * Must never: delete a chunk without an ack, record while the shop
 * switch is off, hard-code a chunk seq or clientChunkId, or record in
 * the rejected AAC container.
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
import { Ledger } from "../../src/components/ui/Ledger";
import { Notice } from "../../src/components/ui/Notice";
import { Sticker, type StickerTone } from "../../src/components/ui/Sticker";
import { Waveform } from "../../src/components/ui/Waveform";
import { useSession } from "../../src/features/auth/session";
import {
  isMicDeniedError,
  useRecorderSession,
} from "../../src/features/recorder/useRecorderSession";
import { config } from "../../src/lib/config";
import {
  deriveDeviceStatus,
  formatBytes,
  formatDurationSec,
} from "../../src/lib/helpers";
import { useLanguage } from "../../src/lib/i18n";
import type { QueueEntryState } from "../../src/lib/uploadQueue";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../src/lib/client";

const CHUNK_TONES: Record<QueueEntryState, StickerTone> = {
  queued: "neutral",
  uploading: "info",
  uploaded: "ok",
  failed: "danger",
};

/** Record screen (guide §4 W3); recording indicator mirrors to the shell. */
export default function Record(): React.JSX.Element {
  const { t } = useLanguage();
  const { setRecording, setElapsedSec } = useSession();
  const session = useRecorderSession();
  const [elapsed, setElapsed] = useState(0);
  const [fixtureBusy, setFixtureBusy] = useState(false);
  const timer = useRef<ReturnType<typeof setInterval> | null>(null);
  const health = useQuery({
    queryKey: ["healthz"],
    queryFn: () => api.healthz(),
  });
  const state = session.recorderState;
  const recording = state === "recording";
  const status = deriveDeviceStatus(
    session.shopOpen,
    recording,
    session.hasPending,
  );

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

  const onStart = (): void => {
    setElapsed(0);
    void session.start();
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
      {session.recorderError ? (
        <Notice tone="error" testID="record-error">
          {isMicDeniedError(session.recorderError)
            ? t("device.micDenied")
            : t("device.recorderFailed")}
        </Notice>
      ) : null}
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
          {session.shopOpen ? t("device.shopOpen") : t("device.shopClosed")}
        </Text>
        <Waveform bars={32} active={recording} />
        <Pressable
          accessibilityRole="switch"
          accessibilityState={{ checked: session.shopOpen }}
          accessibilityLabel={t("device.toggle")}
          onPress={() => void session.setShopOpen(!session.shopOpen)}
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
              backgroundColor: session.shopOpen ? color.payment : "transparent",
              borderRadius: radius.sm,
            }}
          >
            {session.shopOpen ? (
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
            disabled={!session.shopOpen}
            onPress={onStart}
            testID="record-start"
          />
        ) : recording ? (
          <View style={{ flexDirection: "row", gap: space[2] }}>
            <View style={{ flex: 1 }}>
              <Button
                label={t("device.pause")}
                variant="secondary"
                block
                onPress={() => void session.pause()}
                testID="record-pause"
              />
            </View>
            <View style={{ flex: 1 }}>
              <Button
                label={t("device.stop")}
                variant="danger"
                icon="close"
                block
                onPress={() => void session.stop()}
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
                onPress={() => void session.resume()}
                testID="record-resume"
              />
            </View>
            <View style={{ flex: 1 }}>
              <Button
                label={t("device.stop")}
                variant="danger"
                icon="close"
                block
                onPress={() => void session.stop()}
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
            onPress={() => {
              setFixtureBusy(true);
              void session
                .uploadFixture()
                .catch(() => undefined)
                .finally(() => setFixtureBusy(false));
            }}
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
        {`${t("device.chunks")} (${session.entries.length})`}
      </Text>
      {session.entries.length === 0 ? (
        <EmptyState title={t("device.noChunks")} icon="mic" />
      ) : (
        <Ledger label={t("device.chunks")}>
          {session.entries.map((entry) => {
            const size = session.byteSize(entry.id);
            return (
              <Ledger.Row
                key={entry.id}
                margin={`#${entry.seq}`}
                testID={`chunk-row-${entry.seq}`}
              >
                <View
                  style={{
                    flexDirection: "row",
                    alignItems: "center",
                    justifyContent: "space-between",
                    gap: space[2],
                  }}
                >
                  <Text
                    style={{
                      fontFamily: font("mono", 600),
                      fontSize: fs[14],
                      color: color.text,
                      fontVariant: ["tabular-nums"],
                    }}
                  >
                    {size === undefined
                      ? formatDurationSec(entry.meta.durationSec)
                      : `${formatDurationSec(entry.meta.durationSec)} · ${formatBytes(size)}`}
                  </Text>
                  <Sticker tone={CHUNK_TONES[entry.state]}>
                    {t(`device.chunk.${entry.state}`)}
                  </Sticker>
                </View>
                {entry.state === "failed" ? (
                  <View style={{ gap: space[2] }}>
                    {entry.lastError ? (
                      <Text
                        style={{
                          fontFamily: font("body", 500),
                          fontSize: fs[13],
                          color: color.credit,
                        }}
                      >
                        {entry.lastError}
                      </Text>
                    ) : null}
                    <Button
                      label={t("common.retry")}
                      variant="secondary"
                      size="sm"
                      onPress={() => void session.retry(entry.id)}
                      testID={`chunk-retry-${entry.seq}`}
                    />
                  </View>
                ) : null}
              </Ledger.Row>
            );
          })}
        </Ledger>
      )}
    </View>
  );
}
