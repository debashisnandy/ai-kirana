/**
 * Contract guard (guide §9.3.5): every mobile operation must match a
 * contract example whose consumers include "mobile".
 * Must never: pass with a reworded query or a web-only operation.
 */
import * as fs from "fs";
import * as path from "path";
import { OPS } from "./operations";

const EXAMPLES = path.join(
  __dirname,
  "..",
  "..",
  "..",
  "backend",
  "internal",
  "contract",
  "examples",
);

interface Example {
  name: string;
  consumers: string[];
  request: { query?: string };
}

function loadExamples(): Example[] {
  return fs
    .readdirSync(EXAMPLES)
    .filter((f) => f.endsWith(".json"))
    .map(
      (f) =>
        JSON.parse(fs.readFileSync(path.join(EXAMPLES, f), "utf8")) as Example,
    );
}

// Protects: mobile uses ONLY operations whose consumers include mobile.
describe("contract guard (§9.3.5)", () => {
  const examples = loadExamples();
  const mobileQueries = new Map(
    examples
      .filter((e) => e.consumers.includes("mobile") && e.request.query)
      .map((e) => [e.request.query as string, e.name]),
  );

  it.each(Object.entries(OPS))(
    "OPS.%s matches a mobile contract example verbatim",
    (_key, query) => {
      expect(mobileQueries.has(query)).toBe(true);
    },
  );

  // Protects: web-only operations (06/09/10/11) never enter mobile OPS.
  it("contains no web-only operation (transcripts/ledger/demand/feedback)", () => {
    const webOnly = examples.filter(
      (e) => !e.consumers.includes("mobile") && e.request.query,
    );
    for (const e of webOnly)
      expect(Object.values(OPS)).not.toContain(e.request.query);
    const all = Object.values(OPS).join(" ");
    expect(all).not.toContain("transcripts");
    expect(all).not.toContain("khataLedger");
    expect(all).not.toContain("demandBoard");
    expect(all).not.toContain("feedbackBoard");
  });
});
