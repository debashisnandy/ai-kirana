import { useEffect, useRef, type CSSProperties } from "react";
import { ConfidenceBadge } from "@/components/confidence-badge/confidence-badge";
import { useToast } from "@/components/ui/toast/toast-context";
import { PageHead } from "@/components/page-head/page-head";
import { useDashboard } from "@/features/dashboard/api/get-dashboard";
import { useTriggerProcessing } from "@/features/processing/api/trigger-processing";
import { errorMessage } from "@/lib/errors";
import { clampScore, formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import { navigate } from "@/lib/router/navigate";

export function DashboardRoute() {
  const { t } = useLanguage();
  const toast = useToast();
  const { dashboard: d, loadError, isDemo } = useDashboard();
  const { trigger, data, error, isPending } = useTriggerProcessing();
  const toasted = useRef<unknown>(null);
  useEffect(() => {
    if (data && toasted.current !== data) {
      toasted.current = data;
      toast.show({
        id: "process-now",
        tone: "success",
        message: `Job ${data.state}: ${data.message || ""}`,
      });
    }
  }, [data, toast]);
  useEffect(() => {
    if (error && toasted.current !== error) {
      toasted.current = error;
      toast.show({
        id: "process-now",
        tone: "error",
        message: `Process Now failed: ${errorMessage(error, "request failed")}`,
      });
    }
  }, [error, toast]);
  const job = isPending ? t("dash.running") : "";
  const err = loadError
    ? `Could not load live dashboard: ${errorMessage(loadError, "request failed")}.${isDemo ? ` ${t("dash.demoData")}` : ""}`
    : "";
  return (
    <div>
      <PageHead title={t("dash.title")} sub={t("dash.sub")} />
      <section className="hud-hero">
        <div className="mic-orb" aria-hidden="true">
          🎙️
        </div>
        <div style={{ flex: "1 1 260px" }}>
          <h2 className="hud-hero__title">{t("dash.heroTitle")}</h2>
          <p className="hud-hero__sub">{t("dash.heroSub")}</p>
          <div
            className="waveform waveform--live"
            style={{ marginTop: 10 }}
            aria-hidden="true"
          >
            {Array.from({ length: 28 }, (_, i) => (
              <span
                key={i}
                className="waveform__bar"
                style={{ animationDelay: `${(i % 7) * 90}ms` }}
              />
            ))}
          </div>
        </div>
        <div>
          <button className="btn btn--green" onClick={trigger}>
            ▶ {t("dash.processNow")}
          </button>
          <p style={{ color: "#9aa7b4", fontSize: 12, margin: "8px 0 0" }}>
            {t("dash.heroStatus")}
          </p>
          {job && (
            <p
              className="badge badge--green"
              style={{ display: "block", marginTop: 8, padding: 10 }}
            >
              {job}
            </p>
          )}
        </div>
      </section>
      {err && (
        <p
          className="badge badge--red"
          style={{ display: "block", padding: 10, marginBottom: 12 }}
        >
          ⚠ {err}
        </p>
      )}
      <div className="grid grid--4">
        {[
          [t("dash.khataGiven"), formatINR(d.totalKhataGivenToday)],
          [t("dash.recovered"), formatINR(d.totalRecoveredToday)],
          [t("dash.openDues"), String(d.openDuesCount)],
          [t("dash.needsReview"), String(d.needsReviewCount)],
        ].map(([l, v]) => (
          <div key={l} className="card">
            <div style={{ color: "#9aa7b4", fontSize: 13 }}>{l}</div>
            <div style={{ fontSize: 28, fontWeight: 900 }}>{v}</div>
          </div>
        ))}
      </div>
      <div className="grid grid--2" style={{ marginTop: 14 }}>
        <div className="card" style={{ textAlign: "center" }}>
          <h3>{t("dash.score")}</h3>
          <div
            className="score-ring"
            style={
              {
                "--p": `${clampScore(d.improvementScore)}%`,
              } as CSSProperties
            }
          >
            {d.improvementScore}
          </div>
          <p style={{ color: "#9aa7b4" }}>{t("dash.scoreSub")}</p>
        </div>
        <div className="card">
          <h3>{t("dash.topDemand")}</h3>
          {d.topDemand.map((x) => (
            <p key={x.id}>
              <b>{x.itemName}</b> — {x.count}× {t("common.asks")}{" "}
              <button
                className="btn btn--sm btn--ghost"
                onClick={() => navigate("/demand")}
              >
                {t("common.view")}
              </button>
            </p>
          ))}
          <h3>{t("dash.latestFeedback")}</h3>
          {d.latestFeedback.map((f) => (
            <p key={f.id}>
              “{f.excerpt}” <ConfidenceBadge c={f.confidence} />
            </p>
          ))}
        </div>
      </div>
      <div className="grid grid--3" style={{ marginTop: 14 }}>
        {(
          [
            ["/khata", `📒 ${t("dash.khataCard")}`, t("dash.khataCardSub")],
            ["/device", `🎙️ ${t("dash.deviceCard")}`, t("dash.deviceCardSub")],
            ["/chat", `🤖 ${t("dash.chatCard")}`, t("dash.chatCardSub")],
          ] as const
        ).map(([r, t, s]) => (
          <button
            key={r}
            className="card"
            style={{ textAlign: "left" }}
            onClick={() => navigate(r)}
          >
            <b style={{ fontSize: 17 }}>{t}</b>
            <br />
            <span style={{ color: "#9aa7b4" }}>{s}</span>
          </button>
        ))}
      </div>
    </div>
  );
}
