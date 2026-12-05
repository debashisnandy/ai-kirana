/**
 * QA B1 config tests (qa/p4/test-plan.md B1-D6). Protects: guide §2/§7.1
 * config-read-once defaults. Must never: read process.env here.
 */
import { config } from "./config";

describe("B1 app config defaults (B1-D6)", () => {
  // Protects: absent extra falls back to the documented emulator defaults.
  it("config falls back to documented defaults", () => {
    expect(config.apiUrl).toBe("http://10.0.2.2:8080");
    expect(config.shopId).toBe("shop-1");
    expect(config.deviceId).toBe("mobile-1");
  });

  // Protects: chunkSeconds is a usable finite positive number by default.
  it("config chunkSeconds is finite and positive", () => {
    expect(Number.isFinite(config.chunkSeconds)).toBe(true);
    expect(config.chunkSeconds).toBe(30);
  });
});
