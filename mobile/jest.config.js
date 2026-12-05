/** Jest config (jest-expo). Tests never use the network (execution-plan §2.1). */
module.exports = {
  preset: "jest-expo",
  setupFiles: ["<rootDir>/jest.setup.js"],
  collectCoverageFrom: ["src/lib/**/*.{ts,tsx}", "!src/lib/**/*.d.ts"],
  coverageThreshold: { global: { lines: 80 } },
};
