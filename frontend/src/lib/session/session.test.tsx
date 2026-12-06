import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError } from "@/lib/api";
import { MOCK_SHOP } from "@/lib/mock";
import { TEST_SHOP } from "@/testing/render-page";
import { TestProvider } from "@/testing/test-provider";
import { useSession, useSessionActions } from "./session-context";
import { readShop, toShop, writeShop } from "./stored-shop";

const setup = () =>
  renderHook(
    () => ({
      session: useSession(),
      actions: useSessionActions(),
      client: useQueryClient(),
    }),
    { wrapper: TestProvider },
  ).result;

describe("toShop", () => {
  it.each([
    null,
    undefined,
    1,
    "shop-9",
    [],
    {},
    { id: "" },
    { id: 7 },
    { name: "A" },
  ])("rejects %j", (v) => expect(toShop(v)).toBeNull());
  it("keeps the id when a detail is missing", () => {
    expect(toShop({ id: "shop-9", name: "A", timezone: null })).toEqual({
      id: "shop-9",
      name: "A",
      ownerName: "",
      preferredLanguage: "en-IN",
      timezone: "Asia/Kolkata",
    });
  });
  it("drops unknown fields", () => {
    expect(toShop({ ...TEST_SHOP, token: "secret" })).toEqual(TEST_SHOP);
  });
});

describe("readShop", () => {
  it.each(["{", "null", "[]", '{"id":""}', '"x"'])(
    "falls back for %s",
    (raw) => {
      localStorage.setItem("vbk_shop", raw);
      expect(readShop()).toEqual(MOCK_SHOP);
    },
  );
  it("reads back what was written", () => {
    writeShop(TEST_SHOP);
    expect(readShop()).toEqual(TEST_SHOP);
  });
});

describe("session", () => {
  it("starts from storage", () => {
    localStorage.setItem("vbk_token", "t");
    writeShop(TEST_SHOP);
    expect(setup().current.session).toEqual({
      isAuthed: true,
      shop: TEST_SHOP,
    });
  });
  it("login stores the token and the shop", () => {
    const result = setup();
    act(() => result.current.actions.login("t", TEST_SHOP));
    expect(result.current.session).toEqual({ isAuthed: true, shop: TEST_SHOP });
    expect(localStorage.getItem("vbk_token")).toBe("t");
    expect(readShop()).toEqual(TEST_SHOP);
  });
  it("login without a usable shop never keeps the previous account's", () => {
    writeShop(TEST_SHOP);
    const result = setup();
    act(() => result.current.actions.login("t", null));
    expect(result.current.session.shop).toEqual(MOCK_SHOP);
    expect(localStorage.getItem("vbk_shop")).toBeNull();
  });
  it("logout clears the token, the shop and every cached answer", () => {
    localStorage.setItem("vbk_token", "t");
    writeShop(TEST_SHOP);
    const result = setup();
    result.current.client.setQueryData(["khata", "shop-9"], ["private"]);
    act(() => result.current.actions.logout());
    expect(result.current.session.isAuthed).toBe(false);
    expect(localStorage.getItem("vbk_token")).toBeNull();
    expect(localStorage.getItem("vbk_shop")).toBeNull();
    expect(result.current.client.getQueryCache().getAll()).toEqual([]);
  });
  it("updateShop saves the change", () => {
    localStorage.setItem("vbk_token", "t");
    writeShop(TEST_SHOP);
    const result = setup();
    const renamed = { ...TEST_SHOP, name: "New name" };
    let accepted = false;
    act(() => void (accepted = result.current.actions.updateShop(renamed)));
    expect(accepted).toBe(true);
    expect(result.current.session).toEqual({ isAuthed: true, shop: renamed });
    expect(readShop()).toEqual(renamed);
  });
  it("updateShop is refused after signing out", () => {
    localStorage.setItem("vbk_token", "t");
    writeShop(TEST_SHOP);
    const result = setup();
    let accepted = true;
    act(() => {
      result.current.actions.logout();
      accepted = result.current.actions.updateShop(TEST_SHOP);
    });
    expect(accepted).toBe(false);
    expect(localStorage.getItem("vbk_shop")).toBeNull();
    expect(result.current.session.shop).toEqual(MOCK_SHOP);
  });
  it("updateShop can't move another account onto this shop", () => {
    const result = setup();
    act(() => result.current.actions.login("a", TEST_SHOP));
    const other = { ...TEST_SHOP, id: "shop-2" };
    let accepted = true;
    act(() => {
      result.current.actions.logout();
      result.current.actions.login("b", other);
      accepted = result.current.actions.updateShop(TEST_SHOP);
    });
    expect(accepted).toBe(false);
    expect(result.current.session.shop).toEqual(other);
    expect(readShop()).toEqual(other);
  });
  it("actions stay the same across session changes", () => {
    const result = setup();
    const before = result.current.actions;
    act(() => before.login("t", TEST_SHOP));
    expect(result.current.actions).toBe(before);
  });
  it("a signed-out session is never updated, even with the seed shop's own id", () => {
    const result = setup();
    let accepted = true;
    act(() => void (accepted = result.current.actions.updateShop(MOCK_SHOP)));
    expect(accepted).toBe(false);
    expect(localStorage.getItem("vbk_shop")).toBeNull();
  });
  it("uses the new account's shop even if it can't be stored", () => {
    const result = setup();
    const setItem = Storage.prototype.setItem;
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(function (
      this: Storage,
      key: string,
      value: string,
    ) {
      if (key === "vbk_shop") throw new Error("quota");
      setItem.call(this, key, value);
    });
    act(() => result.current.actions.login("t", TEST_SHOP));
    expect(result.current.session.shop).toEqual(TEST_SHOP);
  });
});

// Protects: a session the server refuses (account, shop or agent access removed) ends here
// too, from any query or mutation; other errors and refused sign-ins do not sign anybody out.
describe("refused session", () => {
  const refused = new ApiError("unauthenticated", "UNAUTHENTICATED", 200);
  const failQuery = (
    client: ReturnType<typeof setup>["current"]["client"],
    e: Error,
  ) =>
    act(() =>
      client
        .fetchQuery({
          queryKey: ["x", e.message],
          queryFn: () => Promise.reject(e),
        })
        .catch(() => undefined),
    );
  const signedInSetup = () => {
    localStorage.setItem("vbk_token", "t");
    writeShop(TEST_SHOP);
    return setup();
  };

  it("a query refused as UNAUTHENTICATED signs out", async () => {
    const result = signedInSetup();
    await failQuery(result.current.client, refused);
    expect(result.current.session.isAuthed).toBe(false);
    expect(localStorage.getItem("vbk_token")).toBeNull();
    expect(localStorage.getItem("vbk_shop")).toBeNull();
  });

  it("an HTTP 401 from a mutation signs out", async () => {
    const result = signedInSetup();
    const { client } = result.current;
    await act(() =>
      client
        .getMutationCache()
        .build(client, {
          mutationFn: () =>
            Promise.reject(new ApiError("login required", "INTERNAL", 401)),
        })
        .execute(undefined)
        .catch(() => undefined),
    );
    expect(result.current.session.isAuthed).toBe(false);
  });

  it.each(["FORBIDDEN", "NETWORK", "NOT_FOUND", "BAD_USER_INPUT"])(
    "%s keeps the session",
    async (code) => {
      const result = signedInSetup();
      await failQuery(result.current.client, new ApiError(code, code));
      expect(result.current.session.isAuthed).toBe(true);
      expect(localStorage.getItem("vbk_token")).toBe("t");
    },
  );

  it("a refused sign-in while signed out changes nothing", async () => {
    writeShop(TEST_SHOP);
    const result = setup();
    await failQuery(result.current.client, refused);
    expect(result.current.session.isAuthed).toBe(false);
    expect(readShop()).toEqual(TEST_SHOP);
  });
});
