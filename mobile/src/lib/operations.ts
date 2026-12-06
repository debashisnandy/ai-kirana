/**
 * GraphQL operation strings. Responsibility: the exact query/mutation
 * text the mobile app may send, copied verbatim from the frozen contract
 * examples (backend/internal/contract/examples).
 * Must never: contain an operation whose contract `consumers` do not
 * include "mobile" (06 transcripts, 09 ledger, 10 demand, 11 feedback
 * stay web/agent-only), or reword a string. Guard: §9.3 contract test.
 * Sources: 14-sign-in-with-google, 15-register-shop, 16-sign-in-with-password,
 * 04-trigger, 05-needs-review, 07-confirm,
 * 08-customer-dues, 12-dashboard, 13-dismiss. 01-healthz and 03-upload
 * are REST (see api.ts), not GraphQL.
 */
export const OPS = {
  signInWithGoogle:
    "mutation SignInWithGoogle($idToken: String!) { signInWithGoogle(idToken: $idToken) { status email displayName auth { token expiresAt shop { id name ownerName preferredLanguage timezone } } } }",
  signInWithPassword:
    "mutation SignInWithPassword($idToken: String!) { signInWithPassword(idToken: $idToken) { token expiresAt shop { id name ownerName preferredLanguage timezone } } }",
  registerShop:
    "mutation RegisterShop($idToken: String!, $input: RegisterShopInput!) { registerShop(idToken: $idToken, input: $input) { token expiresAt shop { id name ownerName preferredLanguage timezone } } }",
  trigger:
    "mutation Trigger($shopId: ID!, $date: Date!) { triggerProcessing(shopId: $shopId, date: $date) { id state stage processedChunks totalChunks message } }",
  needsReview:
    "query NeedsReview($shopId: ID!) { needsReview(shopId: $shopId) { id customer { id name } type amount items { name quantity } dueHint excerpt confidence needsReview confirmed sessionId createdAt } }",
  confirm:
    "mutation Confirm($id: ID!, $kind: ExtractionKind!) { confirmExtraction(id: $id, kind: $kind) }",
  dismiss:
    "mutation Dismiss($id: ID!, $kind: ExtractionKind!) { dismissExtraction(id: $id, kind: $kind) }",
  dues: "query Dues($shopId: ID!) { customerDues(shopId: $shopId) { customer { id name } totalDue entryCount lastEntryAt } }",
  dashboard:
    "query Dashboard($shopId: ID!, $date: Date!) { dashboard(shopId: $shopId, date: $date) { totalKhataGivenToday totalRecoveredToday openDuesCount needsReviewCount improvementScore topDemand { itemName count } latestFeedback { text sentiment } lastJob { state } } }",
} as const;

/** Operation display names present in OPS (contract-guard test input). */
export const OPERATION_NAMES = [
  "SignInWithGoogle",
  "SignInWithPassword",
  "RegisterShop",
  "Trigger",
  "NeedsReview",
  "Confirm",
  "Dismiss",
  "Dues",
  "Dashboard",
] as const;
