import { Button } from "@/components/ui/button/button";
import { Dialog } from "@/components/ui/dialog/dialog";
import { formatINR } from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import type { KhataEntry } from "@/lib/types";
import type { AskedAction } from "../hooks/use-khata-ledger";
import s from "./khata-confirm-dialog.module.scss";

interface Props {
  asked: AskedAction | null;
  row: KhataEntry | undefined;
  busy: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}

/**
 * Confirms Mark Paid or Dismiss before anything is sent. It stays open while the
 * server works, then closes; only after that does the row change (§6.5).
 */
export function KhataConfirmDialog({
  asked,
  row,
  busy,
  onCancel,
  onConfirm,
}: Props) {
  const { t } = useLanguage();
  const paid = asked?.kind === "paid";
  const vars = {
    customer: row?.customerName ?? "",
    amount: formatINR(row?.amount ?? null),
  };
  return (
    <Dialog
      open={!!asked && !!row}
      // Escape, the close button and the backdrop wait for the server too.
      onClose={busy ? () => {} : onCancel}
      title={t(paid ? "khata.askPaidTitle" : "khata.askDismissTitle")}
      closeLabel={t("common.close")}
    >
      <p className={s["confirm__body"]}>
        {t(paid ? "khata.askPaidBody" : "khata.askDismissBody", vars)}
      </p>
      <div className={s["confirm__actions"]}>
        <Button variant="secondary" onClick={onCancel} disabled={busy}>
          {t("common.cancel")}
        </Button>
        <Button
          variant={paid ? "primary" : "danger"}
          loading={busy}
          onClick={onConfirm}
        >
          {t(paid ? "common.markPaid" : "common.dismiss")}
        </Button>
      </div>
    </Dialog>
  );
}
