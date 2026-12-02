import { useState } from "react";
import { useToast } from "@/components/ui/toast/toast-context";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";
import { MOCK_CHAT } from "@/lib/mock";
import type { ChatMsg } from "@/lib/types";
import { useSendMessage } from "../api/send-message";

export function useChat() {
  const toast = useToast();
  const { t } = useLanguage();
  const [messages, setMessages] = useState<ChatMsg[]>(MOCK_CHAT);
  const [error, setError] = useState("");
  const append = (message: ChatMsg) =>
    setMessages((prev) => [...prev, message]);
  const { mutate } = useSendMessage({
    onReply: (m) => {
      append(m);
      toast.success("Answer received");
    },
    onError: (e) => {
      const message = errorMessage(e);
      setError(message);
      toast.error(`${t("chat.failed")} ${message}`);
    },
  });
  function send(text: string) {
    setError("");
    append({
      id: crypto.randomUUID(),
      role: "user",
      content: text,
      createdAt: new Date().toISOString(),
    });
    mutate(text);
  }
  return { messages, send, error };
}
