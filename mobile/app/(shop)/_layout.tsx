/**
 * Shop layout (thin). Responsibility: wrap tab routes in the AppShell and
 * own the shared Process Now action. Must never: hold screen data logic,
 * or run Process Now while chunks are still uploading (W5 gate lives in
 * runProcessNow against the queue W3 connects via setProcessNowQueue).
 */
import { useQueryClient } from "@tanstack/react-query";
import { Slot } from "expo-router";
import React, { useCallback, useState } from "react";
import { AppShell } from "../../src/components/layouts/app-shell/AppShell";
import { useToast } from "../../src/components/ui/Toast";
import { useSession } from "../../src/features/auth/session";
import {
  isProcessing,
  processingKey,
  useProcessingStatus,
} from "../../src/features/processing/status";
import { runProcessNow } from "../../src/features/processing/processNow";
import { api } from "../../src/lib/client";
import { shopDate } from "../../src/lib/dates";
import { useLanguage } from "../../src/lib/i18n";

/** Shop tab layout with the book shell. */
export default function ShopLayout(): React.JSX.Element {
  const { shop } = useSession();
  const { t } = useLanguage();
  const toast = useToast();
  const qc = useQueryClient();
  const [busy, setBusy] = useState(false);
  const date = shopDate(shop?.timezone ?? "Asia/Kolkata").iso;
  const status = useProcessingStatus(shop?.id ?? "", date);
  const onProcessNow = useCallback(() => {
    // Nothing to process without a signed-in shop (the gate is opening Login).
    if (!shop) return;
    const shopId = shop.id;

    setBusy(true);
    void runProcessNow({
      api,
      shopId,
      date,
      onAccepted: (job) => qc.setQueryData(processingKey(shopId, date), job),
      pendingMessage: t("process.pendingUpload"),
      resultMessage: (r) =>
        t("process.result", {
          state: r.triggerProcessing.stage
            ? t(`stage.${r.triggerProcessing.stage}`)
            : r.triggerProcessing.state,
          message: r.triggerProcessing.message ?? "",
        }),
      failedMessage: (error) => t("process.failed", { error }),
      toast,
      invalidateOnDone: () => {
        void qc.invalidateQueries({ queryKey: ["dashboard"] });
        void qc.invalidateQueries({ queryKey: ["review"] });
        void qc.invalidateQueries({ queryKey: ["dues"] });
      },
    }).finally(() => setBusy(false));
  }, [shop, date, t, toast, qc]);
  return (
    <AppShell
      onProcessNow={onProcessNow}
      processBusy={busy || isProcessing(status)}
      processStatus={status?.stage ? t(`stage.${status.stage}`) : undefined}
    >
      <Slot />
    </AppShell>
  );
}
