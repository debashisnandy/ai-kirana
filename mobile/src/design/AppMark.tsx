/**
 * App mark (brand asset): a ledger book with a voice waveform on its page, the red binding
 * spine and a haldi bookmark, drawn in the ink-box style (outline + solid offset shadow).
 * Colours come from the palette tokens. Decorative: the wordmark beside it carries the name.
 */
import React from "react";
import Svg, { Line, Path, Rect } from "react-native-svg";
import { color } from "./tokens";

/** Waveform bar heights on the page (viewBox units), centred on y = 52. */
const BARS = [14, 30, 44, 24, 36, 18];

/** The book mark, `size` px square (viewBox 0 0 120 120). */
export function AppMark({ size = 96 }: { size?: number }): React.JSX.Element {
  return (
    <Svg
      width={size}
      height={size}
      viewBox="0 0 120 120"
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
    >
      {/* Solid ink offset shadow (no blur), like hardShadow("lg"). */}
      <Rect x={14} y={14} width={98} height={98} rx={16} fill={color.border} />
      {/* Page */}
      <Rect
        x={6}
        y={6}
        width={98}
        height={98}
        rx={16}
        fill={color.surfaceRaised}
      />
      {/* Binding spine with rounded outer corners */}
      <Path
        d="M22 6 H32 V104 H22 A16 16 0 0 1 6 88 V22 A16 16 0 0 1 22 6 Z"
        fill={color.bindingTab}
      />
      <Line
        x1={32}
        y1={6}
        x2={32}
        y2={104}
        stroke={color.border}
        strokeWidth={4}
      />
      {/* Ledger rules */}
      <Line
        x1={42}
        y1={82}
        x2={94}
        y2={82}
        stroke={color.rule}
        strokeWidth={3}
      />
      <Line
        x1={42}
        y1={92}
        x2={94}
        y2={92}
        stroke={color.rule}
        strokeWidth={3}
      />
      {/* Voice waveform */}
      {BARS.map((h, i) => (
        <Rect
          key={i}
          x={44 + i * 9}
          y={52 - h / 2}
          width={5}
          height={h}
          rx={2.5}
          fill={color.border}
        />
      ))}
      {/* Haldi bookmark ribbon */}
      <Path
        d="M78 6 H92 V34 L85 27 L78 34 Z"
        fill={color.highlight}
        stroke={color.border}
        strokeWidth={3}
        strokeLinejoin="round"
      />
      {/* Book outline last, so it covers the edges of the fills */}
      <Rect
        x={6}
        y={6}
        width={98}
        height={98}
        rx={16}
        fill="none"
        stroke={color.border}
        strokeWidth={5}
      />
    </Svg>
  );
}
