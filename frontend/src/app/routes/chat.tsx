import { useState, type FormEvent } from "react";
import { PageHead } from "@/components/page-head/page-head";
import { ChatBubble } from "@/features/chat/components/chat-bubble";
import { useChat } from "@/features/chat/hooks/use-chat";
import { useLanguage } from "@/lib/i18n";

export function ChatRoute() {
  const { t } = useLanguage();
  const { messages: msgs, send: ask } = useChat();
  const [q, setQ] = useState("");
  function send(e: FormEvent) {
    e.preventDefault();
    if (!q.trim()) return;
    ask(q);
    setQ("");
  }
  return (
    <div>
      <PageHead title={t("chat.title")} sub={t("chat.sub")} />
      <div className="card">
        <div
          style={{
            display: "flex",
            flexDirection: "column",
            gap: 10,
            maxHeight: 420,
            overflow: "auto",
          }}
        >
          {msgs.map((m) => (
            <ChatBubble key={m.id} message={m} />
          ))}
        </div>
        <form
          onSubmit={send}
          style={{ display: "flex", gap: 8, marginTop: 14 }}
        >
          <input
            className="input"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={t("chat.placeholder")}
          />
          <button className="btn">{t("chat.send")}</button>
        </form>
        <div
          style={{ display: "flex", gap: 6, flexWrap: "wrap", marginTop: 8 }}
        >
          {[t("chat.q1"), t("chat.q2"), t("chat.q3")].map((s) => (
            <button
              key={s}
              className="btn btn--sm btn--ghost"
              onClick={() => setQ(s)}
            >
              {s}
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}
