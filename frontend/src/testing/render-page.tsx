import type { ReactElement } from "react";
import { render } from "@testing-library/react";
import { writeShop } from "@/lib/session/stored-shop";
import type { Shop } from "@/lib/types";
import { TestProvider } from "./test-provider";

/** Deliberately not the demo shop, so a hard-coded id shows up. */
export const TEST_SHOP: Shop = {
  id: "shop-9",
  name: "Rina Store",
  ownerName: "Rina Das",
  preferredLanguage: "en-IN",
  timezone: "Asia/Kolkata",
};

/** Renders a page as the signed-in owner of TEST_SHOP. */
export function renderPage(page: ReactElement) {
  localStorage.setItem("vbk_token", "token-9");
  writeShop(TEST_SHOP);
  return render(page, { wrapper: TestProvider });
}
