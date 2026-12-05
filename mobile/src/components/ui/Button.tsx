/**
 * Button (guide §4). Responsibility: primary/secondary/danger/ghost
 * actions with hard shadow and press translate.
 * Must never: use elevation/blur, or shrink below its tap token.
 */
import React, { useState } from "react";
import { Pressable, Text, View } from "react-native";
import { font } from "../../design/fonts";
import { hardShadow } from "../../design/shadow";
import {
  border,
  color,
  fs,
  motion,
  radius,
  space,
  tap,
} from "../../design/tokens";
import { Icon, type IconName } from "./Icon";
import { Spinner } from "./Spinner";
import { useReducedMotion } from "./useReducedMotion";

/** Button variants mirroring the web. */
export type ButtonVariant = "primary" | "secondary" | "danger" | "ghost";
/** Button sizes mirroring the web. */
export type ButtonSize = "md" | "sm";

const BG: Record<ButtonVariant, string> = {
  primary: color.highlight,
  secondary: color.surfaceRaised,
  danger: color.credit,
  ghost: "transparent",
};
const FG: Record<ButtonVariant, string> = {
  primary: color.text,
  secondary: color.text,
  danger: color.surfaceRaised,
  ghost: color.text,
};

/**
 * Action button. Contract: loading shows a spinner, keeps layout, ignores
 * presses and sets busy (not disabled). Disabled uses 0.55 opacity.
 * Side effects: none besides onPress.
 */
export function Button({
  variant = "primary",
  size = "md",
  icon,
  loading = false,
  block = false,
  disabled = false,
  label,
  onPress,
  testID,
}: {
  variant?: ButtonVariant;
  size?: ButtonSize;
  icon?: IconName;
  loading?: boolean;
  block?: boolean;
  disabled?: boolean;
  label: string;
  onPress?: () => void;
  testID?: string;
}): React.JSX.Element {
  const reduced = useReducedMotion();
  const [pressed, setPressed] = useState(false);
  const ghost = variant === "ghost";
  return (
    <Pressable
      testID={testID}
      accessibilityRole="button"
      accessibilityState={{ busy: loading, disabled }}
      disabled={disabled}
      onPress={() => {
        if (!loading) onPress?.();
      }}
      onPressIn={() => setPressed(true)}
      onPressOut={() => setPressed(false)}
      style={{
        minHeight: size === "md" ? tap.min : tap.sm,
        paddingVertical: space[1],
        paddingHorizontal: size === "md" ? space[5] : space[3],
        backgroundColor: BG[variant],
        borderWidth: ghost ? 0 : border.w,
        borderColor: color.border,
        borderRadius: radius.md,
        opacity: disabled ? 0.55 : 1,
        alignSelf: block ? "stretch" : "flex-start",
        transform:
          pressed && !reduced ? [{ translateX: 3 }, { translateY: 3 }] : [],
        ...(ghost ? {} : hardShadow(pressed ? "sm" : "md")),
      }}
    >
      <View
        style={{
          flexDirection: "row",
          alignItems: "center",
          justifyContent: "center",
          gap: space[2],
        }}
      >
        {loading ? (
          <Spinner size="sm" />
        ) : icon ? (
          <Icon name={icon} size="sm" color={FG[variant]} />
        ) : null}
        <Text
          style={{
            color: FG[variant],
            fontFamily: font("body", 800),
            fontSize: size === "md" ? fs[15] : fs[13],
          }}
        >
          {label}
        </Text>
      </View>
    </Pressable>
  );
}

/** Motion token re-export guard (press duration is 100ms per §3.3). */
export const BUTTON_PRESS_MS = motion.press;
