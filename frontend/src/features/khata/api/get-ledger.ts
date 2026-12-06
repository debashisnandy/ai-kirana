import { useQuery } from "@tanstack/react-query";
import { gql, OPS } from "@/lib/api";
import { useLanguage } from "@/lib/i18n";
import { MOCK_KHATA } from "@/lib/mock";
import { useSession } from "@/lib/session/session-context";
import type {
  CustomerCandidate,
  EvidenceSpan,
  KhataEntry,
  ReviewReason,
} from "@/lib/types";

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
  createdAt?: string;
  customer?: { name?: string } | null;
  spokenName?: string | null;
  reviewReasons?: ReviewReason[];
  candidates?: CustomerCandidate[];
  evidence?: EvidenceSpan | null;
  items?: { name: string; quantity?: string }[];
}

const toEntry = (raw: RawEntry, unknownCustomer: string): KhataEntry => ({
  id: raw.id,
  customerName: raw.customer?.name || raw.spokenName || unknownCustomer,
  ...(raw.reviewReasons ? { reviewReasons: raw.reviewReasons } : {}),
  ...(raw.candidates ? { candidates: raw.candidates } : {}),
  ...(raw.evidence?.lineIds.length ? { evidence: raw.evidence } : {}),
  items: raw.items || [],
  amount: raw.amount,
  type: raw.type || "CREDIT",
  dueHint: raw.dueHint,
  excerpt: raw.excerpt,
  confidence: raw.confidence,
  needsReview: raw.needsReview,
  confirmed: !!raw.confirmed,
  paidAmount: raw.paidAmount,
  createdAt: raw.createdAt ?? "",
});

/** `isDemo` stays false for a live answer; demo rows are only shown after a failure. */
export interface LedgerData {
  rows: KhataEntry[];
  isDemo: boolean;
}
/** Shown only when the ledger failed to load, under a notice that says so. */
export const DEMO_LEDGER: LedgerData = { rows: MOCK_KHATA, isDemo: true };

// An empty ledger is empty: demo rows never stand in for a shop's real, empty book.
// No answer at all is a failure, not an empty book.
async function getLedger(
  shopId: string,
  emptyReply: string,
  unknownCustomer: string,
): Promise<LedgerData> {
  const r = await gql<{ khataLedger?: RawEntry[] | null }>(OPS.khata, {
    shopId,
  });
  if (!r || !Array.isArray(r.khataLedger)) throw new Error(emptyReply);
  return {
    rows: r.khataLedger.map((row) => toEntry(row, unknownCustomer)),
    isDemo: false,
  };
}

export const ledgerKey = (shopId: string) => ["khata", shopId] as const;

export function useLedger() {
  const { shop } = useSession();
  const { t } = useLanguage();
  return useQuery({
    queryKey: ledgerKey(shop.id),
    queryFn: () =>
      getLedger(shop.id, t("common.emptyReply"), t("review.unknownCustomer")),
  });
}
