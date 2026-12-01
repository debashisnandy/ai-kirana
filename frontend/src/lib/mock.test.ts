import { describe, expect, it } from "vitest";
import { mockChatAnswer } from "./mock";

describe("mockChatAnswer (pure, grounded answers)", () => {
  it("answers demand questions with Horlicks", () => {
    expect(mockChatAnswer("Horlicks demand koto?")).toContain("Horlicks");
    expect(mockChatAnswer("What should I order tomorrow?")).toContain(
      "Horlicks",
    );
  });
  it("answers khata questions with dues figures", () => {
    expect(mockChatAnswer("Kar khata baki ache?")).toContain("Ramesh-da");
    expect(mockChatAnswer("due koto?")).toContain("₹");
  });
  it("answers feedback questions and falls back generically", () => {
    expect(mockChatAnswer("Feedback ki esheche?").toLowerCase()).toContain(
      "feedback",
    );
    expect(mockChatAnswer("hello")).toContain("Improvement Score");
    expect(mockChatAnswer("")).toContain("Improvement Score");
  });
  it("is case-insensitive", () => {
    expect(mockChatAnswer("HORLICKS")).toContain("Horlicks");
  });
});
