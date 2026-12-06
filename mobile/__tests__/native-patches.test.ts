/**
 * Native patch guard. Protects: Android records webm/Opus through a
 * patch-package patch to expo-audio's Kotlin source. Expo links most
 * modules as prebuilt AARs, which ignore source patches, so the app
 * crashed on Start with "Couldn't convert ... to AndroidAudioEncoder".
 * Every package with a native patch must be built from source.
 */
import fs from "fs";
import path from "path";

const root = path.join(__dirname, "..");

function patchedNativePackages(): string[] {
  const dir = path.join(root, "patches");
  if (!fs.existsSync(dir)) return [];
  return fs
    .readdirSync(dir)
    .filter((f) => f.endsWith(".patch"))
    .filter((f) =>
      /^diff --git a\/node_modules\/[^\s]+\/android\//m.test(
        fs.readFileSync(path.join(dir, f), "utf8"),
      ),
    )
    .map((f) => f.replace(/\+[^+]+\.patch$/, "").replace(/\+/g, "/"));
}

it("expo-audio has an Android patch (Opus encoder)", () => {
  expect(patchedNativePackages()).toContain("expo-audio");
});

it("every Android-patched package is built from source, not a prebuilt AAR", () => {
  const pkg = JSON.parse(
    fs.readFileSync(path.join(root, "package.json"), "utf8"),
  ) as {
    expo?: { autolinking?: { android?: { buildFromSource?: string[] } } };
  };
  const fromSource = pkg.expo?.autolinking?.android?.buildFromSource ?? [];
  const missing = patchedNativePackages().filter(
    (name) => !fromSource.some((re) => new RegExp(re).test(name)),
  );
  expect(missing).toEqual([]);
});

it("postinstall applies the patches", () => {
  const pkg = JSON.parse(
    fs.readFileSync(path.join(root, "package.json"), "utf8"),
  ) as { scripts?: Record<string, string> };
  expect(pkg.scripts?.postinstall).toMatch(/patch-package/);
});
