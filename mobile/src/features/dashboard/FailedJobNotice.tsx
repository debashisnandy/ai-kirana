/**
 * FAILED-job notice (guide §8.2). Responsibility: "Report delayed — retry"
 * for a FAILED last job only. Must never: show for any other state.
 */
import React from "react";
import { View } from "react-native";
import { space } from "../../design/tokens";
import { Button } from "../../components/ui/Button";
import { Notice } from "../../components/ui/Notice";
import { isFailedJob } from "../processing/processNow";

/** Warning + Retry when the last processing job FAILED. */
export function FailedJobNotice({
  state,
  label,
  retryLabel,
  onRetry,
}: {
  state: string | null | undefined;
  label: string;
  retryLabel: string;
  onRetry: () => void;
}): React.JSX.Element | null {
  if (!isFailedJob(state)) return null;
  return (
    <View style={{ gap: space[2] }}>
      <Notice tone="warning" testID="failed-job-notice">
        {label}
      </Notice>
      <Button
        size="sm"
        label={retryLabel}
        onPress={onRetry}
        testID="failed-job-retry"
      />
    </View>
  );
}
