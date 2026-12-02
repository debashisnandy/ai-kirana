import { DemoNote } from "@/components/demo-note/demo-note";
import { PageHead } from "@/components/page-head/page-head";
import { CustomerDues } from "@/features/khata/components/customer-dues";
import { KhataEntryCard } from "@/features/khata/components/khata-entry-card";
import { useKhataLedger } from "@/features/khata/hooks/use-khata-ledger";
import { useLanguage } from "@/lib/i18n";

export function KhataRoute() {
  const { t } = useLanguage();
  const { rows, dues, loadError, isDemo, markPaid, review } = useKhataLedger();
  return (
    <div>
      <PageHead title={t("khata.title")} sub={t("khata.sub")} />
      <DemoNote error={loadError} isDemo={isDemo} />
      <CustomerDues dues={dues} />
      <h3>{t("common.entries")}</h3>
      <div className="grid">
        {rows.map((r) => (
          <KhataEntryCard
            key={r.id}
            entry={r}
            onMarkPaid={markPaid}
            onReview={review}
          />
        ))}
      </div>
    </div>
  );
}
