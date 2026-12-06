/**
 * EmptyState (guide §4). Responsibility: honest empty placeholder with a
 * dashed thin border. Must never: show sample/demo rows.
 */
import React from "react";
import { Text, View } from "react-native";
import { font } from "../../design/fonts";
import { border, color, fs, radius, space } from "../../design/tokens";
import { Icon, type IconName } from "./Icon";

/** Centred empty message with optional icon. */
export function EmptyState({
  title,
  icon = "info",
  children,
  testID,
}: {
  title: string;
  icon?: IconName;
  children?: React.ReactNode;
  testID?: string;
}): React.JSX.Element {
  return (
    <View
      testID={testID}
      style={{
        alignItems: "center",
        padding: space[8],
        borderWidth: border.thin,
        borderColor: color.border,
        borderStyle: "dashed",
        borderRadius: radius.md,
        gap: space[2],
      }}
    >
      <Icon name={icon} size="lg" color={color.textMuted} />
      <Text
        style={{
          fontFamily: font("body", 700),
          fontSize: fs[15],
          color: color.textMuted,
          textAlign: "center",
        }}
      >
        {title}
      </Text>
      {children}
    </View>
  );
}
