/**
 * GoogleButton (execution-plan v3 §3.5). Responsibility: the "Continue with Google" button
 * (white, outlined, the G mark then the label). Loading shows a spinner and ignores presses,
 * like Button. Must never: show a label that is not translated.
 */
import React from "react";
import { Pressable, Text } from "react-native";
import { font } from "../../design/fonts";
import { GoogleLogo } from "../../design/GoogleLogo";
import { border, color, fs, radius, space, tap } from "../../design/tokens";
import { Spinner } from "./Spinner";

/** Full-width Google sign-in button. */
export function GoogleButton({
  label,
  loading = false,
  disabled = false,
  onPress,
  testID,
}: {
  label: string;
  loading?: boolean;
  disabled?: boolean;
  onPress: () => void;
  testID?: string;
}): React.JSX.Element {
  return (
    <Pressable
      testID={testID}
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ busy: loading, disabled }}
      disabled={disabled}
      onPress={() => {
        if (!loading) onPress();
      }}
      style={{
        minHeight: tap.min,
        flexDirection: "row",
        alignItems: "center",
        justifyContent: "center",
        gap: space[3],
        paddingHorizontal: space[4],
        backgroundColor: color.surfaceRaised,
        borderWidth: border.thin,
        borderColor: color.textMuted,
        borderRadius: radius.pill,
        opacity: loading || disabled ? 0.6 : 1,
      }}
    >
      {loading ? <Spinner size="sm" /> : <GoogleLogo />}
      <Text
        style={{
          fontFamily: font("body", 700),
          fontSize: fs[15],
          color: color.text,
        }}
      >
        {label}
      </Text>
    </Pressable>
  );
}
