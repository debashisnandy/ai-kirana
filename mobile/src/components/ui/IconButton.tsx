/**
 * IconButton (guide §4). Responsibility: square icon-only action, 52/44px,
 * white bg, small hard shadow. Must never: render without a label.
 */
import React, { useState } from "react";
import { Pressable } from "react-native";
import { hardShadow } from "../../design/shadow";
import { border, color, radius, tap } from "../../design/tokens";
import { Icon, type IconName } from "./Icon";
import { useReducedMotion } from "./useReducedMotion";

/** Icon-only button; label is required for screen readers. */
export function IconButton({
  icon,
  label,
  variant = "secondary",
  size = "md",
  onPress,
  testID,
}: {
  icon: IconName;
  label: string;
  variant?: "primary" | "danger" | "ghost" | "secondary";
  size?: "md" | "sm";
  onPress?: () => void;
  testID?: string;
}): React.JSX.Element {
  const reduced = useReducedMotion();
  const [pressed, setPressed] = useState(false);
  const dim = size === "md" ? tap.min : tap.sm;
  const bg =
    variant === "primary"
      ? color.highlight
      : variant === "danger"
        ? color.credit
        : color.surfaceRaised;
  const fg = variant === "danger" ? color.surfaceRaised : color.text;
  return (
    <Pressable
      testID={testID}
      accessibilityRole="button"
      accessibilityLabel={label}
      onPress={onPress}
      onPressIn={() => setPressed(true)}
      onPressOut={() => setPressed(false)}
      style={{
        width: dim,
        height: dim,
        alignItems: "center",
        justifyContent: "center",
        backgroundColor: variant === "ghost" ? "transparent" : bg,
        borderWidth: variant === "ghost" ? 0 : border.w,
        borderColor: color.border,
        borderRadius: radius.md,
        transform:
          pressed && !reduced ? [{ translateX: 3 }, { translateY: 3 }] : [],
        ...(variant === "ghost" ? {} : hardShadow("sm")),
      }}
    >
      <Icon name={icon} size="md" color={fg} />
    </Pressable>
  );
}
