import { ConfidenceBadge } from "@/components/confidence-badge/confidence-badge";
import type { FeedbackEntry } from "@/lib/types";

export function FeedbackCard({ entry }: { entry: FeedbackEntry }) {
  return (
    <div
      className={`feedback-card feedback-card--${entry.sentiment.toLowerCase()}`}
    >
      <span className="badge">{entry.category}</span>{" "}
      <span className="badge">{entry.sentiment}</span>{" "}
      <ConfidenceBadge c={entry.confidence} />
      <p>
        <b>{entry.text}</b>
      </p>
      <p style={{ color: "#9aa7b4", fontStyle: "italic" }}>“{entry.excerpt}”</p>
    </div>
  );
}
