import { useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { MOCK_DASHBOARD } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import { todayISO, type Dashboard } from "@/lib/types";

interface Response {
  dashboard?: Partial<Dashboard> | null;
}

/** `isDemo` is stored with the figures: a cached copy can't be recognized by identity. */
interface DashboardData {
  dashboard: Dashboard;
  isDemo: boolean;
}
const DEMO_DASHBOARD: DashboardData = {
  dashboard: MOCK_DASHBOARD,
  isDemo: true,
};

async function getDashboard(
  shopId: string,
  date: string,
): Promise<DashboardData> {
  const live = (await gql<Response>(OPS.dashboard, { shopId, date }))
    ?.dashboard;
  if (!live) return DEMO_DASHBOARD;
  const dashboard = {
    ...MOCK_DASHBOARD,
    ...live,
    topDemand: live.topDemand?.length
      ? live.topDemand
      : MOCK_DASHBOARD.topDemand,
    latestFeedback: live.latestFeedback?.length
      ? live.latestFeedback
      : MOCK_DASHBOARD.latestFeedback,
  };
  return { dashboard, isDemo: false };
}

/** Today's dashboard. Demo data stands in until the request settles or if it fails. */
export function useDashboard() {
  const { shop } = useSession();
  const date = todayISO();
  const { data, error } = useQuery({
    queryKey: ["dashboard", shop.id, date],
    queryFn: () => getDashboard(shop.id, date),
  });
  return { ...(data ?? DEMO_DASHBOARD), loadError: error };
}
