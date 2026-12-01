import { clampScore } from "@/lib/helpers";
import type { ScoreFactor } from "@/lib/types";

export function ScoreBreakdown({ factors }: { factors: ScoreFactor[] }) {
  return (
    <>
      {factors.map((f) => (
        <div key={f.key} style={{ textAlign: "left", marginTop: 8 }}>
          <div
            style={{
              display: "flex",
              justifyContent: "space-between",
              fontSize: 13,
            }}
          >
            <span>{f.label}</span>
            <b>{f.value}</b>
          </div>
          <div className="progress">
            <div
              className="progress__bar"
              style={{ width: `${clampScore(f.value)}%` }}
            />
          </div>
        </div>
      ))}
    </>
  );
}
