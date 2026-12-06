/**
 * Font loader map (guide §3.4). Responsibility: bind family names from
 * fonts.ts to @expo-google-fonts files for `useFonts`.
 * Must never: be imported by pure logic or tests (pulls in expo-font).
 */
import {
  BricolageGrotesque_500Medium,
  BricolageGrotesque_600SemiBold,
  BricolageGrotesque_700Bold,
  BricolageGrotesque_800ExtraBold,
} from "@expo-google-fonts/bricolage-grotesque";
import {
  HindSiliguri_400Regular,
  HindSiliguri_700Bold,
} from "@expo-google-fonts/hind-siliguri";
import { IBMPlexMono_600SemiBold } from "@expo-google-fonts/ibm-plex-mono";
import {
  NotoSansDevanagari_400Regular,
  NotoSansDevanagari_700Bold,
} from "@expo-google-fonts/noto-sans-devanagari";
import { TiroBangla_400Regular } from "@expo-google-fonts/tiro-bangla";

/** Loader map for `useFonts`; keys are the family names `font()` returns. */
export const FONT_MAP = {
  BricolageGrotesque_500Medium,
  BricolageGrotesque_600SemiBold,
  BricolageGrotesque_700Bold,
  BricolageGrotesque_800ExtraBold,
  IBMPlexMono_600SemiBold,
  HindSiliguri_400Regular,
  HindSiliguri_700Bold,
  NotoSansDevanagari_400Regular,
  NotoSansDevanagari_700Bold,
  TiroBangla_400Regular,
} as const;
