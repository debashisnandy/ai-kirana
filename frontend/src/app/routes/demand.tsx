import { DemoNote } from "@/components/demo-note/demo-note";
import { PageHead } from "@/components/page-head/page-head";
import { useDemandBoard } from "@/features/demand/api/get-demand-board";
import { DemandCard } from "@/features/demand/components/demand-card";
import { useMarkOrdered } from "@/features/demand/hooks/use-mark-ordered";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";

export function DemandRoute() {
  const { t } = useLanguage();
  const { rows, loadError, isDemo } = useDemandBoard();
  const { ordered, markOrdered } = useMarkOrdered();
  const copyOrderList = () =>
    navigator.clipboard?.writeText(
      rows.map((r) => `${r.itemName} x${r.count}`).join("\n"),
    );
  return (
    <div>
      <PageHead title={t("demand.title")} sub={t("demand.sub")} />
      <DemoNote
        isDemo={isDemo}
        error={
          loadError
            ? `Could not load live demand: ${errorMessage(loadError)}.`
            : ""
        }
      />
      <div className="grid">
        {rows.map((r) => (
          <DemandCard
            key={r.id}
            item={r}
            isOrdered={r.status === "FULFILLED" || ordered.has(r.id)}
            onMarkOrdered={markOrdered}
          />
        ))}
      </div>
      <button className="btn" style={{ marginTop: 14 }} onClick={copyOrderList}>
        📋 {t("demand.copy")}
      </button>
    </div>
  );
}
