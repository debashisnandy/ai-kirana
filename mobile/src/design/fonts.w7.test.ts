/**
 * W7 tests (BUG-B1-1). Responsibility: pin font("indic", 600) to the
 * nearest loaded weight (700), as fonts.ts promises.
 * Must never: hit the network or import fonts-loader (expo-font chain).
 */
import { font } from "./fonts";

// Protects: indic 600 snaps to the nearest loaded weight, 700 (BUG-B1-1).
// Pre-fix this returned the 400 face (weight >= 700 check), so it failed.
describe("BUG-B1-1 indic weight snapping", () => {
  it("indic 600 bengali picks the loaded 700 face", () => {
    expect(font("indic", 600, "bengali")).toBe("HindSiliguri_700Bold");
  });

  it("indic 600 devanagari picks the loaded 700 face", () => {
    expect(font("indic", 600, "devanagari")).toBe(
      "NotoSansDevanagari_700Bold",
    );
  });

  it("indic 500 still picks the nearer loaded 400 face", () => {
    expect(font("indic", 500, "bengali")).toBe("HindSiliguri_400Regular");
    expect(font("indic", 500, "devanagari")).toBe(
      "NotoSansDevanagari_400Regular",
    );
  });

  it("indic exact loaded weights stay exact", () => {
    expect(font("indic", 400, "bengali")).toBe("HindSiliguri_400Regular");
    expect(font("indic", 700, "bengali")).toBe("HindSiliguri_700Bold");
    expect(font("indic", 400, "devanagari")).toBe(
      "NotoSansDevanagari_400Regular",
    );
    expect(font("indic", 700, "devanagari")).toBe("NotoSansDevanagari_700Bold");
  });
});
