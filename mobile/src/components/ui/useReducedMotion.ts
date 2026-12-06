/**
 * Reduced-motion hook (guide §3.3). Responsibility: expose the OS
 * reduced-motion preference with a live listener.
 * Must never: start animations itself.
 */
import { useEffect, useState } from "react";
import { AccessibilityInfo } from "react-native";

/** True when the user prefers reduced motion; updates on change. */
export function useReducedMotion(): boolean {
  const [reduced, setReduced] = useState(false);
  useEffect(() => {
    let live = true;
    AccessibilityInfo.isReduceMotionEnabled()
      .then((v) => {
        if (live) setReduced(v);
      })
      .catch(() => undefined);
    const sub = AccessibilityInfo.addEventListener(
      "reduceMotionChanged",
      setReduced,
    );
    return () => {
      live = false;
      sub.remove();
    };
  }, []);
  return reduced;
}
