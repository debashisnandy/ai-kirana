/**
 * Stamp (guide §4). Responsibility: rotated paid/closed/neutral stamp.
 * Must never: be used as a button.
 */
import React, { useEffect, useState } from "react";
import { Animated, Text } from "react-native";
import { font } from "../../design/fonts";
import { border, color, fs, motion, radius, space } from "../../design/tokens";
import { useReducedMotion } from "./useReducedMotion";

/** Stamp tones mirroring the web. */
export type StampTone = "paid" | "closed" | "neutral";

const TONE: Record<StampTone, string> = {
  paid: color.payment,
  closed: color.credit,
  neutral: color.textMuted,
};

/** Rotated (-6°) bordered stamp; enters fade+scale 1.08→1. */
export function Stamp({
  tone = "neutral",
  size = "md",
  children,
  testID,
}: {
  tone?: StampTone;
  size?: "md" | "lg";
  children: React.ReactNode;
  testID?: string;
}): React.JSX.Element {
  const reduced = useReducedMotion();
  const [anim] = useState(() => new Animated.Value(reduced ? 1 : 0));
  useEffect(() => {
    if (reduced) return;
    Animated.timing(anim, {
      toValue: 1,
      duration: motion.enter,
      useNativeDriver: true,
    }).start();
  }, [anim, reduced]);
  const c = TONE[tone];
  return (
    <Animated.View
      testID={testID}
      style={{
        alignSelf: "flex-start",
        borderWidth: border.w,
        borderColor: c,
        borderRadius: radius.sm,
        backgroundColor: color.surfaceRaised,
        paddingVertical: space[2],
        paddingHorizontal: space[4],
        opacity: anim,
        transform: [
          { rotate: "-6deg" },
          {
            scale: anim.interpolate({
              inputRange: [0, 1],
              outputRange: [1.08, 1],
            }),
          },
        ],
      }}
    >
      <Text
        style={{
          color: c,
          fontFamily: font("body", 800),
          fontSize: size === "lg" ? fs[20] : fs[15],
          letterSpacing: 1.2,
        }}
      >
        {children}
      </Text>
    </Animated.View>
  );
}
