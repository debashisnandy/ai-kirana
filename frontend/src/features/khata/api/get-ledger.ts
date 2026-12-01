import { useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { MOCK_KHATA } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import type { KhataEntry } from "@/lib/types";

interface RawEntry {
  id: string;
  amount: number | null;
  type: "CREDIT" | "PAYMENT";
  excerpt: string;
  confidence: number;
  needsReview: boolean;
  confirmed?: boolean;
  paidAmount?: number;
  dueHint?: string;
  customer?: { name?: string };
  items?: { name: string; quantity?: string }[];
}

const toEntry = (raw: RawEntry): KhataEntry => ({
  id: raw.id,
  customerName: raw.customer?.name || "Customer",
  items: raw.items || [],
  amount: raw.amount,
  type: raw.type || "CREDIT",
  dueHint: raw.dueHint,
  excerpt: raw.excerpt,
  confidence: raw.confidence,
  needsReview: raw.needsReview,
  confirmed: !!raw.confirmed,
  paidAmount: raw.paidAmount,
  createdAt: "",
});

/** `isDemo` is stored with the rows: a cached copy can't be recognized by identity. */
export interface LedgerData {
  rows: KhataEntry[];
  isDemo: boolean;
}
export const DEMO_LEDGER: LedgerData = { rows: MOCK_KHATA, isDemo: true };

// An empty ledger shows demo rows. That is decided here, once, so dismissing the
// last real row leaves an empty list instead of bringing demo rows back.
async function getLedger(shopId: string): Promise<LedgerData> {
  const r = await gql<{ khataLedger?: RawEntry[] }>(OPS.khata, { shopId });
  return r?.khataLedger?.length
    ? { rows: r.khataLedger.map(toEntry), isDemo: false }
    : DEMO_LEDGER;
}

export const ledgerKey = (shopId: string) => ["khata", shopId] as const;

export function useLedger() {
  const { shop } = useSession();
  return useQuery({
    queryKey: ledgerKey(shop.id),
    queryFn: () => getLedger(shop.id),
  });
}
