"""The only GraphQL documents the agent may send (contract examples 05, 08, 10, 11, 12).

``ALLOWED`` is the client's allow-list (QA D-60): the backend executes any known root field it
finds in a document, whatever the operation keyword, so checking keywords is not enough. The
client sends a document only if it is byte-for-byte one of these.
"""

Q_DUES = "query Dues($shopId: ID!) { customerDues(shopId: $shopId) { customer { id name } totalDue entryCount lastEntryAt } }"
Q_PENDING = (
    "query NeedsReview($shopId: ID!) { needsReview(shopId: $shopId) { id customer { id name } type amount "
    "items { name quantity } dueHint excerpt confidence needsReview confirmed sessionId createdAt } }"
)
Q_DEMAND = (
    "query Demand($shopId: ID!, $period: Period!, $date: Date!) { demandBoard(shopId: $shopId, period: $period, "
    "date: $date) { id itemName count status excerpt confidence } }"
)
Q_FEEDBACK = (
    "query Feedback($shopId: ID!, $period: Period!, $date: Date!) { feedbackBoard(shopId: $shopId, period: $period, "
    "date: $date) { id category sentiment text excerpt confidence } }"
)
Q_DASHBOARD = (
    "query Dashboard($shopId: ID!, $date: Date!) { dashboard(shopId: $shopId, date: $date) { totalKhataGivenToday "
    "totalRecoveredToday openDuesCount needsReviewCount improvementScore topDemand { itemName count } "
    "latestFeedback { text sentiment } lastJob { state } } }"
)

#: Documents the client will send, and nothing else.
ALLOWED = frozenset({Q_DUES, Q_PENDING, Q_DEMAND, Q_FEEDBACK, Q_DASHBOARD})
