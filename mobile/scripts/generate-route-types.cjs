/* global __dirname */
/**
 * Regenerate Expo route types from this checkout before typechecking.
 * Must never reuse stale host-generated routes or evaluate route components.
 * Inputs: app/ filenames. Output: .expo/types/router.d.ts. I/O errors fail the gate.
 */
const fs = require("node:fs");
const path = require("node:path");
const { requireContext } = require("expo-router/internal/testing");
const { EXPO_ROUTER_CTX_IGNORE } = require("expo-router/_ctx-shared");
const {
  getTypedRoutesDeclarationFile,
} = require("@expo/router-server/build/typed-routes/generate");
const root = path.resolve(__dirname, "..");
const context = requireContext(
  path.join(root, "app"),
  true,
  EXPO_ROUTER_CTX_IGNORE,
);
const output = path.join(root, ".expo", "types");
fs.mkdirSync(output, { recursive: true });
fs.writeFileSync(
  path.join(output, "router.d.ts"),
  getTypedRoutesDeclarationFile(context),
);
