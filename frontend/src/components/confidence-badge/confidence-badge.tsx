import { confidenceBand, confidencePercent, needsReview } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";

export function ConfidenceBadge({ c }: { c: number }) {
  const { t } = useLanguage();
  const band = confidenceBand(c);
  return (
    <span
      className={
        "badge " +
        (band === "review"
          ? "badge--red"
          : band === "medium"
            ? ""
            : "badge--green")
      }
    >
      {confidencePercent(c)}% {t("common.sure")}
      {needsReview(c) ? ` • ${t("common.needsReview")}` : ""}
    </span>
  );
}
