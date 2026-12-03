import { useMutation } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { useSessionActions } from "@/lib/session/session-context";
import type { Shop } from "@/lib/types";

interface Options {
  onSaved: () => void;
  onError: (error: Error) => void;
}

/** Saves the shop profile. Returns the mutation, so callers can show it is busy. */
export function useUpdateSettings({ onSaved, onError }: Options) {
  const { setLang } = useLanguage();
  const { updateShop } = useSessionActions();
  return useMutation({
    mutationFn: ({ id, ...input }: Shop) =>
      gql<{ updateShopSettings?: Partial<Shop> | null }>(OPS.settings, {
        shopId: id,
        input: {
          name: input.name,
          ownerName: input.ownerName,
          preferredLanguage: input.preferredLanguage,
          timezone: input.timezone,
        },
      }),
    onSuccess: (reply, sent) => {
      // What the server kept, not what was typed: it may ignore an empty field.
      const shop: Shop = { ...sent, ...(reply?.updateShopSettings ?? {}) };
      // Signed out, or someone else signed in, while this was being saved.
      if (!updateShop(shop)) return;
      setLang(shop.preferredLanguage);
      onSaved();
    },
    onError,
  });
}
