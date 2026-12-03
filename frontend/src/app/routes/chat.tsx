import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { PageHeader } from "@/components/page-header/page-header";
import { Button } from "@/components/ui/button/button";
import { EmptyState } from "@/components/ui/empty-state/empty-state";
import { Input } from "@/components/ui/input/input";
import { Notice } from "@/components/ui/notice/notice";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { Spinner } from "@/components/ui/spinner/spinner";
import { ChatBubble } from "@/features/chat/components/chat-bubble";
import { useChat } from "@/features/chat/hooks/use-chat";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";
import s from "./chat.module.scss";

export function ChatRoute() {
  const { t } = useLanguage();
  const {
    messages,
    isLoading,
    historyError,
    waiting,
    error,
    send: ask,
  } = useChat();
  const [q, setQ] = useState("");
  const inputId = useId();
  const thread = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLInputElement>(null);
  // Keep the newest message in view as the conversation grows, unless the owner
  // has scrolled up to read something.
  const atBottom = useRef(true);
  useEffect(() => {
    const el = thread.current;
    if (el && atBottom.current) el.scrollTop = el.scrollHeight;
  }, [messages.length, waiting]);
  function send(e: FormEvent) {
    e.preventDefault();
    if (!q.trim()) return;
    ask(q);
    setQ("");
  }
  const suggest = (text: string) => {
    setQ(text);
    box.current?.focus();
  };
  return (
    <div className={s.chat}>
      <PageHeader title={t("chat.title")} sub={t("chat.sub")} />
      {historyError ? (
        <Notice tone="warning">
          {t("chat.historyFailed", { error: errorMessage(historyError) })}
        </Notice>
      ) : null}
      {isLoading ? (
        <Skeleton rows={3} label={t("chat.loading")} />
      ) : (
        // A log: screen readers announce each new message as it arrives.
        <div
          ref={thread}
          className={s.chat__thread}
          role="log"
          aria-live="polite"
          aria-label={t("chat.thread")}
          tabIndex={0}
          onScroll={(e) => {
            const el = e.currentTarget;
            atBottom.current =
              el.scrollHeight - el.scrollTop - el.clientHeight < 48;
          }}
        >
          {messages.length === 0 && waiting === 0 ? (
            <EmptyState icon="spark" title={t("chat.empty")} />
          ) : (
            <ul className={s.chat__list}>
              {messages.map((m) => (
                <ChatBubble key={m.id} message={m} />
              ))}
              {waiting > 0 ? (
                // Motion #4: a pending bubble holds the reply's place.
                <li className={s.chat__pending}>
                  <Spinner size="sm" label={t("chat.thinking")} />
                  <span aria-hidden="true">{t("chat.thinking")}</span>
                </li>
              ) : null}
            </ul>
          )}
        </div>
      )}
      {error ? <Notice tone="error">{error}</Notice> : null}
      <form onSubmit={send} className={s.chat__form}>
        <label htmlFor={inputId} className={s["chat__visually-hidden"]}>
          {t("chat.label")}
        </label>
        <span className={s.chat__field}>
          <Input
            ref={box}
            id={inputId}
            value={q}
            autoComplete="off"
            onChange={(e) => setQ(e.target.value)}
            placeholder={t("chat.placeholder")}
          />
        </span>
        <Button type="submit" icon="spark">
          {t("chat.send")}
        </Button>
      </form>
      <div
        className={s.chat__suggest}
        aria-label={t("chat.suggestions")}
        role="group"
      >
        {[t("chat.q1"), t("chat.q2"), t("chat.q3")].map((text) => (
          <Button
            key={text}
            type="button"
            size="sm"
            variant="secondary"
            onClick={() => suggest(text)}
          >
            {text}
          </Button>
        ))}
      </div>
    </div>
  );
}
