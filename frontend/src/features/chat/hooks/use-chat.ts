import { useCallback, useState } from "react";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";
import type { ChatMsg } from "@/lib/types";
import { useChatHistory } from "../api/get-chat-history";
import { useSendMessage } from "../api/send-message";

/** A message shown in the thread. */
export interface ThreadMsg extends ChatMsg {
  /** Sent or answered during this visit: it enters with motion #4. History does not. */
  isNew?: boolean;
  /** A question that got no answer. */
  failed?: boolean;
}

/**
 * The conversation: the stored history (never invented) followed by what was
 * asked and answered in this visit. Questions may overlap; every reply is kept.
 */
export function useChat() {
  const { t } = useLanguage();
  const { data: history, error: historyError, isPending } = useChatHistory();
  const [sent, setSent] = useState<ThreadMsg[]>([]);
  const [waiting, setWaiting] = useState(0);
  const [error, setError] = useState("");
  const { mutate } = useSendMessage({
    // No toast: the log announces the reply, and a toast would sit on Send.
    onReply: (reply, { id }) => {
      setWaiting((n) => n - 1);
      // Right after its own question (and any answer it already has), so
      // overlapping questions keep their answers beside them.
      setSent((prev) => {
        const at = prev.findIndex((m) => m.id === id);
        let end = at + 1;
        while (end < prev.length && prev[end].role === "assistant") end++;
        const next = [...prev];
        next.splice(at < 0 ? prev.length : end, 0, { ...reply, isNew: true });
        return next;
      });
    },
    onError: (e, { id }) => {
      setWaiting((n) => n - 1);
      setSent((prev) =>
        prev.map((m) => (m.id === id ? { ...m, failed: true } : m)),
      );
      // Shown inline by the page (one message, replaced by the next send), not as
      // a toast that would pile up over the Send button.
      setError(`${t("chat.failed")} ${errorMessage(e)}`);
    },
  });
  const send = useCallback(
    (text: string) => {
      const question: ThreadMsg = {
        id: crypto.randomUUID(),
        role: "user",
        content: text,
        createdAt: new Date().toISOString(),
        isNew: true,
      };
      setError("");
      setWaiting((n) => n + 1);
      setSent((prev) => [...prev, question]);
      mutate({ id: question.id, text });
    },
    [mutate],
  );
  return {
    messages: [...(history ?? []), ...sent] as ThreadMsg[],
    isLoading: isPending && !historyError,
    historyError,
    waiting,
    send,
    error,
  };
}
