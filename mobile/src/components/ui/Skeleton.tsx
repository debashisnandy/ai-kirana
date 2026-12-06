/**
 * Skeleton (guide §4). Responsibility: loading bars (info colour, pulse
 * 1→0.4 over 1.2s; static under reduced motion).
 * Must never: be mistaken for real data.
 */
import React, { useEffect, useState } from "react";
import { Animated, View } from "react-native";
import { color, motion, radius, space } from "../../design/tokens";
import { useReducedMotion } from "./useReducedMotion";

/** Pulsing placeholder bars. */
export function Skeleton({
  rows = 3,
  label = "Loading",
  testID,
}: {
  rows?: number;
  label?: string;
  testID?: string;
}): React.JSX.Element {
  const reduced = useReducedMotion();
  const [anim] = useState(() => new Animated.Value(1));
  useEffect(() => {
    if (reduced) return;
    const loop = Animated.loop(
      Animated.sequence([
        Animated.timing(anim, {
          toValue: 0.4,
          duration: motion.loopPulse,
          useNativeDriver: true,
        }),
        Animated.timing(anim, {
          toValue: 1,
          duration: motion.loopPulse,
          useNativeDriver: true,
        }),
      ]),
    );
    loop.start();
    return () => loop.stop();
  }, [anim, reduced]);
  return (
    <View
      testID={testID ?? "skeleton"}
      accessibilityLabel={label}
      style={{ gap: space[2] }}
    >
      {Array.from({ length: rows }, (_, i) => (
        <Animated.View
          key={i}
          style={{
            height: 20,
            borderRadius: radius.sm,
            backgroundColor: color.info,
            opacity: reduced ? 1 : anim,
          }}
        />
      ))}
    </View>
  );
}
