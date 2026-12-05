/**
 * Waveform (guide §4). Responsibility: bar visualisation that moves only
 * while recording; static under reduced motion.
 * Must never: animate when nothing is happening.
 */
import React, { useEffect, useRef } from "react";
import { Animated, View } from "react-native";
import { color, motion, radius, space } from "../../design/tokens";
import { useReducedMotion } from "./useReducedMotion";

/** Static scale pattern (web parity). */
export const WAVE_PATTERN = [
  0.3, 0.44, 0.58, 0.72, 0.86, 1, 0.93, 0.79, 0.65, 0.51,
];

/** Bar pattern index for bar i (web parity). */
export function waveIndex(i: number): number {
  return (i * 7) % 10;
}

/** Waveform bars; `active` animates scaleY 0.3↔1 at 900ms staggered. */
export function Waveform({
  bars = 24,
  active = false,
  label = "Waveform",
  testID,
}: {
  bars?: number;
  active?: boolean;
  label?: string;
  testID?: string;
}): React.JSX.Element {
  const reduced = useReducedMotion();
  const anims = useRef<Animated.Value[]>([]);
  while (anims.current.length < bars) anims.current.push(new Animated.Value(1));
  useEffect(() => {
    if (!active || reduced) return;
    const loops = anims.current.slice(0, bars).map((v, i) => {
      const idx = waveIndex(i);
      return Animated.loop(
        Animated.sequence([
          Animated.delay(idx * 90),
          Animated.timing(v, {
            toValue: 0.3,
            duration: motion.loopWave,
            useNativeDriver: true,
          }),
          Animated.timing(v, {
            toValue: 1,
            duration: motion.loopWave,
            useNativeDriver: true,
          }),
        ]),
      );
    });
    loops.forEach((l) => l.start());
    return () => loops.forEach((l) => l.stop());
  }, [active, reduced, bars]);
  return (
    <View
      testID={testID ?? "waveform"}
      accessibilityLabel={label}
      style={{
        height: 40,
        flexDirection: "row",
        alignItems: "center",
        justifyContent: "center",
        gap: space[1],
      }}
    >
      {Array.from({ length: bars }, (_, i) => {
        const scale = WAVE_PATTERN[waveIndex(i)] ?? 0.3;
        return (
          <Animated.View
            key={i}
            style={{
              width: 4,
              height: 32,
              borderRadius: radius.pill,
              backgroundColor: color.border,
              transform: [
                {
                  scaleY: (active && !reduced ? anims.current[i] : scale) as
                    Animated.Value | number,
                },
              ],
            }}
          />
        );
      })}
    </View>
  );
}
