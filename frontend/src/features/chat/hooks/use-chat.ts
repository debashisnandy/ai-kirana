import { useState } from "react";
import { errorMessage } from "@/lib/errors";
import { MOCK_CHAT } from "@/lib/mock";
import type { ChatMsg } from "@/lib/types";
import { useSendMessage } from "../api/send-message";

export function useChat() {
  const [messages, setMessages] = useState<ChatMsg[]>(MOCK_CHAT);
  const [error, setError] = useState("");
  const append = (message: ChatMsg) =>
    setMessages((prev) => [...prev, message]);
  const { mutate } = useSendMessage({
    onReply: append,
    onError: (e) => setError(errorMessage(e)),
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
