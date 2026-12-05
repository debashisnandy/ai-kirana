/**
 * Shop layout (thin). Responsibility: placeholder for AppShell (guide §5);
 * full shell lands in its own batch. Must never: contain screen logic.
 */
import { Stack } from "expo-router";
import React from "react";

/** Shop tab layout placeholder. */
export default function ShopLayout(): React.JSX.Element {
  return <Stack screenOptions={{ headerShown: false }} />;
}
