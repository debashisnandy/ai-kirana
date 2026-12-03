import { Stamp } from "@/components/ui/stamp/stamp";
import { DECORATIVE } from "@/design/decorative";
import { useLanguage } from "@/lib/i18n";
import { useTriggerProcessing } from "../api/trigger-processing";
import s from "./day-closed-stamp.module.scss";

/**
 * Motion #7: the "আজকের হিসাব" rubber stamp lands when today's processing
 * finishes. Only for a run that finished while this page was open: nothing on
 * failure, and no replay when the owner comes back later (§6.1).
 */
export function DayClosedStamp() {
  const { t } = useLanguage();
  const { data } = useTriggerProcessing();
  if (data?.state !== "DONE") return null;
  return (
    <Stamp tone="closed" size="lg" enter>
      <span className={s["day-closed__mark"]} aria-hidden="true">
        {DECORATIVE.dayClosed}
      </span>
      <span className={s["day-closed__spoken"]}>{t("dash.dayClosed")}</span>
    </Stamp>
  );
}
