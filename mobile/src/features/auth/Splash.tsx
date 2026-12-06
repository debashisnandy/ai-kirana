/**
 * Splash (execution-plan v3 P8). Responsibility: the start screen shown while the app checks
 * whether someone is signed in: the red binding background, the book mark with the English
 * wordmark, the tagline and a moving waveform. Fades out once the check is done (no fade
 * under reduced motion) and is then gone for good.
 * Must never: block the screen after it is hidden, or decide where to go (AuthGate does).
 */
import React, { useEffect, useState } from "react";
import { Animated, Platform, StyleSheet, Text, View } from "react-native";
import { AppLogo } from "../../components/ui/AppLogo";
import { useReducedMotion } from "../../components/ui/useReducedMotion";
import { Waveform } from "../../components/ui/Waveform";
import { font } from "../../design/fonts";
import { color, fs, motion, space } from "../../design/tokens";
import { useLanguage } from "../../lib/i18n";

/** Full-screen splash; `visible` false fades it out, then it renders nothing. */
export function Splash({
  visible,
  testID = "splash",
}: {
  visible: boolean;
  testID?: string;
}): React.JSX.Element | null {
  const { t } = useLanguage();
  const reduced = useReducedMotion();
  const [opacity] = useState(() => new Animated.Value(1));
  const [gone, setGone] = useState(false);

  useEffect(() => {
    if (visible || reduced) return;
    const fade = Animated.timing(opacity, {
      toValue: 0,
      duration: motion.modal,
      useNativeDriver: Platform.OS !== "web",
    });
    fade.start(() => setGone(true));
    return () => fade.stop();
  }, [visible, reduced, opacity]);

  // Reduced motion: no fade, it is simply gone.
  if (gone || (!visible && reduced)) return null;
  return (
    <Animated.View
      testID={testID}
      accessible
      accessibilityRole="progressbar"
      accessibilityLabel={t("splash.checking")}
      accessibilityState={{ busy: visible }}
      accessibilityLiveRegion="polite"
      style={[
        StyleSheet.absoluteFill,
        {
          zIndex: 10,
          opacity,
          pointerEvents: visible ? "auto" : "none",
          backgroundColor: color.binding,
          alignItems: "center",
          justifyContent: "center",
          padding: space[6],
          gap: space[6],
        },
      ]}
    >
      <AppLogo />
      <Text
        style={{
          fontFamily: font("body", 500),
          fontSize: fs[15],
          textAlign: "center",
          color: color.onBinding,
        }}
      >
        {t("login.subtitle")}
      </Text>
      {/* Decorative: the splash's own label already says what is happening. */}
      <View
        accessibilityElementsHidden
        importantForAccessibility="no-hide-descendants"
      >
        <Waveform bars={20} active={visible} />
      </View>
    </Animated.View>
  );
}
