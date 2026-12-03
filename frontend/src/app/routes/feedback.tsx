import { useId, useState } from "react";
import { PageHeader } from "@/components/page-header/page-header";
import { EmptyState } from "@/components/ui/empty-state/empty-state";
import { Notice } from "@/components/ui/notice/notice";
import {
  SegmentedTabs,
  tabId,
} from "@/components/ui/segmented-tabs/segmented-tabs";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { Stat } from "@/components/ui/stat/stat";
import { FeedbackBubble } from "@/features/feedback/components/feedback-bubble";
import { useFeedbackBoard } from "@/features/feedback/api/get-feedback-board";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";
import type { FeedbackEntry } from "@/lib/types";
import s from "./boards.module.scss";

type Filter = "ALL" | FeedbackEntry["sentiment"];
// Unhappy first: those are the ones to act on.
const SENTIMENTS = [
  ["NEGATIVE", "attention"],
  ["NEUTRAL", "highlight"],
  ["POSITIVE", "ok"],
] as const;

export function FeedbackRoute() {
  const { t } = useLanguage();
  const { rows, isDemo, isLoading, loadError } = useFeedbackBoard();
  const [filter, setFilter] = useState<Filter>("ALL");
  const listId = useId();
  const count = (sentiment: Filter) =>
    rows.filter((r) => sentiment === "ALL" || r.sentiment === sentiment).length;
  const shown = rows
    .filter((r) => filter === "ALL" || r.sentiment === filter)
    .sort((a, b) => (b.createdAt ?? "").localeCompare(a.createdAt ?? ""));
  const tabs = [
    { id: "ALL", label: `${t("feedback.all")} (${count("ALL")})` },
    ...SENTIMENTS.map(([sentiment]) => ({
      id: sentiment,
      label: `${t(`feedback.sent.${sentiment}`)} (${count(sentiment)})`,
    })),
  ];
  return (
    <div className={s.board}>
      <PageHeader title={t("feedback.title")} sub={t("feedback.sub")} />
      {loadError ? (
        <Notice tone="warning">
          {t("feedback.loadFailed", { error: errorMessage(loadError) })}
          {isDemo ? ` ${t("boards.demoNote")}` : ""}
        </Notice>
      ) : null}
      {isLoading ? (
        <Skeleton rows={4} label={t("feedback.loading")} />
      ) : rows.length === 0 ? (
        <EmptyState icon="chat" title={t("feedback.empty")} />
      ) : (
        <>
          <ul className={s.board__stats}>
            {SENTIMENTS.map(([sentiment, tone]) => (
              <li key={sentiment} className={s.board__stat}>
                <Stat
                  tone={tone}
                  label={t(`feedback.sent.${sentiment}`)}
                  value={String(count(sentiment))}
                  sub={t("feedback.today")}
                />
              </li>
            ))}
          </ul>
          <SegmentedTabs
            label={t("feedback.filter")}
            items={tabs}
            value={filter}
            onChange={(id) => setFilter(id as Filter)}
            panelId={listId}
          />
          {/* The panel the filter tabs control, labelled by the active tab. */}
          <div
            id={listId}
            role="tabpanel"
            aria-labelledby={tabId(listId, filter)}
            // Nothing inside takes focus, so the panel does (APG tabs pattern):
            // Tab from the filter moves into the feedback.
            tabIndex={0}
            className={s.board__panel}
          >
            {shown.length > 0 ? (
              <ul className={s.board__bubbles} aria-label={t("feedback.title")}>
                {shown.map((f) => (
                  <li key={f.id}>
                    <FeedbackBubble entry={f} />
                  </li>
                ))}
              </ul>
            ) : (
              <EmptyState icon="chat" title={t("feedback.noneHere")} />
            )}
          </div>
        </>
      )}
    </div>
  );
}
