/**
 * Stat (guide §4). Responsibility: one-line KPI tile; the value shrinks to
 * fit and never wraps or clips. Must never: split a figure across lines.
 */
import React from "react";
import { Text, View } from "react-native";
import { font } from "../../design/fonts";
import { hardShadow } from "../../design/shadow";
import { border, color, fs, radius, space } from "../../design/tokens";

/** Stat tones mirroring the web. */
export type StatTone = "plain" | "highlight" | "ok" | "info" | "attention";

const BG: Record<StatTone, string> = {
  plain: color.surfaceRaised,
  highlight: color.highlight,
  ok: color.ok,
  info: color.info,
  attention: color.attention,
};

/**
 * KPI tile. Contract: value is exactly one line
 * (numberOfLines=1 + adjustsFontSizeToFit, floor 13px per guide §4).
 */
export function Stat({
  label,
  value,
  sub,
  tone = "plain",
  testID,
}: {
  label: string;
  value: string;
  sub?: string;
  tone?: StatTone;
  testID?: string;
}): React.JSX.Element {
  return (
    <View
      testID={testID}
      style={{
        flex: 1,
        backgroundColor: BG[tone],
        borderWidth: border.w,
        borderColor: color.border,
        borderRadius: radius.md,
        paddingVertical: space[3],
        paddingHorizontal: space[4],
        gap: space[1],
        ...hardShadow("md"),
      }}
    >
      <Text
        style={{
          fontFamily: font("body", 700),
          fontSize: fs[13],
          color: color.text,
        }}
      >
        {label}
      </Text>
      <Text
        testID={testID ? `${testID}-value` : undefined}
        numberOfLines={1}
        adjustsFontSizeToFit
        minimumFontScale={13 / 24}
        style={{
          fontFamily: font("mono", 600),
          fontSize: fs[24],
          color: color.text,
          fontVariant: ["tabular-nums"],
        }}
      >
        {value}
      </Text>
      {sub ? (
        <Text
          style={{
            fontFamily: font("body", 500),
            fontSize: fs[12],
            color: color.textMuted,
          }}
        >
          {sub}
        </Text>
      ) : null}
    </View>
  );
}
