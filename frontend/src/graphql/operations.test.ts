import { describe, expect, it } from "vitest";
import { OPS, OPERATION_NAMES } from "./operations";

describe("GraphQL operations (QA P0-1 regression)", () => {
  it("MarkKhataPaid binds $khataEntryId (backend binds variables by name)", () => {
    expect(OPS.markPaid).toContain("$khataEntryId:ID!");
    expect(OPS.markPaid).toContain("markKhataPaid(khataEntryId:$khataEntryId");
    expect(OPS.markPaid).not.toContain("$id");
  });
  it("every operation is named and listed", () => {
    for (const [key, q] of Object.entries(OPS)) {
      const m = q.match(/(?:query|mutation)\s+(\w+)/);
      expect(m, key).toBeTruthy();
      expect(OPERATION_NAMES).toContain(m![1] as never);
    }
  });
  it("login/trigger variables keep backend-expected names", () => {
    expect(OPS.login).toContain("$email:String!");
    expect(OPS.login).toContain("$password:String!");
    expect(OPS.confirm).toContain("confirmExtraction(id:$id,kind:$kind)");
  });
});
