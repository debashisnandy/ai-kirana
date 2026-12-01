import { memo } from "react";
import { ConfidenceBadge } from "@/components/confidence-badge/confidence-badge";
import { useLanguage } from "@/lib/i18n";
import type { KhataEntry } from "@/lib/types";

interface Props {
  entry: KhataEntry;
  onMarkPaid: (id: string) => void;
  onReview: (id: string, accept: boolean) => void;
}

export const KhataEntryCard = memo(function KhataEntryCard({
  entry,
  onMarkPaid,
  onReview,
}: Props) {
  const { t } = useLanguage();
  return (
    <div className="khata-card">
      <div
        style={{
          display: "flex",
          justifyContent: "space-between",
          flexWrap: "wrap",
          gap: 8,
        }}
      >
        <b>{entry.customerName}</b>
        <span>
          <span className="badge">{entry.type}</span>{" "}
          <ConfidenceBadge c={entry.confidence} />
        </span>
      </div>
      <p>
        {entry.items.map((i) => `${i.name} ${i.quantity || ""}`).join(", ") ||
          t("common.payment")}{" "}
        {entry.amount ? `• ₹${entry.amount}` : ""}{" "}
        {entry.dueHint ? `• ${t("common.due")}: ${entry.dueHint}` : ""}
      </p>
      <p style={{ color: "#9aa7b4", fontStyle: "italic" }}>“{entry.excerpt}”</p>
      {entry.needsReview ? (
        <span>
          <button
            className="btn btn--sm btn--green"
            onClick={() => onReview(entry.id, true)}
          >
            ✓ {t("common.confirm")}
          </button>{" "}
          <button
            className="btn btn--sm btn--ghost"
            onClick={() => onReview(entry.id, false)}
          >
            {t("common.dismiss")}
          </button>
        </span>
      ) : (
        entry.type === "CREDIT" && (
          <button className="btn btn--sm" onClick={() => onMarkPaid(entry.id)}>
            {t("common.markPaid")}
          </button>
        )
      )}
    </div>
  );
});
