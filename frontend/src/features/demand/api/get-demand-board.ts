import { showLocalExamples } from "@/lib/api-config";
import { useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { MOCK_DEMAND } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import { todayISO, type DemandSignal } from "@/lib/types";

async function getDemandBoard(
  shopId: string,
  date: string,
  emptyReply: string,
): Promise<DemandSignal[]> {
  const r = await gql<{ demandBoard?: DemandSignal[] | null }>(OPS.demand, {
    shopId,
    period: "DAILY",
    date,
  });
  // No answer is a failure; an empty board is an empty board.
  if (!r || !Array.isArray(r.demandBoard)) throw new Error(emptyReply);
  return r.demandBoard;
}

export const demandKey = (shopId: string, date: string) =>
  ["demand", shopId, date] as const;

/**
 * Today's demand board. Loading: no rows (the page shows a skeleton). Live: the
 * shop's rows, empty included. Failed before any live answer: demo rows, `isDemo`.
 */
export function useDemandBoard() {
  const { shop } = useSession();
  const { t } = useLanguage();
  const date = todayISO(shop.timezone);
  const { data, error } = useQuery({
    queryKey: demandKey(shop.id, date),
    queryFn: () => getDemandBoard(shop.id, date, t("common.emptyReply")),
  });
  return {
    rows: data ?? (error && showLocalExamples ? MOCK_DEMAND : []),
    isDemo: !data && !!error && showLocalExamples,
    isLoading: !data && !error,
    loadError: error,
  };
}
