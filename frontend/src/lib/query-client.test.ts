import { expect, it } from "vitest";
import { createQueryClient } from "./query-client";

it("never retries silently, refetches behind the owner's back, or waits offline", () => {
  const { queries, mutations } = createQueryClient().getDefaultOptions();
  expect(queries).toMatchObject({
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    networkMode: "always",
  });
  expect(mutations).toMatchObject({ retry: false, networkMode: "always" });
});
it("gives each app its own cache", () => {
  expect(createQueryClient()).not.toBe(createQueryClient());
});
