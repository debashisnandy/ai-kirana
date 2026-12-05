/**
 * ScoreBadge (guide §4). Responsibility: 96px haldi circle score, rotated
 * -8°, mono value. Must never: show a score the server did not send.
 */
import React from "react";
import { Text, View } from "react-native";
import { font } from "../../design/fonts";
import { hardShadow } from "../../design/shadow";
import { border, color, fs, radius } from "../../design/tokens";
import { clampScore } from "../../lib/helpers";

/** Circular score badge; value clamped 0–100. */
export function ScoreBadge({
  score,
  label,
  testID,
}: {
  score: number;
  label: string;
  testID?: string;
}): React.JSX.Element {
  return (
    <View
      testID={testID}
      style={{
        width: 96,
        height: 96,
        borderRadius: radius.pill,
        backgroundColor: color.highlight,
        borderWidth: border.w,
        borderColor: color.border,
        alignItems: "center",
        justifyContent: "center",
        transform: [{ rotate: "-8deg" }],
        ...hardShadow("md"),
      }}
    >
      <Text
        style={{
          fontFamily: font("mono", 600),
          fontSize: fs[32],
          color: color.text,
          fontVariant: ["tabular-nums"],
        }}
      >
        {clampScore(score)}
      </Text>
      <Text
        style={{
          fontFamily: font("body", 700),
          fontSize: fs[12],
          color: color.text,
        }}
      >
        {label}
      </Text>
    </View>
  );
}
