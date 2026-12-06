/**
 * Route-folder guard. Protects: expo-router bundles EVERY file under
 * app/ as a route, so a test file there ships @testing-library into the
 * app, which calls `expect` at load time and crashes the app on launch
 * ("expect is not defined") on web, iOS and Android. Route tests live
 * in __tests__/app/ instead.
 */
import fs from "fs";
import path from "path";

function walk(dir: string): string[] {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((d) => {
    const p = path.join(dir, d.name);
    return d.isDirectory() ? walk(p) : [p];
  });
}

it("app/ contains no test files (they would be bundled as routes)", () => {
  const appDir = path.join(__dirname, "..", "..", "app");
  const offenders = walk(appDir)
    .map((p) => path.relative(appDir, p))
    .filter((p) => /\.(test|spec)\.[jt]sx?$|__tests__|__mocks__/.test(p));
  expect(offenders).toEqual([]);
});
