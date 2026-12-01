import { act } from "@testing-library/react";
import { useQueryClient, type QueryClient } from "@tanstack/react-query";

let client: QueryClient | undefined;

/** Put next to a page to be able to reload its data from the test. */
export function Reload() {
  client = useQueryClient();
  return null;
}
export const reload = () => act(async () => client?.refetchQueries());
