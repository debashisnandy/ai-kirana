/**
 * Icon set (guide §3.6). Responsibility: port of
 * frontend/src/components/ui/icon/icon.tsx path-for-path via react-native-svg.
 * Must never: use emoji, icon fonts, or any other icon set.
 */
import React from "react";
import { Platform } from "react-native";
import Svg, { Path } from "react-native-svg";
import { color } from "../../design/tokens";

/** Icon names; `book`/`khata`, `cart`/`demand`, `chart`/`reports` share paths. */
export type IconName =
  | "home"
  | "mic"
  | "book"
  | "khata"
  | "cart"
  | "demand"
  | "chat"
  | "chart"
  | "reports"
  | "settings"
  | "logout"
  | "check"
  | "alert"
  | "info"
  | "close"
  | "spinner"
  | "play"
  | "more"
  | "spark"
  | "copy";

/** SVG path data, copied verbatim from the web icon set. */
export const PATHS: Record<IconName, string[]> = {
  home: ["M3 11 12 4l9 7", "M6 10v9h12v-9"],
  mic: [
    "M12 3v10",
    "M8 10a4 4 0 0 0 8 0V6a4 4 0 0 0-8 0v4Z",
    "M5 11a7 7 0 0 0 14 0",
    "M12 18v3",
  ],
  book: [
    "M5 3h13a1 1 0 0 1 1 1v16H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2Z",
    "M8 3v17",
  ],
  khata: [
    "M5 3h13a1 1 0 0 1 1 1v16H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2Z",
    "M8 3v17",
  ],
  cart: [
    "M3 4h2l2 11h10l2-7H7",
    "M9 20a1 1 0 1 0 0 .1",
    "M17 20a1 1 0 1 0 0 .1",
  ],
  demand: [
    "M3 4h2l2 11h10l2-7H7",
    "M9 20a1 1 0 1 0 0 .1",
    "M17 20a1 1 0 1 0 0 .1",
  ],
  chat: ["M4 5h16v11H9l-5 4V5Z"],
  chart: ["M4 20V10", "M10 20V4", "M16 20v-8", "M22 20H2"],
  reports: ["M4 20V10", "M10 20V4", "M16 20v-8", "M22 20H2"],
  settings: [
    "M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6Z",
    "M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M19.1 4.9 17 7M7 17l-2.1 2.1",
  ],
  logout: ["M9 21H4V3h5", "M16 17l5-5-5-5", "M21 12H9"],
  check: ["M4 12l5 5L20 6"],
  alert: ["M12 3 2 21h20L12 3Z", "M12 10v5", "M12 18.5v.1"],
  info: ["M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18Z", "M12 11v5", "M12 7.5v.1"],
  close: ["M5 5l14 14M19 5 5 19"],
  spinner: ["M12 3a9 9 0 1 0 9 9"],
  play: ["M7 5l12 7-12 7V5Z"],
  more: [
    "M4 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0",
    "M11 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0",
    "M18 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0",
  ],
  spark: ["M12 3l2 5 5 2-5 2-2 5-2-5-5-2 5-2Z"],
  copy: ["M9 9h11v11H9Z", "M5 15H4V4h11v1"],
};

const SIZES = { sm: 16, md: 20, lg: 28 } as const;

/** Props for {@link Icon}; decorative unless `label` is given. */
export interface IconProps {
  name: IconName;
  label?: string;
  size?: keyof typeof SIZES;
  color?: string;
}

/**
 * Renders one icon (24 viewBox, stroke 2, round caps/joins, no fill).
 * Side effects: none. Errors: none.
 */
export function Icon({
  name,
  label,
  size = "md",
  color: c = color.text,
}: IconProps): React.JSX.Element {
  const px = SIZES[size];
  return (
    <Svg
      width={px}
      height={px}
      viewBox="0 0 24 24"
      fill="none"
      stroke={c}
      strokeWidth={2}
      strokeLinecap="round"
      strokeLinejoin="round"
      // react-native-svg forwards props to the <svg> DOM node on web,
      // where the iOS/Android-only hide props are unknown attributes.
      {...(Platform.OS === "web"
        ? { "aria-hidden": !label }
        : {
            accessibilityElementsHidden: !label,
            importantForAccessibility: label ? "yes" : "no-hide-descendants",
          })}
      accessibilityLabel={label}
    >
      {PATHS[name].map((d) => (
        <Path key={d} d={d} />
      ))}
    </Svg>
  );
}
