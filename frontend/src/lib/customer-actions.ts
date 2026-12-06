import { useMutation, useQueryClient } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useSession } from "@/lib/session/session-context";

export const customersKey = (shopId: string) => ["customers", shopId] as const;

/** Updates a customer label and refreshes the candidate labels in Needs review. */
export function useAddCustomerLabel() {
  const { shop } = useSession();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({
      customerId,
      label,
    }: {
      customerId: string;
      label: string;
    }) => gql(OPS.addCustomerLabel, { customerId, label }),
    onSuccess: async () => {
      await Promise.all([
        client.invalidateQueries({ queryKey: customersKey(shop.id) }),
        client.invalidateQueries({ queryKey: ["khata", shop.id] }),
      ]);
    },
  });
}
