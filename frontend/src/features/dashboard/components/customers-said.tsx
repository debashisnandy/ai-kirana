import { useId } from "react";
import { Link } from "@/components/link/link";
import { EmptyState } from "@/components/ui/empty-state/empty-state";
import { useLanguage } from "@/lib/i18n";
import type { FeedbackEntry } from "@/lib/types";
import s from "./dashboard-cards.module.scss";

/** The latest customer comments in their own words, coloured by sentiment. */
export function CustomersSaid({ items }: { items: FeedbackEntry[] }) {
  const { t } = useLanguage();
  const titleId = useId();
  // An unknown category or sentiment shows as the server sent it.
  const label = (key: string, raw: string) => {
    const text = t(key);
    return text === key ? raw : text;
  };
  return (
    <section className={s["dash-card"]} aria-labelledby={titleId}>
      <div className={s["dash-card__head"]}>
        <h2 id={titleId} className={s["dash-card__title"]}>
          {t("dash.customersSaid")}
        </h2>
        <Link to="/dashboard/feedback" className={s["dash-card__link"]}>
          {t("dash.viewFeedback")}
        </Link>
      </div>
      {items.length === 0 ? (
        <EmptyState icon="chat" title={t("dash.noFeedback")} />
      ) : (
        <ul className={s["said-list"]}>
          {items.map((f) => (
            <li
              key={f.id}
              className={s["said-list__quote"]}
              data-sentiment={f.sentiment}
            >
              <q>{f.excerpt}</q>
              <small className={s["said-list__meta"]}>
                {label(`feedback.sent.${f.sentiment}`, f.sentiment)} ·{" "}
                {label(`feedback.cat.${f.category}`, f.category)} · {f.text}
              </small>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
