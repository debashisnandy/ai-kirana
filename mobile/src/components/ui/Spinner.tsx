/**
 * Spinner (guide §4). Responsibility: loading ring (thin ink ring, haldi
 * top segment); pulses under reduced motion. Must never: spin when idle.
 */
import React, { useEffect, useState } from "react";
import { Animated, Easing, View } from "react-native";
import { border, color, motion } from "../../design/tokens";
import { useReducedMotion } from "./useReducedMotion";

/** Loading spinner; size sm=14, md=20, lg=32. */
export function Spinner({
  size = "md",
  testID,
}: {
  size?: "sm" | "md" | "lg";
  testID?: string;
}): React.JSX.Element {
  const reduced = useReducedMotion();
  const [anim] = useState(() => new Animated.Value(0));
  const dim = size === "sm" ? 14 : size === "lg" ? 32 : 20;
  useEffect(() => {
    if (reduced) {
      const pulse = Animated.loop(
        Animated.sequence([
          Animated.timing(anim, {
            toValue: 1,
            duration: motion.loopPulse,
            useNativeDriver: true,
          }),
          Animated.timing(anim, {
            toValue: 0.4,
            duration: motion.loopPulse,
            useNativeDriver: true,
          }),
        ]),
      );
      pulse.start();
      return () => pulse.stop();
    }
    const spin = Animated.loop(
      Animated.timing(anim, {
        toValue: 1,
        duration: motion.toast,
        easing: Easing.linear,
        useNativeDriver: true,
      }),
    );
    spin.start();
    return () => spin.stop();
  }, [anim, reduced]);
  const rotate = anim.interpolate({
    inputRange: [0, 1],
    outputRange: ["0deg", "360deg"],
  });
  return (
    <Animated.View
      testID={testID ?? "spinner"}
      accessibilityRole="progressbar"
      style={{
        width: dim,
        height: dim,
        borderRadius: dim / 2,
        borderWidth: border.thin,
        borderColor: color.border,
        borderTopColor: color.highlight,
        opacity: reduced ? anim : 1,
        transform: reduced ? [] : [{ rotate }],
      }}
    >
      <View />
    </Animated.View>
  );
}
