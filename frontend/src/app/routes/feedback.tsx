import { DemoNote } from "@/components/demo-note/demo-note";
import { PageHead } from "@/components/page-head/page-head";
import { useFeedbackBoard } from "@/features/feedback/api/get-feedback-board";
import { FeedbackCard } from "@/features/feedback/components/feedback-card";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";

export function FeedbackRoute() {
  const { t } = useLanguage();
  const { rows, loadError, isDemo } = useFeedbackBoard();
  return (
    <div>
      <PageHead title={t("feedback.title")} sub={t("feedback.sub")} />
      <DemoNote
        isDemo={isDemo}
        error={
          loadError
            ? `Could not load live feedback: ${errorMessage(loadError)}.`
            : ""
        }
      />
      <div className="grid grid--2">
        {rows.map((r) => (
          <FeedbackCard key={r.id} entry={r} />
        ))}
      </div>
    </div>
  );
}
