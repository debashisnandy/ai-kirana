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
  it("sign-in/confirm variables keep backend-expected names", () => {
    expect(OPS.signInWithGoogle).toContain("$idToken: String!");
    expect(OPS.signInWithGoogle).toContain(
      "signInWithGoogle(idToken: $idToken)",
    );
    expect(OPS.registerShop).toContain("$input: RegisterShopInput!");
    expect(OPS.registerShop).toContain(
      "registerShop(idToken: $idToken, input: $input)",
    );
    expect(OPS.confirm).toContain("confirmExtraction(id:$id,kind:$kind)");
  });
  it("has no password login: owners sign in with Google (v3 §3.4)", () => {
    expect(Object.keys(OPS)).not.toContain("login");
    expect(Object.values(OPS).join(" ")).not.toMatch(/\blogin\(|\$password/);
  });
});
