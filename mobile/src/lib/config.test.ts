/**
 * QA B1 config tests (qa/p4/test-plan.md B1-D6). Protects: guide §2/§7.1
 * config-read-once defaults. Must never: read process.env here.
 */
import { Platform } from "react-native";
import { config, defaultApiUrl } from "./config";

describe("B1 app config defaults (B1-D6)", () => {
  // Protects: absent extra falls back to the documented emulator defaults.
  it("config falls back to documented defaults", () => {
    expect(config.apiUrl).toBe(defaultApiUrl(Platform.OS));
    // v3: no default shop; the shop is always the signed-in one.
    expect(config).not.toHaveProperty("shopId");
    expect(config.deviceId).toBe("mobile-1");
    // No env id: each install derives its own id from "mobile-1".
    expect(config.deviceIdFixed).toBe(false);
  });

  // Protects: chunkSeconds is a usable finite positive number by default.
  it("config chunkSeconds is finite and positive", () => {
    expect(Number.isFinite(config.chunkSeconds)).toBe(true);
    expect(config.chunkSeconds).toBe(30);
  });
});

describe("per-platform default backend URL", () => {
  // Protects: each target can reach the local stack without an env var.
  it("Android emulator uses the 10.0.2.2 host alias", () => {
    expect(defaultApiUrl("android")).toBe("http://10.0.2.2:8080");
  });
  it("iOS simulator uses localhost (shares the host network)", () => {
    expect(defaultApiUrl("ios")).toBe("http://localhost:8080");
  });
  it("web uses the host that served the page", () => {
    expect(defaultApiUrl("web", "localhost")).toBe("http://localhost:8080");
    expect(defaultApiUrl("web", "192.168.1.20")).toBe(
      "http://192.168.1.20:8080",
    );
    expect(defaultApiUrl("web")).toBe("http://localhost:8080");
  });
});
