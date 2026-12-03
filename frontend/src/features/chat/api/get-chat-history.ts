import { useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import type { ChatMsg } from "@/lib/types";

async function getChatHistory(
  shopId: string,
  emptyReply: string,
): Promise<ChatMsg[]> {
  const r = await gql<{ chatHistory?: ChatMsg[] | null }>(OPS.chat, {
    shopId,
  });
  if (!r || !Array.isArray(r.chatHistory)) throw new Error(emptyReply);
  return r.chatHistory;
}

/**
 * The conversation so far, loaded once per visit. Messages sent during the visit
 * are kept by useChat, so the history must not reload underneath them: no refetch
 * while the page is open, a fresh load each time it is opened.
 */
export function useChatHistory() {
  const { shop } = useSession();
  const { t } = useLanguage();
  return useQuery({
    queryKey: ["chat", shop.id],
    queryFn: () => getChatHistory(shop.id, t("common.emptyReply")),
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchOnMount: "always",
  });
}
