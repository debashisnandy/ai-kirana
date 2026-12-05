/**
 * Shop layout (thin). Responsibility: wrap tab routes in the AppShell and
 * own the shared Process Now action. Must never: hold screen data logic.
 */
import { useQueryClient } from "@tanstack/react-query";
import { Slot } from "expo-router";
import React, { useCallback, useState } from "react";
import { AppShell } from "../../src/components/layouts/app-shell/AppShell";
import { useToast } from "../../src/components/ui/Toast";
import { useSession } from "../../src/features/auth/session";
import { processNow } from "../../src/features/processing/processNow";
import { api } from "../../src/lib/client";
import { config } from "../../src/lib/config";
import { shopDate } from "../../src/lib/dates";
import { useLanguage } from "../../src/lib/i18n";

/** Shop tab layout with the book shell. */
export default function ShopLayout(): React.JSX.Element {
  const { shop } = useSession();
  const { t } = useLanguage();
  const toast = useToast();
  const qc = useQueryClient();
  const [busy, setBusy] = useState(false);
  const onProcessNow = useCallback(() => {
    const shopId = shop?.id ?? config.shopId;
    const tz = shop?.timezone ?? "Asia/Kolkata";
    const date = shopDate(tz).iso;
    setBusy(true);
    processNow(api, shopId, date)
      .then((r) => {
        toast.success(
          t("process.result", {
            state: r.triggerProcessing.state,
            message: r.triggerProcessing.message ?? "",
          }),
        );
        if (r.triggerProcessing.state === "DONE") {
          void qc.invalidateQueries({ queryKey: ["dashboard"] });
          void qc.invalidateQueries({ queryKey: ["review"] });
          void qc.invalidateQueries({ queryKey: ["dues"] });
        }
      })
      .catch((e: Error) =>
        toast.error(t("process.failed", { error: e.message })),
      )
      .finally(() => setBusy(false));
  }, [shop, t, toast, qc]);
  return (
    <AppShell onProcessNow={onProcessNow} processBusy={busy}>
      <Slot />
    </AppShell>
  );
}
