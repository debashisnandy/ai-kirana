import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { navigate } from "./navigate";
import {
  APP_PAGES,
  APP_ROUTES,
  NAVIGATE_EVENT,
  PUBLIC_ROUTES,
  ROUTES,
  legacyHashTarget,
  nextFromSearch,
  routeFromPath,
  safeNext,
} from "./routes";
import { useRoute } from "./use-route";

beforeEach(() => {
  window.history.replaceState(null, "", "/");
});

describe("routeFromPath", () => {
  it.each(ROUTES)("knows %s", (r) => expect(routeFromPath(r)).toBe(r));
  it("combines public and app routes", () => {
    expect(PUBLIC_ROUTES).toEqual(["/", "/auth"]);
    expect(APP_ROUTES).toHaveLength(APP_PAGES.length);
  });
  it.each([
    "/dashboard/",
    "/DASHBOARD",
    "/x",
    "/khata",
    "/auth/",
    "/dashboard/khata/",
    "",
  ])("maps %j to not-found", (path) =>
    expect(routeFromPath(path)).toBe("not-found"),
  );
});

describe("legacyHashTarget", () => {
  it.each(APP_PAGES.filter((p) => p !== ""))("maps #%s to /dashboard%s", (p) =>
    expect(legacyHashTarget(`#${p}`)).toBe(`/dashboard${p}`),
  );
  it.each(["#/", "#"])("maps %j to /dashboard", (hash) =>
    expect(legacyHashTarget(hash)).toBe("/dashboard"),
  );
  it("maps unknown legacy hash #/nope to /dashboard", () => {
    expect(legacyHashTarget("#/nope")).toBe("/dashboard");
  });
  it.each(["#/ui", "", "#try", "#main"])("ignores %j (returns null)", (hash) =>
    expect(legacyHashTarget(hash)).toBeNull(),
  );
});

describe("safeNext", () => {
  it.each(APP_ROUTES)("accepts %s", (route) =>
    expect(safeNext(route)).toBe(route),
  );
  it.each([
    "//evil.com",
    "https://x",
    "https://galla-ai.in/dashboard",
    "/auth",
    "/",
    "/dashboard/nope",
    "/dashboard/",
    "",
    null,
    undefined,
  ])("rejects %j and falls back to /dashboard", (value) =>
    expect(safeNext(value)).toBe("/dashboard"),
  );
  it("reads next from a query string", () => {
    expect(nextFromSearch("?next=%2Fdashboard%2Fkhata")).toBe(
      "/dashboard/khata",
    );
    expect(nextFromSearch("?next=%2F%2Fevil.com")).toBe("/dashboard");
  });
});

describe("navigate", () => {
  it("pushes a new history entry by default and replaces when requested", () => {
    const push = vi.spyOn(window.history, "pushState");
    const replace = vi.spyOn(window.history, "replaceState");
    navigate("/dashboard/khata");
    expect(push).toHaveBeenCalledWith(null, "", "/dashboard/khata");
    expect(window.location.pathname).toBe("/dashboard/khata");
    navigate("/auth", { replace: true });
    expect(replace).toHaveBeenCalledWith(null, "", "/auth");
    expect(window.location.pathname).toBe("/auth");
    push.mockRestore();
    replace.mockRestore();
  });

  it("does nothing when already at the target URL", () => {
    navigate("/dashboard/khata");
    const push = vi.spyOn(window.history, "pushState");
    const replace = vi.spyOn(window.history, "replaceState");
    const onNav = vi.fn();
    window.addEventListener(NAVIGATE_EVENT, onNav);
    navigate("/dashboard/khata");
    navigate("/dashboard/khata", { replace: true });
    window.removeEventListener(NAVIGATE_EVENT, onNav);
    expect(push).not.toHaveBeenCalled();
    expect(replace).not.toHaveBeenCalled();
    expect(onNav).not.toHaveBeenCalled();
    push.mockRestore();
    replace.mockRestore();
  });
});

describe("useRoute", () => {
  it("follows push, replace and popstate, and unsubscribes on unmount", () => {
    const remove = vi.spyOn(window, "removeEventListener");
    const { result, unmount } = renderHook(useRoute);
    expect(result.current).toBe("/");

    act(() => navigate("/dashboard/khata"));
    expect(result.current).toBe("/dashboard/khata");

    act(() => navigate("/dashboard/reports", { replace: true }));
    expect(result.current).toBe("/dashboard/reports");

    act(() => {
      window.history.replaceState(null, "", "/auth");
      window.dispatchEvent(new PopStateEvent("popstate"));
    });
    expect(result.current).toBe("/auth");

    unmount();
    expect(remove).toHaveBeenCalledWith("popstate", expect.any(Function));
    expect(remove).toHaveBeenCalledWith(NAVIGATE_EVENT, expect.any(Function));
    remove.mockRestore();
  });
});
