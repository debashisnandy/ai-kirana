/**
 * AppLogo. Responsibility: the brand lock-up, the book mark above the English wordmark
 * "Voice Book Keeper" (the product name is not translated). `tone` picks the wordmark colour
 * for the red binding background or a paper surface.
 * Must never: translate or abbreviate the name.
 */
import React from "react";
import { Text, View } from "react-native";
import { AppMark } from "../../design/AppMark";
import { font } from "../../design/fonts";
import { color, fs, space } from "../../design/tokens";

/** Brand name, shown in English in every language. */
export const APP_NAME = "Voice Book Keeper";

/** Mark + wordmark, centred. */
export function AppLogo({
  size = 112,
  tone = "onBinding",
}: {
  size?: number;
  tone?: "onBinding" | "onSurface";
}): React.JSX.Element {
  return (
    <View style={{ alignItems: "center", gap: space[4] }}>
      <AppMark size={size} />
      <Text
        accessibilityRole="header"
        style={{
          fontFamily: font("body", 800),
          fontSize: fs[32],
          letterSpacing: -0.64,
          textAlign: "center",
          color: tone === "onBinding" ? color.onBinding : color.text,
        }}
      >
        {APP_NAME}
      </Text>
    </View>
  );
}
