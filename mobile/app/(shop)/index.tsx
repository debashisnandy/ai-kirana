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
import { processNow } from "../../src/features/processing/processNow";
import { api } from "../../src/lib/client";
import { config } from "../../src/lib/config";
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

/** Today screen (§8.2). */
export default function Today(): React.JSX.Element {
  const { t } = useLanguage();
  const { shop } = useSession();
  const router = useRouter();
  const toast = useToast();
  const qc = useQueryClient();
  const [retryBusy, setRetryBusy] = useState(false);
  const shopId = shop?.id ?? config.shopId;
  const tz = shop?.timezone ?? "Asia/Kolkata";
  const date = shopDate(tz).iso;
  // FAILED-job Retry runs Process Now (guide §8.2), not a refetch: only
  // triggerProcessing can move a FAILED job; result via toast, DONE
  // invalidates dashboard/review/dues like the header button (§8.3).
  const onRetry = useCallback(() => {
    setRetryBusy(true);
    processNow(api, shopId, date)
      .then((r) => {
        toast.success(
          t("process.result", {
            state: r.triggerProcessing.state,
            message: r.triggerProcessing.message ?? "",
          }),
        );
        if (r.triggerProcessing.state === "DONE") {
          void qc.invalidateQueries({ queryKey: ["dashboard"] });
          void qc.invalidateQueries({ queryKey: ["review"] });
          void qc.invalidateQueries({ queryKey: ["dues"] });
        }
      })
      .catch((e: Error) =>
        toast.error(t("process.failed", { error: e.message })),
      )
      .finally(() => setRetryBusy(false));
  }, [shopId, date, t, toast, qc]);
  const health = useQuery({
    queryKey: ["healthz"],
    queryFn: () => api.healthz(),
  });
  const q = useQuery({
    queryKey: ["dashboard", shopId, date],
    queryFn: () => api.gql<DashData>(OPS.dashboard, { shopId, date }),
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
                  color: color.credit,
                  textDecorationLine: "underline",
                }}
              >
                {t("dash.openKhata")}
              </Text>
            </Pressable>
            <Text
              style={{
                fontFamily: font("body", 500),
                fontSize: fs[14],
                color: color.textMuted,
              }}
            >
              {t("dash.noKhataToday")}
            </Text>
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
              d.topDemand.map((x) => (
                <View
                  key={x.itemName}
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
