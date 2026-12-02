import { useEffect, useRef } from "react";
import { Button } from "@/components/ui/button/button";
import { useToast } from "@/components/ui/toast/toast-context";
import { errorMessage } from "@/lib/errors";
import { useLanguage } from "@/lib/i18n";
import { useTriggerProcessing } from "../api/trigger-processing";

/**
 * Runs today's audio through the pipeline. It lives in the app shell, so it is
 * on every page. The result arrives as a toast; one id means a new run replaces
 * the old message instead of stacking.
 */
export function ProcessNowButton() {
  const { t } = useLanguage();
  const toast = useToast();
  const { trigger, data, error, isPending } = useTriggerProcessing();
  const toasted = useRef<unknown>(null);
  useEffect(() => {
    if (data && toasted.current !== data) {
      toasted.current = data;
      toast.show({
        id: "process-now",
        tone: "success",
        message: t("process.result", {
          state: data.state,
          message: data.message ?? "",
        }).replace(/:\s*$/, ""),
      });
    }
  }, [data, toast, t]);
  useEffect(() => {
    if (error && toasted.current !== error) {
      toasted.current = error;
      toast.show({
        id: "process-now",
        tone: "error",
        message: t("process.failed", {
          error: errorMessage(error, t("common.emptyReply")),
        }),
      });
    }
  }, [error, toast, t]);
  return (
    <Button
      variant="primary"
      icon="play"
      block
      loading={isPending}
      onClick={trigger}
    >
      {isPending ? t("process.running") : t("dash.processNow")}
    </Button>
  );
}
