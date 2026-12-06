import { showLocalExamples } from "@/lib/api-config";
import { useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { MOCK_REPORTS } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import { todayISO, type Period, type Report } from "@/lib/types";

type LiveReport = Partial<Omit<Report, "payload">> & {
  payload?: Partial<Report["payload"]> | null;
};

/** One report, filled in where the server left a field out (empty, never demo). */
function normalize(period: Period, live: LiveReport): Report {
  const payload = live.payload ?? {};
  return {
    period,
    periodStart: live.periodStart ?? "",
    periodEnd: live.periodEnd,
    improvementScore: live.improvementScore ?? 0,
    scoreBreakdown: live.scoreBreakdown ?? [],
    payload: {
      totalKhataGiven: payload.totalKhataGiven ?? 0,
      totalRecovered: payload.totalRecovered ?? 0,
      topDemand: payload.topDemand ?? [],
      feedbackThemes: payload.feedbackThemes ?? [],
      recordingHours: payload.recordingHours,
    },
  };
}

async function getReport(
  shopId: string,
  period: Period,
  date: string,
  emptyReply: string,
): Promise<Report> {
  const r = await gql<{
    report?: LiveReport | LiveReport[] | null;
  } | null>(OPS.reports, { shopId, period, date });
  const reports = r?.report;
  const live = Array.isArray(reports) ? reports[0] : reports;
  // No report at all is a failure, not a quiet period.
  if (!live) throw new Error(emptyReply);
  return normalize(period, live);
}

/**
 * A period's report, as the server sent it.
 * - Loading: null (the page shows a skeleton; a period never shows another's figures).
 * - Failed before any live answer: that period's demo report, flagged `isDemo`.
 */
export function useReport(period: Period, selectedDate?: string) {
  const { shop } = useSession();
  const { t } = useLanguage();
  // The shop's own day, as every other page uses (not the server's UTC one).
  const date = selectedDate ?? todayISO(shop.timezone);
  const { data, error, refetch } = useQuery({
    queryKey: ["report", shop.id, period, date],
    queryFn: () => getReport(shop.id, period, date, t("common.emptyReply")),
  });
  const report =
    data ?? (error && showLocalExamples ? MOCK_REPORTS[period] : null);
  return {
    report,
    loadError: error,
    isDemo: !data && !!error && showLocalExamples,
    refetch,
  };
}
