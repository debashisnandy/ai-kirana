import { act, render, renderHook, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { Link } from "@/components/link/link";
import { navigate } from "./navigate";
import { ROUTES, routeFromHash } from "./routes";
import { useRoute } from "./use-route";

const changed = () => window.dispatchEvent(new HashChangeEvent("hashchange"));
beforeEach(() => {
  window.location.hash = "";
});

describe("routeFromHash", () => {
  it.each(ROUTES)("knows %s", (r) => expect(routeFromHash(`#${r}`)).toBe(r));
  it.each(["", "#", "#/nope", "#khata", "#/khata/", "#/KHATA", "#/demo-a"])(
    "sends %j to the dashboard",
    (hash) => expect(routeFromHash(hash)).toBe("/"),
  );
});
describe("useRoute", () => {
  it("follows the hash and stops listening when unmounted", () => {
    const remove = vi.spyOn(window, "removeEventListener");
    const { result, unmount } = renderHook(useRoute);
    expect(result.current).toBe("/");
    act(() => {
      navigate("/khata");
      changed();
    });
    expect(result.current).toBe("/khata");
    unmount();
    expect(remove).toHaveBeenCalledWith("hashchange", expect.any(Function));
  });
});
it("navigate does nothing when already there", () => {
  navigate("/khata");
  const before = window.history.length;
  navigate("/khata");
  expect(window.history.length).toBe(before);
});
it("Link is a real anchor", () => {
  render(
    <Link to="/khata" className="x">
      Khata
    </Link>,
  );
  const link = screen.getByRole("link", { name: "Khata" });
  expect(link.getAttribute("href")).toBe("#/khata");
  expect(link.className).toBe("x");
});
