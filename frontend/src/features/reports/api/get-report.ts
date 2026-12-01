import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { MOCK_REPORTS } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import type { Period, Report } from "@/lib/types";

type LiveReport = Partial<Omit<Report, "period">>;

async function getReport(
  shopId: string,
  period: Period,
): Promise<LiveReport | null> {
  const r = await gql<{
    reports?: LiveReport | LiveReport[] | null;
  } | null>(OPS.reports, { shopId, period });
  const reports = r?.reports;
  const live = Array.isArray(reports) ? reports[0] : reports;
  if (!live) return null;
  const { periodStart, improvementScore, scoreBreakdown, payload } = live;
  return { periodStart, improvementScore, scoreBreakdown, payload };
}

/** A period's report, with demo figures for anything the API doesn't return yet. */
export function useReport(period: Period) {
  const { shop } = useSession();
  const {
    data: live,
    error,
    refetch,
  } = useQuery({
    queryKey: ["report", shop.id, period],
    queryFn: () => getReport(shop.id, period),
    placeholderData: keepPreviousData,
  });
  const demo = MOCK_REPORTS[period];
  // Today's API returns only the score, so most of a live report is still demo.
  const isDemo = !live?.scoreBreakdown?.length || !live.payload;
  const report: Report = {
    ...demo,
    ...live,
    scoreBreakdown: live?.scoreBreakdown?.length
      ? live.scoreBreakdown
      : demo.scoreBreakdown,
    payload: { ...demo.payload, ...live?.payload },
  };
  return { report, loadError: error, isDemo, refetch };
}
