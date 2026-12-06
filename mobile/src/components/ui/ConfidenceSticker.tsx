/**
 * ConfidenceSticker (guide §4). Responsibility: "{pct}% sure" pill, adding
 * " • Needs Review" below 0.6. Must never: hide low confidence.
 */
import React from "react";
import {
  confidenceBand,
  confidencePercent,
  needsReview,
} from "../../lib/helpers";
import { translate } from "../../lib/i18n";
import { Sticker } from "./Sticker";

/** Confidence pill; language defaults to en-IN for pure/test use. */
export function ConfidenceSticker({
  confidence,
  lang = "en-IN",
  testID,
}: {
  confidence: number;
  lang?: string;
  testID?: string;
}): React.JSX.Element {
  const band = confidenceBand(confidence);
  const tone =
    band === "high" ? "check" : band === "medium" ? "info" : "review";
  const text =
    `${confidencePercent(confidence)}% ${translate(lang, "common.sure")}` +
    (needsReview(confidence)
      ? ` • ${translate(lang, "common.needsReview")}`
      : "");
  return (
    <Sticker tone={tone} testID={testID ?? "confidence-sticker"}>
      {text}
    </Sticker>
  );
}
