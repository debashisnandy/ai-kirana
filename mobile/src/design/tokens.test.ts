/**
 * Token smoke tests (B1). Protects: guide §3.1 exact values.
 * Parity vs tokens.css lands with the §9.3 guard tests in a later batch.
 */
import {
  border,
  color,
  fs,
  motion,
  radius,
  shadow,
  space,
  tap,
} from "./tokens";
import { hardShadow } from "./shadow";
import { font, scriptOf } from "./fonts";
import { DECORATIVE } from "./decorative";
import { PATHS } from "../components/ui/Icon";

describe("tokens match guide §3.1 / tokens.css", () => {
  // Protects: semantic colours equal web primitives.
  it("semantic colours use exact web hex", () => {
    expect(color.binding).toBe("#c8102e");
    expect(color.bindingTab).toBe("#8f0b21");
    expect(color.surface).toBe("#fdfdfb");
    expect(color.text).toBe("#121212");
    expect(color.credit).toBe("#c8102e");
    expect(color.payment).toBe("#0b7a41");
    expect(color.highlight).toBe("#ffc928");
  });
  // Protects: scales are px, border never rounded.
  it("scales keep exact px values", () => {
    expect(space[4]).toBe(16);
    expect(radius.md).toBe(12);
    expect(border.w).toBe(2.5);
    expect(border.thin).toBe(1.5);
    expect(fs[15]).toBe(15);
    expect(tap.min).toBe(52);
    expect(shadow).toEqual({ sm: 3, md: 4, lg: 8 });
    expect(motion.easeOut).toEqual([0.23, 1, 0.32, 1]);
  });
  // Protects: hard shadow is solid offset, no blur.
  it("hardShadow builds 0-blur boxShadow", () => {
    expect(hardShadow("md")).toEqual({
      boxShadow: "4px 4px 0px 0px #121212",
    });
    expect(hardShadow("sm").boxShadow).toContain("3px 3px 0px");
  });
  // Protects: font() returns registered families, scriptOf detects blocks.
  it("font and scriptOf resolve faces", () => {
    expect(font("body", 800)).toBe("BricolageGrotesque_800ExtraBold");
    expect(font("mono", 600)).toBe("IBMPlexMono_600SemiBold");
    expect(font("bangla", 400)).toBe("TiroBangla_400Regular");
    expect(font("indic", 400, "bengali")).toBe("HindSiliguri_400Regular");
    expect(font("indic", 700, "devanagari")).toBe("NotoSansDevanagari_700Bold");
    expect(scriptOf("সুরেশ")).toBe("bengali");
    expect(scriptOf("सुरेश")).toBe("devanagari");
    expect(scriptOf("Suresh")).toBe("latin");
    expect(scriptOf("")).toBe("latin");
  });
  // Protects: decorative copy and icon paths stay verbatim.
  it("decorative and icons are verbatim ports", () => {
    expect(DECORATIVE.haalKhata).toBe("হালখাতা");
    expect(PATHS.check).toEqual(["M4 12l5 5L20 6"]);
    expect(Object.keys(PATHS)).toHaveLength(20);
  });
});
