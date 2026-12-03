import { memo, useId } from "react";
import { ConfidenceSticker } from "@/components/confidence-sticker/confidence-sticker";
import { Button } from "@/components/ui/button/button";
import { Sticker } from "@/components/ui/sticker/sticker";
import { useLanguage } from "@/lib/i18n";
import type { DemandSignal } from "@/lib/types";
import s from "./demand-item.module.scss";

interface Props {
  item: DemandSignal;
  busy: boolean;
  /** Demo rows after a failed load: nothing to save, so no action. */
  readOnly: boolean;
  onMarkOrdered: (id: string) => void;
}

/** One missing item: what it is, the customer's words, how sure, and Mark Ordered. */
export const DemandItem = memo(function DemandItem({
  item,
  busy,
  readOnly,
  onMarkOrdered,
}: Props) {
  const { t } = useLanguage();
  const nameId = useId();
  const ordered = item.status === "FULFILLED";
  return (
    <div className={s["demand-item"]}>
      <span id={nameId} className={s["demand-item__name"]}>
        {item.itemName}
      </span>
      <span className={s["demand-item__asked"]}>
        {item.count === 1
          ? t("dash.askedOnce")
          : t("dash.asked", { count: item.count })}
      </span>
      {item.excerpt ? (
        <q className={s["demand-item__said"]}>{item.excerpt}</q>
      ) : null}
      <span className={s["demand-item__foot"]}>
        <ConfidenceSticker c={item.confidence} />
        {ordered ? (
          <Sticker tone="ok">{t("demand.ordered")}</Sticker>
        ) : readOnly ? null : (
          <Button
            size="sm"
            variant="secondary"
            icon="check"
            loading={busy}
            aria-describedby={nameId}
            onClick={() => onMarkOrdered(item.id)}
          >
            {t("demand.markOrdered")}
          </Button>
        )}
      </span>
    </div>
  );
});
