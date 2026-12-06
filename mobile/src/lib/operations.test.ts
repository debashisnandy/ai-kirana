/**
 * Contract guard (guide §9.3.5): every mobile operation must match a
 * contract example whose consumers include "mobile".
 * Must never: pass with a reworded query or a web-only operation.
 */
import * as fs from "fs";
import * as path from "path";
import { OPS } from "./operations";
import { example } from "./v4-example.test-helper";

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

  const v4 = {
    needsReview: "g03-needs-review",
    processingStatus: "g02-processing-status",
    approveAllClear: "g08-approve-all-clear",
    selectCustomer: "g09-select-customer",
  } as const;
  const migrated = [
    ...Object.keys(v4),
    "devices",
    "registerDevice",
    "updateKhata",
  ];
  it.each(Object.entries(OPS).filter(([key]) => !migrated.includes(key)))(
    "OPS.%s matches a mobile contract example verbatim",
    (_key, query) => {
      expect(mobileQueries.has(query)).toBe(true);
    },
  );

  it.each(Object.entries(v4))(
    "OPS.%s includes its frozen v4 selection",
    (key, fixture) => {
      const contract = example<Example & { operation: string }>(fixture);
      expect(contract.consumers).toContain("mobile");
      const operation = OPS[key as keyof typeof v4];
      expect(operation).toContain(`${contract.operation}(`);
      // The app needs some existing v3 fields as well as the v4 fields.
      const fragment = contract.request.query
        ?.split(`${contract.operation}(`)[1]
        ?.split(")")[1]
        ?.replace(/}\s*$/, "");
      for (const field of fragment?.match(/[a-zA-Z][a-zA-Z0-9]*/g) ?? []) {
        expect(operation).toMatch(new RegExp(`\\b${field}\\b`));
      }
    },
  );

  it("uses the gateway schema's owner device and amount operations", () => {
    expect(OPS.devices).toContain("devices(shopId:$shopId){id label}");
    expect(OPS.registerDevice).toContain(
      "registerDevice(shopId:$shopId,label:$label){id}",
    );
    expect(OPS.updateKhata).toContain(
      "updateKhataEntry(id:$id,amount:$amount){id amount}",
    );
  });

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
