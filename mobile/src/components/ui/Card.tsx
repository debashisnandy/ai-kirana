/**
 * Card (guide §4). Responsibility: white lg-radius panel with ink border,
 * md hard shadow, thin-ruled header. Must never: nest shadows/elevation.
 */
import React from "react";
import { Text, View } from "react-native";
import { font } from "../../design/fonts";
import { hardShadow } from "../../design/shadow";
import { border, color, fs, radius, space } from "../../design/tokens";

/** Card container. */
export function Card({
  children,
  testID,
}: {
  children: React.ReactNode;
  testID?: string;
}): React.JSX.Element {
  return (
    <View
      testID={testID}
      style={{
        backgroundColor: color.surfaceRaised,
        borderWidth: border.w,
        borderColor: color.border,
        borderRadius: radius.lg,
        ...hardShadow("md"),
      }}
    >
      {children}
    </View>
  );
}

/** Card header: 800 title with a thin bottom rule. */
Card.Header = function CardHeader({
  children,
}: {
  children: React.ReactNode;
}): React.JSX.Element {
  return (
    <View
      style={{
        padding: space[4],
        borderBottomWidth: border.thin,
        borderBottomColor: color.border,
      }}
    >
      {typeof children === "string" ? (
        <Text
          style={{
            fontFamily: font("body", 800),
            fontSize: fs[15],
            color: color.text,
          }}
        >
          {children}
        </Text>
      ) : (
        children
      )}
    </View>
  );
};

/** Card body with standard padding. */
Card.Body = function CardBody({
  children,
}: {
  children: React.ReactNode;
}): React.JSX.Element {
  return <View style={{ padding: space[4] }}>{children}</View>;
};
