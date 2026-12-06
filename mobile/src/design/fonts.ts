/**
 * Font families (guide §3.4). Responsibility: map (role, weight, script) to
 * the registered @expo-google-fonts family name, and detect text script.
 * Must never: return a `fontWeight`-only style, or synthesise weights.
 * RN registers each weight as its own family; never pass fontWeight alone.
 */
/* Font file imports live in fonts-loader.ts so pure helpers stay Jest-safe. */

/** Font role: body/display Latin, mono figures, decorative Bangla, Indic body. */
export type FontRole = "body" | "display" | "mono" | "bangla" | "indic";
/** Supported weights per role. */
export type FontWeight = 400 | 500 | 600 | 700 | 800;
/** Script detected by {@link scriptOf}. */
export type Script = "bengali" | "devanagari" | "latin";

/**
 * Detects the script of `text` by Unicode block (pure, no side effects).
 * Bengali U+0980–09FF, Devanagari U+0900–097F; otherwise "latin".
 * Empty text returns "latin". Errors: none.
 */
export function scriptOf(text: string): Script {
  for (const ch of text) {
    const cp = ch.codePointAt(0) ?? 0;
    if (cp >= 0x0980 && cp <= 0x09ff) return "bengali";
    if (cp >= 0x0900 && cp <= 0x097f) return "devanagari";
  }
  return "latin";
}

/**
 * Returns the registered family name for `role`+`weight`.
 * `indic` resolves by `script` (default UI-language face is caller's job):
 * bengali→Hind Siliguri, devanagari→Noto Sans Devanagari, latin→Bricolage.
 * Weights snap to the nearest loaded weight. Pure; errors: none.
 */
export function font(
  role: FontRole,
  weight: FontWeight = 400,
  script: Script = "latin",
): string {
  if (role === "mono") return "IBMPlexMono_600SemiBold";
  if (role === "bangla") return "TiroBangla_400Regular";
  if (role === "indic") {
    // Loaded indic weights are 400 and 700, so the nearest-weight
    // midpoint is 550: 600 (and 500's upper neighbour) snap correctly.
    if (script === "bengali")
      return weight >= 550 ? "HindSiliguri_700Bold" : "HindSiliguri_400Regular";
    if (script === "devanagari")
      return weight >= 550
        ? "NotoSansDevanagari_700Bold"
        : "NotoSansDevanagari_400Regular";
  }
  if (weight >= 800) return "BricolageGrotesque_800ExtraBold";
  if (weight >= 700) return "BricolageGrotesque_700Bold";
  if (weight >= 600) return "BricolageGrotesque_600SemiBold";
  return "BricolageGrotesque_500Medium";
}

/** Family names {@link font} can return; loader map is in fonts-loader.ts. */
export const FONT_FAMILIES = [
  "BricolageGrotesque_500Medium",
  "BricolageGrotesque_600SemiBold",
  "BricolageGrotesque_700Bold",
  "BricolageGrotesque_800ExtraBold",
  "IBMPlexMono_600SemiBold",
  "HindSiliguri_400Regular",
  "HindSiliguri_700Bold",
  "NotoSansDevanagari_400Regular",
  "NotoSansDevanagari_700Bold",
  "TiroBangla_400Regular",
] as const;
