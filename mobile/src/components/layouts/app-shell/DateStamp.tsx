/**
 * DateStamp (guide §5.1). Responsibility: rotated mono date stamp in the
 * shop time zone. Must never: use the phone's zone for the date.
 */
import React from "react";
import { Text, View } from "react-native";
import { font } from "../../../design/fonts";
import { border, color, fs, radius, space } from "../../../design/tokens";
import { dateStamp, longDate, useShopDate } from "../../../lib/dates";

/** Rotated (-2°) shop-local date stamp with long-date a11y label. */
export function DateStamp({
  timezone,
  lang,
}: {
  timezone: string;
  lang: string;
}): React.JSX.Element {
  const d = useShopDate(timezone);
  return (
    <View
      accessibilityLabel={longDate(d, lang)}
      style={{
        borderWidth: border.w,
        borderColor: color.onBinding,
        borderRadius: radius.sm,
        paddingVertical: space[1],
        paddingHorizontal: space[3],
        transform: [{ rotate: "-2deg" }],
      }}
    >
      <Text
        style={{
          fontFamily: font("mono", 600),
          fontSize: fs[13],
          color: color.onBinding,
          fontVariant: ["tabular-nums"],
        }}
      >
        {dateStamp(d)}
      </Text>
    </View>
  );
}
