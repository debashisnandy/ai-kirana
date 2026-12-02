import { Sticker, type StickerTone } from "@/components/ui/sticker/sticker";
import { confidenceBand, confidencePercent, needsReview } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";

const TONES: Record<string, StickerTone> = {
  high: "check",
  medium: "info",
  review: "review",
};

/** Domain wrapper: confidence logic + translation, rendered as a Sticker. */
export function ConfidenceSticker({ c }: { c: number }) {
  const { t } = useLanguage();
  const band = confidenceBand(c);
  return (
    <Sticker tone={TONES[band]}>
      {confidencePercent(c)}% {t("common.sure")}
      {needsReview(c) ? ` • ${t("common.needsReview")}` : ""}
    </Sticker>
  );
}
