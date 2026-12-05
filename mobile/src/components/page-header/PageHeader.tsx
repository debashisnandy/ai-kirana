/**
 * PageHeader (guide §4). Responsibility: screen title (800/24, tight
 * tracking), muted sub, optional right aside.
 * Must never: duplicate the shell header.
 */
import React from "react";
import { Text, View } from "react-native";
import { font } from "../../design/fonts";
import { color, fs, space } from "../../design/tokens";

/** Screen title block with optional aside. */
export function PageHeader({
  title,
  sub,
  children,
  testID,
}: {
  title: string;
  sub?: string;
  children?: React.ReactNode;
  testID?: string;
}): React.JSX.Element {
  return (
    <View
      testID={testID}
      style={{
        flexDirection: "row",
        flexWrap: "wrap",
        alignItems: "flex-start",
        justifyContent: "space-between",
        gap: space[3],
      }}
    >
      <View style={{ flex: 1, minWidth: 200 }}>
        <Text
          style={{
            fontFamily: font("body", 800),
            fontSize: fs[24],
            letterSpacing: -0.48,
            color: color.text,
          }}
        >
          {title}
        </Text>
        {sub ? (
          <Text
            style={{
              fontFamily: font("body", 500),
              fontSize: fs[14],
              color: color.textMuted,
              marginTop: space[1],
            }}
          >
            {sub}
          </Text>
        ) : null}
      </View>
      {children}
    </View>
  );
}
