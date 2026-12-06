import { showLocalExamples } from "@/lib/api-config";
import { useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { MOCK_FEEDBACK } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import { todayISO, type FeedbackEntry } from "@/lib/types";

async function getFeedbackBoard(
  shopId: string,
  date: string,
  emptyReply: string,
): Promise<FeedbackEntry[]> {
  const r = await gql<{ feedbackBoard?: FeedbackEntry[] | null }>(
    OPS.feedback,
    { shopId, period: "DAILY", date },
  );
  // No answer is a failure; an empty board is an empty board.
  if (!r || !Array.isArray(r.feedbackBoard)) throw new Error(emptyReply);
  return r.feedbackBoard;
}

export const feedbackKey = (shopId: string, date: string) =>
  ["feedback", shopId, date] as const;

/**
 * Today's feedback. Loading: no rows (the page shows a skeleton). Live: the shop's
 * rows, empty included. Failed before any live answer: demo rows, `isDemo`.
 */
export function useFeedbackBoard() {
  const { shop } = useSession();
  const { t } = useLanguage();
  const date = todayISO(shop.timezone);
  const { data, error } = useQuery({
    queryKey: feedbackKey(shop.id, date),
    queryFn: () => getFeedbackBoard(shop.id, date, t("common.emptyReply")),
  });
  return {
    rows: data ?? (error && showLocalExamples ? MOCK_FEEDBACK : []),
    isDemo: !data && !!error && showLocalExamples,
    isLoading: !data && !error,
    loadError: error,
  };
}
