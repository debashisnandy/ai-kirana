/**
 * FolderTabs (guide §5.1). Responsibility: overlapping folder-tab strip;
 * the current tab covers the book's top border.
 * Must never: scroll the page content itself.
 */
import React from "react";
import { Pressable, ScrollView, Text, View } from "react-native";
import { font } from "../../../design/fonts";
import { border, color, fs, radius, space, tap } from "../../../design/tokens";
import { Icon, type IconName } from "../../ui/Icon";

/** One folder tab. */
export interface FolderTabItem {
  id: string;
  label: string;
  icon?: IconName;
}

/** Folder tab strip; current tab sits 2.5px lower over the book border. */
export function FolderTabs({
  items,
  current,
  onNavigate,
  label,
}: {
  items: FolderTabItem[];
  current: string;
  onNavigate: (id: string) => void;
  label: string;
}): React.JSX.Element {
  return (
    <ScrollView
      horizontal
      showsHorizontalScrollIndicator={false}
      accessibilityLabel={label}
      contentContainerStyle={{ gap: space[2], paddingHorizontal: space[3] }}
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
              minHeight: tap.sm,
              flexDirection: "row",
              alignItems: "center",
              gap: space[1],
              paddingHorizontal: space[4],
              backgroundColor: active ? color.surface : color.bindingTab,
              borderWidth: border.w,
              borderColor: color.border,
              borderBottomWidth: 0,
              borderTopLeftRadius: radius.md,
              borderTopRightRadius: radius.md,
              marginTop: active ? border.w : 0,
            }}
          >
            {item.icon ? (
              <Icon
                name={item.icon}
                size="sm"
                color={active ? color.text : color.onBindingTab}
              />
            ) : null}
            <Text
              style={{
                fontFamily: font("body", 700),
                fontSize: fs[14],
                color: active ? color.text : color.onBindingTab,
              }}
            >
              {item.label}
            </Text>
          </Pressable>
        );
      })}
      <View style={{ width: space[1] }} />
    </ScrollView>
  );
}
