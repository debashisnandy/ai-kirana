/**
 * Sticker (guide §4). Responsibility: pill status label, thin ink border.
 * Must never: convey status by colour alone (text is always present).
 */
import React from "react";
import { Text, View } from "react-native";
import { font } from "../../design/fonts";
import { border, color, fs, radius, space } from "../../design/tokens";

/** Sticker tones mirroring the web. */
export type StickerTone =
  "check" | "ok" | "review" | "danger" | "info" | "neutral";

const BG: Record<StickerTone, string> = {
  check: color.ok,
  ok: color.ok,
  review: color.review,
  danger: color.dangerBg,
  info: color.info,
  neutral: color.surfaceRaised,
};

/** Pill label. Contract: 13/700, thin border, pill radius. */
export function Sticker({
  tone = "neutral",
  children,
  testID,
}: {
  tone?: StickerTone;
  children: React.ReactNode;
  testID?: string;
}): React.JSX.Element {
  return (
    <View
      testID={testID}
      style={{
        alignSelf: "flex-start",
        backgroundColor: BG[tone],
        borderWidth: border.thin,
        borderColor: color.border,
        borderRadius: radius.pill,
        paddingVertical: space[1],
        paddingHorizontal: space[2],
      }}
    >
      <Text
        style={{
          fontFamily: font("body", 700),
          fontSize: fs[13],
          color: color.text,
        }}
      >
        {children}
      </Text>
    </View>
  );
}
