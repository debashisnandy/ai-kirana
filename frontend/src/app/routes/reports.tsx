import { useId, useState } from "react";
import { PageHeader } from "@/components/page-header/page-header";
import { Input } from "@/components/ui/input/input";
import { BusyHours } from "@/features/reports/components/busy-hours";
import { useSession } from "@/lib/session/session-context";
import { Notice } from "@/components/ui/notice/notice";
import { ScoreBadge } from "@/components/ui/score-badge/score-badge";
import {
  SegmentedTabs,
  tabId,
} from "@/components/ui/segmented-tabs/segmented-tabs";
import { Skeleton } from "@/components/ui/skeleton/skeleton";
import { useReport } from "@/features/reports/api/get-report";
import { ReportSummary } from "@/features/reports/components/report-summary";
import { ScoreBreakdown } from "@/features/reports/components/score-breakdown";
import { formatDay } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";
import { todayISO, type Period } from "@/lib/types";
import s from "./reports.module.scss";

const PERIODS = ["DAILY", "WEEKLY", "MONTHLY"] as const;

export function ReportsRoute() {
  const { t, lang } = useLanguage();
  const { shop } = useSession();
  const [chosenDay, setChosenDay] = useState("");
  const today = todayISO(shop.timezone);
  const day = chosenDay || today;
  const [period, setPeriod] = useState<Period>("DAILY");
  const {
    report: r,
    loadError,
    isDemo,
    refetch,
  } = useReport(period, period === "WEEKLY" ? day : undefined);
  const panelId = useId();
  const scoreId = useId();
  function choose(next: string) {
    // Choosing the current period loads it again, for example after a failure.
    if (next === period) void refetch();
    else setPeriod(next as Period);
  }
  const range =
    r && r.periodStart
      ? r.periodEnd && r.periodEnd !== r.periodStart
        ? `${formatDay(r.periodStart, lang)} – ${formatDay(r.periodEnd, lang)}`
        : formatDay(r.periodStart, lang)
      : "";
  return (
    <div className={s.reports}>
      <PageHeader title={t("reports.title")} sub={t("reports.sub")} />
      <SegmentedTabs
        label={t("reports.period")}
        items={PERIODS.map((p) => ({ id: p, label: t(`period.${p}`) }))}
        value={period}
        onChange={choose}
        panelId={panelId}
      />
      <div
        id={panelId}
        role="tabpanel"
        aria-labelledby={tabId(panelId, period)}
        tabIndex={0}
        className={s.reports__panel}
      >
        {period === "WEEKLY" ? (
          <>
            <p>{t("reports.estimated")}</p>
            <label>
              {t("reports.weekOf")}{" "}
              <Input
                type="date"
                value={day}
                onChange={(event) => setChosenDay(event.target.value)}
              />
            </label>
          </>
        ) : null}
        {loadError ? (
          <Notice tone="warning">
            {t("reports.loadFailed", {
              period: t(`period.${period}`),
              error: errorMessage(loadError),
            })}
            {isDemo ? ` ${t("reports.showingDemo")}` : ""}
          </Notice>
        ) : null}
        {!r ? (
          loadError ? null : (
            <Skeleton rows={5} label={t("reports.loading")} />
          )
        ) : (
          <div className={s.reports__cols}>
            <section className={s.reports__score} aria-labelledby={scoreId}>
              <div className={s["reports__score-head"]}>
                <ScoreBadge
                  score={r.improvementScore}
                  label={t("reports.score")}
                />
                <div className={s["reports__score-text"]}>
                  <h2 id={scoreId} className={s.reports__title}>
                    {t("reports.score")}
                  </h2>
                  {range ? <p className={s.reports__range}>{range}</p> : null}
                </div>
              </div>
              <ScoreBreakdown factors={r.scoreBreakdown} />
            </section>
            <ReportSummary payload={r.payload} />
          </div>
        )}
        <BusyHours
          date={period === "WEEKLY" ? day : today}
          recordingHours={r?.payload.recordingHours}
        />
      </div>
    </div>
  );
}
