import { memo } from "react";
import { ConfidenceBadge } from "@/components/confidence-badge/confidence-badge";
import { useLanguage } from "@/lib/i18n";
import type { DemandSignal } from "@/lib/types";

interface Props {
  item: DemandSignal;
  isOrdered: boolean;
  onMarkOrdered: (id: string) => void;
}

export const DemandCard = memo(function DemandCard({
  item,
  isOrdered,
  onMarkOrdered,
}: Props) {
  const { t } = useLanguage();
  return (
    <div className="demand-card">
      <div style={{ display: "flex", justifyContent: "space-between" }}>
        <b style={{ fontSize: 18 }}>{item.itemName}</b>
        <span className="badge">
          {item.count}× {t("demand.asked")}
        </span>
      </div>
      <p style={{ color: "#9aa7b4", fontStyle: "italic" }}>“{item.excerpt}”</p>
      <ConfidenceBadge c={item.confidence} />{" "}
      <button
        className="btn btn--sm btn--green"
        onClick={() => onMarkOrdered(item.id)}
      >
        {isOrdered ? `✓ ${t("demand.ordered")}` : t("demand.markOrdered")}
      </button>
    </div>
  );
});
