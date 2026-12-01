import { useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { MOCK_DEMAND } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import { todayISO, type DemandSignal } from "@/lib/types";

/** `isDemo` is stored with the rows: a cached copy can't be recognized by identity. */
interface BoardData {
  rows: DemandSignal[];
  isDemo: boolean;
}
const DEMO_BOARD: BoardData = { rows: MOCK_DEMAND, isDemo: true };

async function getDemandBoard(
  shopId: string,
  date: string,
): Promise<BoardData> {
  const r = await gql<{ demandBoard?: DemandSignal[] }>(OPS.demand, {
    shopId,
    period: "DAILY",
    date,
  });
  return r?.demandBoard?.length
    ? { rows: r.demandBoard, isDemo: false }
    : DEMO_BOARD;
}

export const demandKey = (shopId: string, date: string) =>
  ["demand", shopId, date] as const;

export function useDemandBoard() {
  const { shop } = useSession();
  const date = todayISO();
  const { data, error } = useQuery({
    queryKey: demandKey(shop.id, date),
    queryFn: () => getDemandBoard(shop.id, date),
  });
  return { ...(data ?? DEMO_BOARD), loadError: error };
}
