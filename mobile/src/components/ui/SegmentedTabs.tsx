/**
 * SegmentedTabs (guide §4). Responsibility: white boxed tab strip, active
 * tab haldi with small shadow. Must never: hide the selected tab.
 */
import React from "react";
import { Pressable, Text, View } from "react-native";
import { font } from "../../design/fonts";
import { hardShadow } from "../../design/shadow";
import { border, color, fs, radius, space, tap } from "../../design/tokens";
import { Icon, type IconName } from "./Icon";

/** One segmented tab. */
export interface SegmentedTabItem {
  id: string;
  label: string;
  icon?: IconName;
}

/** Segmented control; onChange fires with the tapped tab id. */
export function SegmentedTabs({
  items,
  value,
  onChange,
  label,
  testID,
}: {
  items: SegmentedTabItem[];
  value: string;
  onChange: (id: string) => void;
  label: string;
  testID?: string;
}): React.JSX.Element {
  return (
    <View
      testID={testID}
      accessibilityLabel={label}
      style={{
        flexDirection: "row",
        backgroundColor: color.surfaceRaised,
        borderWidth: border.w,
        borderColor: color.border,
        borderRadius: radius.lg,
        padding: space[1],
        gap: space[1],
      }}
    >
      {items.map((item) => {
        const active = item.id === value;
        return (
          <Pressable
            key={item.id}
            accessibilityRole="tab"
            accessibilityState={{ selected: active }}
            onPress={() => onChange(item.id)}
            style={{
              flex: 1,
              minHeight: tap.sm,
              flexDirection: "row",
              alignItems: "center",
              justifyContent: "center",
              gap: space[1],
              backgroundColor: active ? color.highlight : "transparent",
              borderRadius: radius.md,
              ...(active ? hardShadow("sm") : {}),
            }}
          >
            {item.icon ? <Icon name={item.icon} size="sm" /> : null}
            <Text
              style={{
                fontFamily: font("body", 700),
                fontSize: fs[14],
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
