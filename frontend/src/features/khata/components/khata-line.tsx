import { memo, useId } from "react";
import { ConfidenceSticker } from "@/components/confidence-sticker/confidence-sticker";
import { Button } from "@/components/ui/button/button";
import { Stamp } from "@/components/ui/stamp/stamp";
import { DECORATIVE } from "@/design/decorative";
import { formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import type { KhataEntry } from "@/lib/types";
import type { AskedAction } from "../hooks/use-khata-ledger";
import { ReviewDetails } from "./review-details";
import s from "./khata-line.module.scss";

interface Props {
  entry: KhataEntry;
  /** Marked paid in this visit: the PAID stamp lands instead of just being there. */
  justPaid: boolean;
  /** A request for this row is on its way: its buttons wait. */
  busy: boolean;
  /** Demo rows after a failed load: nothing to send, so no actions. */
  readOnly: boolean;
  onAsk: (action: AskedAction) => void;
  onConfirm: (id: string) => void;
}

const itemsText = (e: KhataEntry) =>
  e.items
    .map((i) => (i.quantity ? `${i.name} ${i.quantity}` : i.name))
    .join(", ");

/** One khata entry on the ledger: who, what, how much, how sure, what it was, and the action. */
export const KhataLine = memo(function KhataLine({
  entry: e,
  justPaid,
  busy,
  readOnly,
  onAsk,
  onConfirm,
}: Props) {
  // Screen readers moving between buttons hear whose entry each one is for.
  const whoId = useId();
  const { t, lang } = useLanguage();
  const paid =
    e.type === "CREDIT" &&
    !!e.amount &&
    e.amount > 0 &&
    (e.paidAmount ?? 0) >= e.amount;
  return (
    <div className={s["khata-line"]}>
      <span id={whoId} className={s["khata-line__who"]}>
        {e.customerName}
      </span>
      <span className={s["khata-line__amount"]} data-type={e.type}>
        {e.type === "PAYMENT" ? "+" : ""}
        {formatINR(e.amount)}
      </span>
      <span className={s["khata-line__what"]}>
        {e.type === "PAYMENT" ? t("common.payment") : itemsText(e)}
        {e.dueHint ? ` · ${t("common.due")}: ${e.dueHint}` : ""}
      </span>
      {/* The words the entry came from: the owner can check the AI. */}
      {e.evidence ? null : <q className={s["khata-line__said"]}>{e.excerpt}</q>}
      <span className={s["khata-line__foot"]}>
        <ConfidenceSticker c={e.confidence} />
        <span className={s["khata-line__actions"]}>
          {readOnly ? null : e.needsReview ? (
            <>
              <Button
                size="sm"
                icon="check"
                loading={busy}
                disabled={!!e.reviewReasons?.length}
                aria-describedby={whoId}
                onClick={() => onConfirm(e.id)}
              >
                {t("common.confirm")}
              </Button>
              <Button
                size="sm"
                variant="secondary"
                disabled={busy}
                aria-describedby={whoId}
                onClick={() => onAsk({ kind: "dismiss", id: e.id })}
              >
                {t("common.dismiss")}
              </Button>
            </>
          ) : paid ? (
            // Motion #1: the stamp replaces the button, only after the server confirmed.
            <Stamp tone="paid" enter={justPaid || undefined}>
              {t("khata.paidStamp")}
              {lang.startsWith("bn") ? null : (
                // Ornament; in Bengali the word itself is already জমা.
                <span className={s["khata-line__deco"]} aria-hidden="true">
                  {" "}
                  {DECORATIVE.paid}
                </span>
              )}
            </Stamp>
          ) : e.type === "CREDIT" ? (
            <Button
              size="sm"
              variant="secondary"
              loading={busy}
              aria-describedby={whoId}
              onClick={() => onAsk({ kind: "paid", id: e.id })}
            >
              {t("common.markPaid")}
            </Button>
          ) : null}
        </span>
      </span>
      {e.evidence || e.reviewReasons?.length ? (
        <ReviewDetails entry={e} />
      ) : null}
    </div>
  );
});
