/**
 * Field + Input (guide §4). Responsibility: labelled text input with
 * hint/error text and red error border. Must never: hide an error.
 */
import React from "react";
import { Text, TextInput, View } from "react-native";
import { font } from "../../design/fonts";
import { border, color, fs, radius, space, tap } from "../../design/tokens";

/** Labelled field wrapper; error wins over hint. */
export function Field({
  label,
  error,
  hint,
  children,
}: {
  label: string;
  error?: string;
  hint?: string;
  children: React.ReactNode;
}): React.JSX.Element {
  return (
    <View style={{ gap: space[1] }}>
      <Text
        style={{
          fontFamily: font("body", 700),
          fontSize: fs[14],
          color: color.text,
        }}
      >
        {label}
      </Text>
      {children}
      {error ? (
        <Text
          accessibilityRole="alert"
          style={{
            fontFamily: font("body", 700),
            fontSize: fs[13],
            color: color.credit,
          }}
        >
          {error}
        </Text>
      ) : hint ? (
        <Text
          style={{
            fontFamily: font("body", 500),
            fontSize: fs[13],
            color: color.textMuted,
          }}
        >
          {hint}
        </Text>
      ) : null}
    </View>
  );
}

/** Text input; invalid=true switches the border to credit red. */
export function Input({
  invalid = false,
  testID,
  ...props
}: React.ComponentProps<typeof TextInput> & {
  invalid?: boolean;
}): React.JSX.Element {
  return (
    <TextInput
      testID={testID}
      placeholderTextColor={color.textMuted}
      style={{
        minHeight: tap.min,
        paddingHorizontal: space[3],
        backgroundColor: color.surfaceRaised,
        borderWidth: border.w,
        borderColor: invalid ? color.credit : color.border,
        borderRadius: radius.md,
        fontFamily: font("body", 500),
        fontSize: fs[15],
        color: color.text,
      }}
      {...props}
    />
  );
}
