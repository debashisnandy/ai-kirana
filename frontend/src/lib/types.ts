import { shopDate } from "./dates";
export type Period = "DAILY" | "WEEKLY" | "MONTHLY";
export interface Shop {
  id: string;
  name: string;
  ownerName: string;
  preferredLanguage: string;
  timezone: string;
}
export type ReviewReason =
  "UNCLEAR_AMOUNT" | "SAME_NAME" | "LOW_CONFIDENCE" | "MISSING_CONFIRMING_LINE";
export interface CustomerCandidate {
  customer: { id: string; name: string; labels: string[] };
  balance: number;
}
export interface EvidenceSpan {
  sessionId: string;
  lineIds: string[];
  words: string;
  startSec: number | null;
  endSec: number | null;
  audioUrl: string | null;
}
export interface KhataEntry {
  id: string;
  customerName: string;
  reviewReasons?: ReviewReason[];
  candidates?: CustomerCandidate[];
  evidence?: EvidenceSpan;
  items: { name: string; quantity?: string }[];
  amount: number | null;
  type: "CREDIT" | "PAYMENT";
  dueHint?: string;
  excerpt: string;
  confidence: number;
  needsReview: boolean;
  confirmed: boolean;
  paidAmount?: number;
  createdAt: string;
}
export interface DemandSignal {
  id: string;
  itemName: string;
  count: number;
  status: "OPEN" | "FULFILLED" | "DISMISSED";
  excerpt: string;
  confidence: number;
  needsReview: boolean;
  lastSeenAt: string;
}
export interface FeedbackEntry {
  id: string;
  category: string;
  sentiment: "POSITIVE" | "NEUTRAL" | "NEGATIVE";
  text: string;
  excerpt: string;
  confidence: number;
  needsReview: boolean;
  createdAt: string;
}
export interface ScoreFactor {
  key: string;
  label: string;
  weight: number;
  value: number;
}
export interface RecordingHour {
  dayOfWeek: number;
  hour: number;
  count: number;
}

export interface Report {
  period: Period;
  periodStart: string;
  periodEnd?: string;
  improvementScore: number;
  scoreBreakdown: ScoreFactor[];
  payload: {
    totalKhataGiven: number;
    totalRecovered: number;
    topDemand: string[];
    feedbackThemes: string[];
    recordingHours?: RecordingHour[];
  };
}
export interface Dashboard {
  totalKhataGivenToday: number;
  totalRecoveredToday: number;
  openDuesCount: number;
  needsReviewCount: number;
  /** Null until the first report exists. */
  improvementScore: number | null;
  topDemand: DemandSignal[];
  latestFeedback: FeedbackEntry[];
}
export interface ChunkItem {
  id: string;
  seq: number;
  startedAt: string;
  durationSec: number;
  size: number;
  status: "queued" | "uploading" | "uploaded" | "failed" | "recording";
  uploadStep?: "create" | "put" | "complete";
  blob?: Blob;
  checksum?: string;
}
export interface ChatMsg {
  id: string;
  role: "user" | "assistant";
  content: string;
  createdAt: string;
  citedSessionIds?: string[];
}
export const NEEDS_REVIEW_THRESHOLD = 0.6;
/** Today's date in the shop's time zone (not UTC: India is 5:30 ahead). */
export const todayISO = (timeZone = "") => shopDate(timeZone).iso;
