import { useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { MOCK_FEEDBACK } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import { todayISO, type FeedbackEntry } from "@/lib/types";

/** `isDemo` is stored with the rows: a cached copy can't be recognized by identity. */
interface BoardData {
  rows: FeedbackEntry[];
  isDemo: boolean;
}
const DEMO_BOARD: BoardData = { rows: MOCK_FEEDBACK, isDemo: true };

async function getFeedbackBoard(
  shopId: string,
  date: string,
): Promise<BoardData> {
  const r = await gql<{ feedbackBoard?: FeedbackEntry[] }>(OPS.feedback, {
    shopId,
    period: "DAILY",
    date,
  });
  return r?.feedbackBoard?.length
    ? { rows: r.feedbackBoard, isDemo: false }
    : DEMO_BOARD;
}

export const feedbackKey = (shopId: string, date: string) =>
  ["feedback", shopId, date] as const;

export function useFeedbackBoard() {
  const { shop } = useSession();
  const date = todayISO();
  const { data, error } = useQuery({
    queryKey: feedbackKey(shop.id, date),
    queryFn: () => getFeedbackBoard(shop.id, date),
  });
  return { ...(data ?? DEMO_BOARD), loadError: error };
}
