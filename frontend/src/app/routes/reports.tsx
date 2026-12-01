import { useState, type CSSProperties } from "react";
import { PageHead } from "@/components/page-head/page-head";
import { useReport } from "@/features/reports/api/get-report";
import { ScoreBreakdown } from "@/features/reports/components/score-breakdown";
import { errorMessage } from "@/lib/errors";
import { clampScore } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import type { Period } from "@/lib/types";

export function ReportsRoute() {
  const { t } = useLanguage();
  const [p, setP] = useState<Period>("DAILY");
  const { report: r, loadError, isDemo, refetch } = useReport(p);
  function choose(period: Period) {
    // Tapping the current period loads it again, for example after a failure.
    if (period === p) void refetch();
    else setP(period);
  }
  const err = loadError
    ? `Could not load ${p} report: ${errorMessage(loadError)}.${isDemo ? ` ${t("reports.showingDemo")}` : ""}`
    : "";
  return (
    <div>
      <PageHead title={t("reports.title")} sub={t("reports.sub")} />
      {err && (
        <p
          className="badge badge--red"
          style={{ display: "block", padding: 10, marginBottom: 12 }}
        >
          ⚠ {err}
        </p>
      )}
      <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
        {(["DAILY", "WEEKLY", "MONTHLY"] as const).map((x) => (
          <button
            key={x}
            className={"btn btn--sm " + (p === x ? "" : "btn--ghost")}
            onClick={() => choose(x)}
          >
            {t(`period.${x}`)}
          </button>
        ))}
      </div>
      <div className="grid grid--2" style={{ marginTop: 14 }}>
        <div className="card" style={{ textAlign: "center" }}>
          <h3>
            {t("reports.score")} • {t(`period.${p}`)}
          </h3>
          <div
            className="score-ring"
            style={
              {
                "--p": `${clampScore(r.improvementScore)}%`,
              } as CSSProperties
            }
          >
            {r.improvementScore}
          </div>
          <ScoreBreakdown factors={r.scoreBreakdown} />
        </div>
        <div className="card">
          <h3>
            {t("reports.summaryFrom")} {r.periodStart}
          </h3>
          <p>
            {t("reports.khataGiven")}: <b>₹{r.payload.totalKhataGiven}</b>
            <br />
            {t("reports.recovered")}: <b>₹{r.payload.totalRecovered}</b>
          </p>
          <p>
            {t("reports.topDemand")}: {r.payload.topDemand.join(", ")}
          </p>
          <p>
            {t("reports.feedbackThemes")}: {r.payload.feedbackThemes.join(", ")}
          </p>
          <svg viewBox="0 0 300 80" style={{ width: "100%" }}>
            <polyline
              points="0,60 60,52 120,44 180,36 240,28 300,20"
              fill="none"
              stroke="#e86a2c"
              strokeWidth="4"
            />
            <text x="8" y="14" fontSize="11">
              {t("reports.scoreTrend")} ↗
            </text>
          </svg>
        </div>
      </div>
    </div>
  );
}
