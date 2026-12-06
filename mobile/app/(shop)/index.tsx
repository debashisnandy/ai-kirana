/**
 * Today route (guide §8.2). Responsibility: KPI grid, today's khata ledger,
 * score, restock, feedback. Must never: show demo data on failure.
 */
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "expo-router";
import React, { useCallback, useState } from "react";
import { Pressable, Text, View } from "react-native";
import { DECORATIVE } from "../../src/design/decorative";
import { font } from "../../src/design/fonts";
import { border, color, fs, radius, space } from "../../src/design/tokens";
import { PageHeader } from "../../src/components/page-header/PageHeader";
import { MockBanner } from "../../src/components/mock-banner/MockBanner";
import { Notice } from "../../src/components/ui/Notice";
import { useToast } from "../../src/components/ui/Toast";
import { ScoreBadge } from "../../src/components/ui/ScoreBadge";
import { Skeleton } from "../../src/components/ui/Skeleton";
import { Stamp } from "../../src/components/ui/Stamp";
import { Stat } from "../../src/components/ui/Stat";
import { useSession } from "../../src/features/auth/session";
import { FailedJobNotice } from "../../src/features/dashboard/FailedJobNotice";
import { processingKey } from "../../src/features/processing/status";
import { runProcessNow } from "../../src/features/processing/processNow";
import { api } from "../../src/lib/client";
import { shopDate } from "../../src/lib/dates";
import { formatINR } from "../../src/lib/helpers";
import { useLanguage } from "../../src/lib/i18n";
import { OPS } from "../../src/lib/operations";

interface DashData {
  dashboard: {
    totalKhataGivenToday: number;
    totalRecoveredToday: number;
    openDuesCount: number;
    needsReviewCount: number;
    improvementScore: number | null;
    topDemand: { itemName: string; count: number }[];
    latestFeedback: { text: string; sentiment: string }[];
    lastJob: { state: string } | null;
  };
}

/**
 * Empty-state rule for the Today's khata card (W6, R7). Contract: the
 * "No khata entries yet today" sentence is honest only when the
 * 12-dashboard call reports both no khata given today and nothing
 * waiting for review; any other combination must show the figures.
 * Errors: none. Side effects: none.
 */
export function shouldShowNoKhataToday(
  totalKhataGivenToday: number,
  needsReviewCount: number,
): boolean {
  return totalKhataGivenToday === 0 && needsReviewCount === 0;
}

/** Today screen (§8.2). */
export default function Today(): React.JSX.Element {
  const { t } = useLanguage();
  const { shop } = useSession();
  const router = useRouter();
  const toast = useToast();
  const qc = useQueryClient();
  const [retryBusy, setRetryBusy] = useState(false);
  const shopId = shop?.id ?? "";
  const tz = shop?.timezone ?? "Asia/Kolkata";
  const date = shopDate(tz).iso;
  // FAILED-job Retry runs Process Now (guide §8.2), not a refetch: only
  // triggerProcessing can move a FAILED job; result via toast, DONE
  // invalidates dashboard/review/dues like the header button (§8.3).
  const onRetry = useCallback(() => {
    setRetryBusy(true);
    void runProcessNow({
      api,
      shopId,
      date,
      onAccepted: (job) => qc.setQueryData(processingKey(shopId, date), job),
      pendingMessage: t("process.pendingUpload"),
      resultMessage: (r) =>
        t("process.result", {
          state: r.triggerProcessing.stage
            ? t(`stage.${r.triggerProcessing.stage}`)
            : r.triggerProcessing.state,
          message: r.triggerProcessing.message ?? "",
        }),
      failedMessage: (error) => t("process.failed", { error }),
      toast,
      invalidateOnDone: () => {
        void qc.invalidateQueries({ queryKey: ["dashboard"] });
        void qc.invalidateQueries({ queryKey: ["review"] });
        void qc.invalidateQueries({ queryKey: ["dues"] });
      },
    }).finally(() => setRetryBusy(false));
  }, [shopId, date, t, toast, qc]);
  const health = useQuery({
    queryKey: ["healthz"],
    queryFn: () => api.healthz(),
  });
  const q = useQuery({
    queryKey: ["dashboard", shopId, date],
    queryFn: () => api.gql<DashData>(OPS.dashboard, { shopId, date }),
    enabled: shopId !== "",
  });
  const d = q.data?.dashboard;
  return (
    <View style={{ gap: space[5] }}>
      <PageHeader title={t("dash.title")} sub={t("dash.sub")}>
        {d?.lastJob?.state === "DONE" ? (
          <Stamp tone="closed">{t("dash.dayClosed")}</Stamp>
        ) : null}
      </PageHeader>
      <MockBanner health={health.data} />
      {q.isError ? (
        <Notice tone="warning" testID="load-failure">
          {t("dash.loadFailed", { error: (q.error as Error).message })}
        </Notice>
      ) : null}
      <FailedJobNotice
        state={d?.lastJob?.state}
        label={t("dash.reportDelayed")}
        retryLabel={t("dash.retry")}
        onRetry={onRetry}
        retryLoading={retryBusy}
      />
      {q.isLoading ? <Skeleton rows={4} label={t("dash.loading")} /> : null}
      {d ? (
        <>
          <View style={{ flexDirection: "row", gap: space[3] }}>
            <Stat
              label={t("dash.khataGiven")}
              value={formatINR(d.totalKhataGivenToday)}
              sub={t("dash.subToday")}
              tone="highlight"
            />
            <Stat
              label={t("dash.recovered")}
              value={formatINR(d.totalRecoveredToday)}
              sub={t("dash.subToday")}
              tone="ok"
            />
          </View>
          <View style={{ flexDirection: "row", gap: space[3] }}>
            <Stat
              label={t("dash.openDues")}
              value={String(d.openDuesCount)}
              sub={t("dash.subCustomers")}
              tone="info"
            />
            <Stat
              label={t("dash.needsReview")}
              value={String(d.needsReviewCount)}
              sub={t("dash.subCheck")}
              tone="attention"
            />
          </View>
          <View
            style={{
              backgroundColor: color.surfaceRaised,
              borderWidth: border.w,
              borderColor: color.border,
              borderRadius: radius.md,
              padding: space[4],
              gap: space[3],
            }}
          >
            <View
              style={{
                flexDirection: "row",
                justifyContent: "space-between",
                alignItems: "center",
              }}
            >
              <Text
                style={{
                  fontFamily: font("body", 800),
                  fontSize: fs[20],
                  color: color.text,
                }}
              >
                {t("dash.todayKhata")}
              </Text>
              <Text
                accessibilityElementsHidden
                importantForAccessibility="no-hide-descendants"
                style={{
                  fontFamily: font("bangla", 400),
                  fontSize: fs[15],
                  color: color.credit,
                }}
              >
                {DECORATIVE.todaysKhata}
              </Text>
            </View>
            <Pressable
              accessibilityRole="link"
              onPress={() => router.push("/(shop)/dues" as never)}
            >
              <Text
                style={{
                  fontFamily: font("body", 700),
                  fontSize: fs[14],
                  color: color.text,
                  textDecorationLine: "underline",
                }}
              >
                {t("dash.openKhata")}
              </Text>
            </Pressable>
            {shouldShowNoKhataToday(
              d.totalKhataGivenToday,
              d.needsReviewCount,
            ) ? (
              <Text
                testID="today-khata-empty"
                style={{
                  fontFamily: font("body", 500),
                  fontSize: fs[14],
                  color: color.textMuted,
                }}
              >
                {t("dash.noKhataToday")}
              </Text>
            ) : (
              <View style={{ gap: space[2] }}>
                <Text
                  testID="today-khata-credit"
                  style={{
                    fontFamily: font("mono", 600),
                    fontSize: fs[14],
                    color: color.text,
                    fontVariant: ["tabular-nums"],
                  }}
                >
                  {t("dash.creditTotal", {
                    amount: formatINR(d.totalKhataGivenToday),
                  })}
                </Text>
                {d.needsReviewCount > 0 ? (
                  <Pressable
                    accessibilityRole="link"
                    testID="today-khata-review-link"
                    onPress={() => router.push("/(shop)/review" as never)}
                  >
                    <Text
                      style={{
                        fontFamily: font("body", 700),
                        fontSize: fs[14],
                        color: color.text,
                        textDecorationLine: "underline",
                      }}
                    >
                      {t("dash.needsReview")}: {d.needsReviewCount}
                    </Text>
                  </Pressable>
                ) : null}
              </View>
            )}
          </View>
          <View
            style={{
              flexDirection: "row",
              alignItems: "center",
              gap: space[4],
            }}
          >
            {d.improvementScore !== null && d.improvementScore !== undefined ? (
              <ScoreBadge score={d.improvementScore} label="/100" />
            ) : null}
            <View style={{ flex: 1, gap: space[1] }}>
              <Text
                style={{
                  fontFamily: font("body", 800),
                  fontSize: fs[17],
                  color: color.text,
                }}
              >
                {t("dash.score")}
              </Text>
              <Text
                style={{
                  fontFamily: font("body", 500),
                  fontSize: fs[14],
                  color: color.textMuted,
                }}
              >
                {d.improvementScore === null || d.improvementScore === undefined
                  ? t("dash.noScore")
                  : t("dash.scoreHelp")}
              </Text>
            </View>
          </View>
          <View style={{ gap: space[2] }}>
            <Text
              style={{
                fontFamily: font("body", 800),
                fontSize: fs[17],
                color: color.text,
              }}
            >
              {t("dash.toRestock")}
            </Text>
            {d.topDemand.length === 0 ? (
              <Text
                style={{
                  fontFamily: font("body", 500),
                  fontSize: fs[14],
                  color: color.textMuted,
                }}
              >
                {t("dash.noDemand")}
              </Text>
            ) : (
              d.topDemand.map((x, i) => (
                <View
                  // Item names can repeat (e.g. different units).
                  key={`${x.itemName}-${i}`}
                  style={{
                    flexDirection: "row",
                    justifyContent: "space-between",
                    alignItems: "center",
                  }}
                >
                  <Text
                    style={{
                      fontFamily: font("body", 600),
                      fontSize: fs[15],
                      color: color.text,
                    }}
                  >
                    {x.itemName}
                  </Text>
                  <View
                    style={{
                      backgroundColor: color.text,
                      borderRadius: radius.sm,
                      paddingVertical: space[1],
                      paddingHorizontal: space[2],
                    }}
                  >
                    <Text
                      style={{
                        fontFamily: font("mono", 600),
                        fontSize: fs[13],
                        color: color.surfaceRaised,
                      }}
                    >
                      {x.count}×
                    </Text>
                  </View>
                </View>
              ))
            )}
          </View>
          <View style={{ gap: space[2] }}>
            <Text
              style={{
                fontFamily: font("body", 800),
                fontSize: fs[17],
                color: color.text,
              }}
            >
              {t("dash.customersSaid")}
            </Text>
            {d.latestFeedback.length === 0 ? (
              <Text
                style={{
                  fontFamily: font("body", 500),
                  fontSize: fs[14],
                  color: color.textMuted,
                }}
              >
                {t("dash.noFeedback")}
              </Text>
            ) : (
              d.latestFeedback.map((f, i) => (
                <View
                  key={i}
                  style={{
                    borderWidth: border.w,
                    borderColor: color.border,
                    borderRadius: radius.md,
                    borderBottomLeftRadius: 2,
                    padding: space[3],
                    backgroundColor:
                      f.sentiment === "negative"
                        ? color.dangerBg
                        : f.sentiment === "positive"
                          ? color.okBg
                          : color.reviewBg,
                  }}
                >
                  <Text
                    style={{
                      fontFamily: font("body", 500),
                      fontSize: fs[14],
                      color: color.text,
                    }}
                  >
                    {f.text}
                  </Text>
                </View>
              ))
            )}
          </View>
        </>
      ) : null}
    </View>
  );
}
