import { memo } from "react";
import { useLanguage } from "@/lib/i18n";
import type { ThreadMsg } from "../hooks/use-chat";
import s from "./chat-bubble.module.scss";

/** One message: the owner's on the right in haldi, the assistant's on the left. */
export const ChatBubble = memo(function ChatBubble({
  message,
}: {
  message: ThreadMsg;
}) {
  const { t } = useLanguage();
  const sources = message.citedSessionIds ?? [];
  return (
    <li
      className={s["chat-bubble"]}
      data-role={message.role}
      data-enter={message.isNew || undefined}
    >
      <span className={s["chat-bubble__who"]}>
        {message.role === "user" ? t("chat.you") : t("chat.assistant")}
      </span>
      <p className={s["chat-bubble__text"]}>{message.content}</p>
      {message.role === "assistant" && sources.length > 0 ? (
        <p className={s["chat-bubble__sources"]}>
          {t("chat.sources")}: {sources.join(", ")}
        </p>
      ) : null}
      {message.failed ? (
        <p className={s["chat-bubble__failed"]}>{t("chat.notAnswered")}</p>
      ) : null}
    </li>
  );
});
