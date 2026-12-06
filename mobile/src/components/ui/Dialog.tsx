/**
 * Dialog (guide §4). Responsibility: modal sheet on a 0.45 ink backdrop.
 * Must never: trap the user without a close path.
 */
import React, { useEffect, useState } from "react";
import { Animated, Modal, Pressable, Text, View } from "react-native";
import { font } from "../../design/fonts";
import { hardShadow } from "../../design/shadow";
import { border, color, fs, motion, radius, space } from "../../design/tokens";
import { IconButton } from "./IconButton";
import { useReducedMotion } from "./useReducedMotion";

/** Modal dialog; backdrop press and the close button call onClose. */
export function Dialog({
  open,
  onClose,
  title,
  closeLabel = "Close",
  children,
  testID,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  closeLabel?: string;
  children: React.ReactNode;
  testID?: string;
}): React.JSX.Element {
  const reduced = useReducedMotion();
  const [anim] = useState(() => new Animated.Value(0));
  useEffect(() => {
    if (!open) return;
    if (reduced) {
      anim.setValue(1);
      return;
    }
    Animated.timing(anim, {
      toValue: 1,
      duration: motion.modal,
      useNativeDriver: true,
    }).start();
  }, [open, anim, reduced]);
  return (
    <Modal
      visible={open}
      transparent
      animationType="none"
      onRequestClose={onClose}
    >
      <Pressable
        accessibilityLabel={closeLabel}
        onPress={onClose}
        style={{
          flex: 1,
          backgroundColor: color.text,
          opacity: 0.45,
        }}
      />
      <View
        style={{
          position: "absolute",
          left: 0,
          right: 0,
          top: 0,
          bottom: 0,
          alignItems: "center",
          justifyContent: "center",
          padding: space[4],
        }}
        pointerEvents="box-none"
      >
        <Animated.View
          testID={testID ?? "dialog"}
          style={{
            width: "92%",
            maxWidth: 480,
            backgroundColor: color.surfaceRaised,
            borderWidth: border.w,
            borderColor: color.border,
            borderRadius: radius.lg,
            opacity: anim,
            transform: [
              {
                scale: anim.interpolate({
                  inputRange: [0, 1],
                  outputRange: [0.96, 1],
                }),
              },
            ],
            ...hardShadow("lg"),
          }}
        >
          <View
            style={{
              flexDirection: "row",
              alignItems: "center",
              justifyContent: "space-between",
              padding: space[4],
              borderBottomWidth: border.thin,
              borderBottomColor: color.border,
            }}
          >
            <Text
              style={{
                fontFamily: font("body", 800),
                fontSize: fs[17],
                color: color.text,
                flex: 1,
              }}
            >
              {title}
            </Text>
            <IconButton
              icon="close"
              label={closeLabel}
              size="sm"
              onPress={onClose}
            />
          </View>
          <View style={{ padding: space[4] }}>{children}</View>
        </Animated.View>
      </View>
    </Modal>
  );
}
