/**
 * Ledger (guide §4). Responsibility: ruled-paper list with the double red
 * margin line. Must never: drop the margin column or truncate amounts.
 */
import React from "react";
import { Text, View } from "react-native";
import { font } from "../../design/fonts";
import {
  border,
  color,
  fs,
  ledgerMargin,
  radius,
  space,
} from "../../design/tokens";

/** Ledger container; `inset` drops the outer border (inside a Card). */
export function Ledger({
  label,
  variant = "boxed",
  children,
  testID,
}: {
  label: string;
  variant?: "boxed" | "inset";
  children: React.ReactNode;
  testID?: string;
}): React.JSX.Element {
  return (
    <View
      testID={testID}
      accessibilityLabel={label}
      style={{
        backgroundColor: color.surfaceRaised,
        borderWidth: variant === "boxed" ? border.w : 0,
        borderColor: color.border,
        borderRadius: radius.md,
        overflow: "hidden",
      }}
    >
      <View
        style={{
          position: "absolute",
          top: 0,
          bottom: 0,
          left: ledgerMargin - 13,
          width: 2,
          backgroundColor: color.marginLine,
        }}
      />
      <View
        style={{
          position: "absolute",
          top: 0,
          bottom: 0,
          left: ledgerMargin - 8,
          width: 1,
          backgroundColor: color.marginLine,
        }}
      />
      {children}
    </View>
  );
}

/** Ledger column head (hidden on phones; kept for tablet parity). */
Ledger.Head = function LedgerHead({
  children,
}: {
  children: React.ReactNode;
}): React.JSX.Element {
  return (
    <View style={{ flexDirection: "row", paddingVertical: space[2] }}>
      <Text
        style={{
          fontFamily: font("body", 700),
          fontSize: fs[12],
          color: color.textMuted,
        }}
      >
        {children}
      </Text>
    </View>
  );
};

/** Ledger row: 56px margin column + body, thin rule separator. */
Ledger.Row = function LedgerRow({
  margin,
  children,
  testID,
}: {
  margin: string;
  children: React.ReactNode;
  testID?: string;
}): React.JSX.Element {
  return (
    <View
      testID={testID}
      style={{
        flexDirection: "row",
        borderBottomWidth: border.thin,
        borderBottomColor: color.rule,
        paddingVertical: space[3],
        paddingRight: space[4],
      }}
    >
      <View
        style={{
          width: ledgerMargin,
          alignItems: "center",
          paddingTop: space[1],
        }}
      >
        <Text
          style={{
            fontFamily: font("mono", 600),
            fontSize: fs[12],
            color: color.textMuted,
            fontVariant: ["tabular-nums"],
            textAlign: "center",
          }}
        >
          {margin}
        </Text>
      </View>
      <View style={{ flex: 1, gap: space[1] }}>{children}</View>
    </View>
  );
};
