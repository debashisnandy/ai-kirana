/**
 * Notice (guide §4). Responsibility: inline warning/error/info banner.
 * Must never: replace a failed load with demo data.
 */
import React from "react";
import { Text, View } from "react-native";
import { font } from "../../design/fonts";
import { border, color, fs, radius, space } from "../../design/tokens";

/** Notice tones mirroring the web. */
export type NoticeTone = "warning" | "error" | "info";

const BG: Record<NoticeTone, string> = {
  warning: color.reviewBg,
  error: color.dangerBg,
  info: color.info,
};

/** Banner; error tone announces as an alert. */
export function Notice({
  tone = "info",
  children,
  testID,
}: {
  tone?: NoticeTone;
  children: React.ReactNode;
  testID?: string;
}): React.JSX.Element {
  return (
    <View
      testID={testID}
      accessibilityRole={tone === "error" ? "alert" : undefined}
      style={{
        backgroundColor: BG[tone],
        borderWidth: border.w,
        borderColor: color.border,
        borderRadius: radius.md,
        padding: space[3],
      }}
    >
      <Text
        style={{
          fontFamily: font("body", 600),
          fontSize: fs[14],
          color: color.text,
        }}
      >
        {children}
      </Text>
    </View>
  );
}
