/**
 * Login route (thin). Responsibility: placeholder shell for B1 scaffold;
 * full screen lands in its own batch (guide §8.1).
 * Must never: contain auth logic here (features/auth owns it).
 */
import React from "react";
import { Text, View } from "react-native";
import { color, fs, space } from "../src/design/tokens";
import { font } from "../src/design/fonts";

/** Login placeholder screen. */
export default function Login(): React.JSX.Element {
  return (
    <View
      style={{ flex: 1, backgroundColor: color.binding, padding: space[4] }}
    >
      <Text
        style={{
          color: color.onBinding,
          fontFamily: font("body", 800),
          fontSize: fs[24],
        }}
      >
        Voice Book Keeper
      </Text>
    </View>
  );
}
