import { PageHeader } from "@/components/page-header/page-header";
import { Notice } from "@/components/ui/notice/notice";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { useDashboard } from "@/features/dashboard/api/get-dashboard";
import { CustomersSaid } from "@/features/dashboard/components/customers-said";
import { KpiRow } from "@/features/dashboard/components/kpi-row";
import { RestockCard } from "@/features/dashboard/components/restock-card";
import { ScoreCard } from "@/features/dashboard/components/score-card";
import { TodayLedger } from "@/features/khata/components/today-ledger";
import { DayClosedStamp } from "@/features/processing/components/day-closed-stamp";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";
import s from "./dashboard.module.scss";

export function DashboardRoute() {
  const { t } = useLanguage();
  const { dashboard: d, loadError, isDemo } = useDashboard();
  return (
    <div className={s.dashboard}>
      <PageHeader title={t("dash.title")} sub={t("dash.sub")}>
        <DayClosedStamp />
      </PageHeader>
      {loadError ? (
        <Notice tone="warning">
          {t("dash.loadFailed", {
            error: errorMessage(loadError, t("common.emptyReply")),
          })}
          {isDemo ? ` ${t("dash.demoData")}` : ""}
        </Notice>
      ) : null}
      {d ? (
        <KpiRow
          given={d.totalKhataGivenToday}
          recovered={d.totalRecoveredToday}
          openDues={d.openDuesCount}
          review={d.needsReviewCount}
        />
      ) : (
        <Skeleton rows={2} label={t("dash.loading")} />
      )}
      <div className={s.dashboard__cols}>
        <TodayLedger />
        <div className={s.dashboard__side}>
          {d ? (
            <>
              <ScoreCard score={d.improvementScore} />
              <RestockCard items={d.topDemand} />
              <CustomersSaid items={d.latestFeedback} />
            </>
          ) : (
            <Skeleton rows={4} label={t("dash.loading")} />
          )}
        </div>
      </div>
    </div>
  );
}
