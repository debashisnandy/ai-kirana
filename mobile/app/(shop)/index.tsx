/**
 * Today route (thin placeholder, guide §8.2). Must never: hold data logic.
 */
import React from "react";
import { Text, View } from "react-native";
import { color, fs, space } from "../../src/design/tokens";
import { font } from "../../src/design/fonts";

/** Today placeholder screen. */
export default function Today(): React.JSX.Element {
  return (
    <View
      style={{ flex: 1, backgroundColor: color.surface, padding: space[3] }}
    >
      <Text style={{ fontFamily: font("body", 800), fontSize: fs[24] }}>
        Today
      </Text>
    </View>
  );
}
