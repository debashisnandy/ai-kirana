/**
 * BottomNav (guide §5.1). Responsibility: 5-item phone bottom bar; active
 * item haldi with ink border + small shadow.
 * Must never: show on tablet/short-landscape (the shell hides it).
 */
import React from "react";
import { Pressable, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { font } from "../../../design/fonts";
import { hardShadow } from "../../../design/shadow";
import { border, color, fs, radius, space, tap } from "../../../design/tokens";
import { Icon, type IconName } from "../../ui/Icon";

/** One bottom-bar item. */
export interface BottomNavItem {
  id: string;
  label: string;
  icon: IconName;
}

/** Fixed 5-column bottom bar. */
export function BottomNav({
  items,
  current,
  onNavigate,
}: {
  items: BottomNavItem[];
  current: string;
  onNavigate: (id: string) => void;
}): React.JSX.Element {
  const insets = useSafeAreaInsets();
  return (
    <View
      style={{
        flexDirection: "row",
        gap: space[1],
        padding: space[1],
        paddingBottom: space[1] + insets.bottom,
        backgroundColor: color.surfaceRaised,
        borderTopWidth: border.w,
        borderTopColor: color.border,
      }}
    >
      {items.map((item) => {
        const active = item.id === current;
        return (
          <Pressable
            key={item.id}
            accessibilityRole="tab"
            accessibilityState={{ selected: active }}
            onPress={() => onNavigate(item.id)}
            style={{
              flex: 1,
              height: tap.min,
              alignItems: "center",
              justifyContent: "center",
              gap: space[1],
              backgroundColor: active ? color.highlight : "transparent",
              borderWidth: active ? border.w : 0,
              borderColor: color.border,
              borderRadius: radius.md,
              ...(active ? hardShadow("sm") : {}),
            }}
          >
            <Icon name={item.icon} size="md" />
            <Text
              numberOfLines={1}
              adjustsFontSizeToFit
              style={{
                fontFamily: font("body", 700),
                fontSize: fs[12],
                color: color.text,
              }}
            >
              {item.label}
            </Text>
          </Pressable>
        );
      })}
    </View>
  );
}
