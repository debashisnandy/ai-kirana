import { memo } from "react";
import { useLanguage } from "@/lib/i18n";
import type { ChatMsg } from "@/lib/types";

interface Props {
  message: ChatMsg;
}

export const ChatBubble = memo(function ChatBubble({ message }: Props) {
  const { t } = useLanguage();
  return (
    <div className={`chat__bubble chat__bubble--${message.role}`}>
      {message.content}
      {message.role === "assistant" &&
        message.citedSessionIds &&
        message.citedSessionIds.length > 0 && (
          <div style={{ fontSize: 11, opacity: 0.75, marginTop: 4 }}>
            {t("chat.sources")}: {message.citedSessionIds.join(", ")}
          </div>
        )}
    </div>
  );
});
