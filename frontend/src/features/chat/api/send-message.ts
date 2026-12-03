import { useMutation } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import type { ChatMsg } from "@/lib/types";

interface Response {
  sendChatMessage?: Partial<ChatMsg> | null;
}

export interface Question {
  /** The question's own id in the thread, so a failure can mark it. */
  id: string;
  text: string;
}

interface Options {
  onReply: (reply: ChatMsg, question: Question) => void;
  onError: (error: Error, question: Question) => void;
}

// The callbacks belong to the hook, not to mutate(): per-call callbacks are dropped
// when another question is sent, which would lose the first reply.
export function useSendMessage({ onReply, onError }: Options) {
  const { t } = useLanguage();
  const { shop } = useSession();
  return useMutation({
    mutationFn: async ({ text }: Question): Promise<ChatMsg> => {
      const reply = (
        await gql<Response>(OPS.sendChat, { shopId: shop.id, message: text })
      )?.sendChatMessage;
      if (!reply?.content) throw new Error(t("chat.emptyReply"));
      return {
        id: reply.id || crypto.randomUUID(),
        role: "assistant",
        content: reply.content,
        citedSessionIds: reply.citedSessionIds || [],
        createdAt: reply.createdAt || new Date().toISOString(),
      };
    },
    onSuccess: onReply,
    onError,
  });
}
