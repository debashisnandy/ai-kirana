/** Jest config (jest-expo). Tests never use the network (execution-plan §2.1). */
const expoPreset = require("jest-expo/jest-preset");
module.exports = {
  preset: "jest-expo",
  maxWorkers: 2,
  transformIgnorePatterns: expoPreset.transformIgnorePatterns.map((pattern) =>
    pattern.replace("(?!(", "(?!(@noble/hashes|"),
  ),
  setupFiles: ["<rootDir>/jest.setup.js"],
  collectCoverageFrom: ["src/lib/**/*.{ts,tsx}", "!src/lib/**/*.d.ts"],
  coverageThreshold: { global: { lines: 80 } },
};
