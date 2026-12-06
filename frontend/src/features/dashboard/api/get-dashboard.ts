import { showLocalExamples } from "@/lib/api-config";
import { useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { MOCK_DASHBOARD } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import { todayISO, type Dashboard } from "@/lib/types";

interface Response {
  dashboard?: Partial<Dashboard> | null;
}

const EMPTY: Dashboard = {
  totalKhataGivenToday: 0,
  totalRecoveredToday: 0,
  openDuesCount: 0,
  needsReviewCount: 0,
  improvementScore: null,
  topDemand: [],
  latestFeedback: [],
};

async function getDashboard(
  shopId: string,
  date: string,
  emptyReply: string,
): Promise<Dashboard> {
  const live = (await gql<Response>(OPS.dashboard, { shopId, date }))
    ?.dashboard;
  // No answer is a failure, not an empty shop: say so instead of inventing data.
  if (!live) throw new Error(emptyReply);
  return {
    ...EMPTY,
    ...live,
    topDemand: live.topDemand ?? [],
    latestFeedback: live.latestFeedback ?? [],
  };
}

/**
 * Today's dashboard.
 * - Loading: `dashboard` is null, so the page shows a skeleton, never invented figures.
 * - Live: the server's figures and lists as they are. An empty list stays empty.
 * - Failed before any live answer: demo figures, flagged `isDemo`, under a notice.
 * - Failed after one: the last live figures stay, with the error.
 */
export function useDashboard() {
  const { shop } = useSession();
  const { t } = useLanguage();
  const date = todayISO(shop.timezone);
  const { data, error } = useQuery({
    queryKey: ["dashboard", shop.id, date],
    queryFn: () => getDashboard(shop.id, date, t("common.emptyReply")),
  });
  if (data) return { dashboard: data, isDemo: false, loadError: error };
  if (error && showLocalExamples)
    return { dashboard: MOCK_DASHBOARD, isDemo: true, loadError: error };
  return { dashboard: null, isDemo: false, loadError: error };
}
