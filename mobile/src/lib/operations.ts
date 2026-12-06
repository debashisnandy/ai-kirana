/** GraphQL operations exercised by mobile against the gateway contract and existing sign-in API. */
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
    "query NeedsReview($shopId: ID!) { needsReview(shopId: $shopId) { id customer { id name } type amount items { name quantity } dueHint excerpt confidence needsReview confirmed sessionId createdAt spokenName reviewReasons candidates { customer { id name labels } balance reason } evidence { sessionId lineIds words startSec endSec audioUrl } } }",
  confirm:
    "mutation Confirm($id: ID!, $kind: ExtractionKind!) { confirmExtraction(id: $id, kind: $kind) }",
  dismiss:
    "mutation Dismiss($id: ID!, $kind: ExtractionKind!) { dismissExtraction(id: $id, kind: $kind) }",
  dues: "query Dues($shopId: ID!) { customerDues(shopId: $shopId) { customer { id name } totalDue entryCount lastEntryAt } }",
  dashboard:
    "query Dashboard($shopId: ID!, $date: Date!) { dashboard(shopId: $shopId, date: $date) { totalKhataGivenToday totalRecoveredToday openDuesCount needsReviewCount improvementScore topDemand { itemName count } latestFeedback { text sentiment } lastJob { state } } }",
  devices: `query GetDevices($shopId:ID!){devices(shopId:$shopId){id label}}`,
  registerDevice: `mutation RegisterDevice($shopId:ID!,$label:String!){registerDevice(shopId:$shopId,label:$label){id}}`,
  processingStatus: `query GetProcessingStatus($shopId:ID!,$date:Date!){processingStatus(shopId:$shopId,date:$date){id state stage message processedChunks totalChunks stageCounts{stage count}}}`,
  approveAllClear: `mutation ApproveAllClear($shopId:ID!){approveAllClear(shopId:$shopId)}`,
  selectCustomer: `mutation SelectCustomer($entryId:ID!,$customerId:ID!){selectCustomer(entryId:$entryId,customerId:$customerId){id reviewReasons customer{id name}}}`,
  updateKhata: `mutation UpdateKhata($id:ID!,$amount:Float!){updateKhataEntry(id:$id,amount:$amount){id amount}}`,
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
  "GetDevices",
  "RegisterDevice",
  "GetProcessingStatus",
  "ApproveAllClear",
  "SelectCustomer",
  "UpdateKhata",
] as const;
