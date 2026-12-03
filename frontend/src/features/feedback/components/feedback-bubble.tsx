import { ConfidenceSticker } from "@/components/confidence-sticker/confidence-sticker";
import { useLanguage } from "@/lib/i18n";
import type { FeedbackEntry } from "@/lib/types";
import s from "./feedback-bubble.module.scss";

/** A customer's comment in their own words, coloured by sentiment, with what the AI made of it. */
export function FeedbackBubble({ entry: f }: { entry: FeedbackEntry }) {
  const { t } = useLanguage();
  // An unknown category or sentiment shows as the server sent it.
  const label = (key: string, raw: string) => {
    const text = t(key);
    return text === key ? raw : text;
  };
  return (
    <article className={s["feedback-bubble"]} data-sentiment={f.sentiment}>
      <q className={s["feedback-bubble__said"]}>{f.excerpt}</q>
      <p className={s["feedback-bubble__meta"]}>
        <strong>{label(`feedback.sent.${f.sentiment}`, f.sentiment)}</strong>
        {" · "}
        {label(`feedback.cat.${f.category}`, f.category)}
        {" · "}
        {f.text}
      </p>
      <ConfidenceSticker c={f.confidence} />
    </article>
  );
}
