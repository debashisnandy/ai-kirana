import type {
  Dashboard,
  DemandSignal,
  FeedbackEntry,
  KhataEntry,
  Report,
  ChatMsg,
} from "./types";
export const MOCK_SHOP = {
  id: "shop-1",
  name: "Mondal Store",
  ownerName: "Arun Mondal",
  preferredLanguage: "en-IN",
  timezone: "Asia/Kolkata",
};
export const MOCK_KHATA: KhataEntry[] = [
  {
    id: "k1",
    customerName: "Ramesh-da",
    items: [
      { name: "Chawal (rice)", quantity: "2 kg" },
      { name: "Tel (oil)", quantity: "1 L" },
    ],
    amount: 640,
    type: "CREDIT",
    dueHint: "masher seshe (month end)",
    excerpt:
      "Ramesh-da, 2kg chawal ar 1L tel khata-te likhe dao, masher seshe debo",
    confidence: 0.92,
    needsReview: false,
    confirmed: true,
    createdAt: "2026-11-30T09:12:00Z",
  },
  {
    id: "k2",
    customerName: "Bablu-da",
    items: [{ name: "Chini (sugar)", quantity: "1 kg" }],
    amount: 120,
    type: "CREDIT",
    dueHint: "next week",
    excerpt: "Bablu-da chini 1kg khata, next week debo",
    confidence: 0.54,
    needsReview: true,
    confirmed: false,
    createdAt: "2026-11-30T10:05:00Z",
  },
  {
    id: "k3",
    customerName: "Fatema Bibi",
    items: [{ name: "Aata", quantity: "5 kg" }],
    amount: 310,
    type: "CREDIT",
    excerpt: "Fatema bibi aata 5kg khata likhun",
    confidence: 0.88,
    needsReview: false,
    confirmed: true,
    createdAt: "2026-11-30T11:20:00Z",
  },
  {
    id: "k4",
    customerName: "Ramesh-da",
    items: [],
    amount: 300,
    type: "PAYMENT",
    excerpt: "Aager khata-r 300 taka dilam",
    confidence: 0.95,
    needsReview: false,
    confirmed: true,
    paidAmount: 300,
    createdAt: "2026-11-30T12:00:00Z",
  },
];
export const MOCK_DEMAND: DemandSignal[] = [
  {
    id: "d1",
    itemName: "Horlicks",
    count: 14,
    status: "OPEN",
    excerpt: "Dada, Horlicks achhe? Nei? Tahole kal ene rekho",
    confidence: 0.91,
    needsReview: false,
    lastSeenAt: "2026-11-30T10:00:00Z",
  },
  {
    id: "d2",
    itemName: "Amla Hair Oil",
    count: 8,
    status: "OPEN",
    excerpt: "Amla tel nei? Ene rekho dada",
    confidence: 0.87,
    needsReview: false,
    lastSeenAt: "2026-11-30T09:00:00Z",
  },
  {
    id: "d3",
    itemName: "Basmati Chawal",
    count: 5,
    status: "OPEN",
    excerpt: "Basmati chawal pawa jabe?",
    confidence: 0.48,
    needsReview: true,
    lastSeenAt: "2026-11-29T18:00:00Z",
  },
];
export const MOCK_FEEDBACK: FeedbackEntry[] = [
  {
    id: "f1",
    category: "QUALITY",
    sentiment: "NEGATIVE",
    text: "Chini quality not good this time",
    excerpt: "Chini-ta ebar bhalo na, aager barer moto na",
    confidence: 0.89,
    needsReview: false,
    createdAt: "2026-11-30T08:30:00Z",
  },
  {
    id: "f2",
    category: "SERVICE",
    sentiment: "POSITIVE",
    text: "Owner helpful, quick service",
    excerpt: "Dada khub bhalo, taratari diye dilen",
    confidence: 0.93,
    needsReview: false,
    createdAt: "2026-11-30T09:40:00Z",
  },
  {
    id: "f3",
    category: "PRICE",
    sentiment: "NEUTRAL",
    text: "Tel price slightly high",
    excerpt: "Tel-er daam ektu beshi mone holo",
    confidence: 0.58,
    needsReview: true,
    createdAt: "2026-11-30T11:00:00Z",
  },
];
const breakdown = (base: number) => [
  {
    key: "sentiment",
    label: "Feedback sentiment (30%)",
    weight: 0.3,
    value: base,
  },
  {
    key: "complaint",
    label: "Complaint reduction (25%)",
    weight: 0.25,
    value: base - 4,
  },
  {
    key: "demand",
    label: "Demand fulfilment (20%)",
    weight: 0.2,
    value: base + 3,
  },
  {
    key: "recovery",
    label: "Khata recovery (15%)",
    weight: 0.15,
    value: base - 8,
  },
  { key: "volume", label: "Volume trend (10%)", weight: 0.1, value: base + 6 },
];
export const MOCK_REPORTS: Record<string, Report> = {
  DAILY: {
    period: "DAILY",
    periodStart: "2026-11-30",
    improvementScore: 72,
    scoreBreakdown: breakdown(72),
    payload: {
      totalKhataGiven: 4210,
      totalRecovered: 1850,
      topDemand: ["Horlicks", "Amla Oil"],
      feedbackThemes: ["Sugar quality", "Oil price"],
    },
  },
  WEEKLY: {
    period: "WEEKLY",
    periodStart: "2026-11-24",
    improvementScore: 68,
    scoreBreakdown: breakdown(68),
    payload: {
      totalKhataGiven: 28400,
      totalRecovered: 15200,
      topDemand: ["Horlicks", "Basmati"],
      feedbackThemes: ["Sugar quality"],
    },
  },
  MONTHLY: {
    period: "MONTHLY",
    periodStart: "2026-11-01",
    improvementScore: 64,
    scoreBreakdown: breakdown(64),
    payload: {
      totalKhataGiven: 112000,
      totalRecovered: 68000,
      topDemand: ["Horlicks"],
      feedbackThemes: ["Quality", "Price"],
    },
  },
};
export const MOCK_DASHBOARD: Dashboard = {
  totalKhataGivenToday: 4210,
  totalRecoveredToday: 1850,
  openDuesCount: 18,
  needsReviewCount: 3,
  improvementScore: 72,
  topDemand: MOCK_DEMAND,
  latestFeedback: MOCK_FEEDBACK,
};
export const MOCK_CHAT: ChatMsg[] = [
  {
    id: "c1",
    role: "assistant",
    content:
      "Hello Arun! I can help using your shop data. Ask me about Horlicks, khata or feedback.",
    createdAt: "2026-11-30T08:00:00Z",
  },
];
export function mockChatAnswer(q: string): string {
  const s = q.toLowerCase();
  if (
    s.includes("horlicks") ||
    s.includes("demand") ||
    s.includes("chaichhe") ||
    s.includes("order")
  )
    return "Ei soptaye sabcheye beshi chaichhe Horlicks (14 bar), tarpor Amla Hair Oil (8 bar). Kal-er order-e Horlicks age rakhun. [Source: Demand Board]";
  if (s.includes("khata") || s.includes("due") || s.includes("baki"))
    return "Aaj khata deowa ₹4,210, ferot esheche ₹1,850. Ramesh-da-r baki ₹340 (₹640 − ₹300 payment). Mot 18 jon-er khata khola ache.";
  if (s.includes("feedback") || s.includes("complain"))
    return "Latest feedback: chini-r quality niye complaint esheche — supplier change bhabhte paren. Service niye positive feedback-o ache.";
  return "Apnar dokaner data onujayi: aaj khata ₹4,210, top demand Horlicks, Improvement Score 72/100. Aro nirdishto kore jiggasa korun — khata, demand ba feedback?";
}
