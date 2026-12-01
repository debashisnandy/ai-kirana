// Named GraphQL operations per docs/api-contract.md §4.6.
// This module is the source of truth for operation strings; lib/api.ts
// executes them (transport only) and re-exports OPS for existing imports.
export const OPS = {
  dashboard: `query GetDashboard($shopId:ID!,$date:Date!){dashboard(shopId:$shopId,date:$date){totalKhataGivenToday totalRecoveredToday openDuesCount needsReviewCount improvementScore}}`,
  khata: `query GetKhataLedger($shopId:ID!){khataLedger(shopId:$shopId){id amount type excerpt confidence needsReview confirmed paidAmount dueHint customer{name} items{name quantity}}}`,
  demand: `query GetDemandBoard($shopId:ID!,$period:Period!,$date:Date!){demandBoard(shopId:$shopId,period:$period,date:$date){id itemName count status excerpt confidence needsReview}}`,
  feedback: `query GetFeedbackBoard($shopId:ID!,$period:Period!,$date:Date!){feedbackBoard(shopId:$shopId,period:$period,date:$date){id category sentiment text excerpt confidence}}`,
  reports: `query GetReports($shopId:ID!,$period:Period!){reports(shopId:$shopId,period:$period){id period improvementScore}}`,
  chat: `query GetChatHistory($shopId:ID!){chatHistory(shopId:$shopId){id role content createdAt}}`,
  login: `mutation Login($email:String!,$password:String!){login(email:$email,password:$password){token expiresAt shop{id name ownerName preferredLanguage timezone}}}`,
  trigger: `mutation TriggerProcessing($shopId:ID!,$date:Date!){triggerProcessing(shopId:$shopId,date:$date){id state stage message}}`,
  // Variable MUST be named $khataEntryId: the backend binds variables by name (QA P0-1).
  markPaid: `mutation MarkKhataPaid($khataEntryId:ID!,$amount:Float){markKhataPaid(khataEntryId:$khataEntryId,amount:$amount){id paidAmount}}`,
  confirm: `mutation ConfirmExtraction($id:ID!,$kind:ExtractionKind!){confirmExtraction(id:$id,kind:$kind)}`,
  dismiss: `mutation DismissExtraction($id:ID!,$kind:ExtractionKind!){dismissExtraction(id:$id,kind:$kind)}`,
  sendChat: `mutation SendChatMessage($shopId:ID!,$message:String!){sendChatMessage(shopId:$shopId,message:$message){id role content citedSessionIds createdAt}}`,
  settings: `mutation UpdateShopSettings($shopId:ID!,$input:UpdateShopInput!){updateShopSettings(shopId:$shopId,input:$input){id name ownerName preferredLanguage timezone}}`,
} as const;

// Operation names that have a string in OPS above. Names without an OPS
// entry yet (GetCustomerDues, GetNeedsReview, GetTranscripts, RegisterDevice)
// are intentionally NOT listed — add them here only with their operation.
export const OPERATION_NAMES = [
  "GetDashboard",
  "GetKhataLedger",
  "GetDemandBoard",
  "GetFeedbackBoard",
  "GetReports",
  "GetChatHistory",
  "Login",
  "TriggerProcessing",
  "MarkKhataPaid",
  "ConfirmExtraction",
  "DismissExtraction",
  "SendChatMessage",
  "UpdateShopSettings",
] as const;
