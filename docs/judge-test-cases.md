# Galla AI judge test cases

Use the verified [dashboard sign-in](https://galla-ai.in/auth) (dashboard pages live under `/dashboard/<page>`, e.g. `/dashboard/khata`, `/dashboard/reports`, `/dashboard/chat`, `/dashboard/transcripts`) or [mobile web](https://m.galla-ai.in). The judge credentials are supplied separately. TC4, TC5, and TC6 change the selected shop. Start with TC1–TC3 and TC7–TC9 if you want to see the preloaded demo before making changes.

| Case | Steps | Expected result and live source |
|---|---|---|
| TC1 · New shop | Choose Continue with Google, use a new enabled test account, and complete shop setup. | Identity Platform signs you in. The gateway opens an empty shop with access to its own Cloud SQL data. |
| TC2 · Demo sign-in | Sign in with the judge email and password on the dashboard or phone. | Identity Platform verifies the account. The gateway opens the imported judge shop with its live demo data. |
| TC3 · Evidence | In Khata, open Ramesh's ₹500 credit and play the evidence. | The record shows a native Bengali excerpt, line ID, and time. A signed URL plays that span of the source clip. |
| TC4 · Unclear amount | In Needs review, open Gupta ji's unclear credit. Enter ₹50 and approve. | Gupta ji's balance rises to ₹350 and record-service logs the owner's decision. |
| TC5 · Same name | Open a Shyam entry. Compare the balances for Building 4 and Doodhwala, choose one, and complete review. | Only the selected customer's balance changes when approved. The candidates were entered by the owner. |
| TC6 · Fresh recording | In a test shop, upload an audio clip with the dashboard simulator or record on the Android app. Then choose Process now. | The gateway acknowledges the signed upload. Processing stages update and the pipeline proposes pending records with evidence. Fast stages may pass between polls. |
| TC7 · Transcript privacy | Open the transcript from `bengali-sample-01.mp3` and find the greetings. | See the Mumbai Vertex AI labeller, displayed as the fallback path in the app. A line classified `NOT_BUSINESS` shows `[personal, removed]`. Uncertain lines can remain `NOT_SURE`. |
| TC8 · Dues question | In chat, ask “मुझे किसके पैसे लेने हैं?”, “কার কাছে টাকা পাব?” or “Who owes me money?” | The analysis service answers from approved shop records with sources. Review decisions in TC4 and TC5 can change the amounts. |
| TC9 · Report | Open Reports, choose Weekly, and inspect the heatmap and unmet demand. | The report is labelled estimated. The heatmap covers the four demo times and shows Pepsodent as unmet demand when extracted. |
| TC10 · Gemini Enterprise | After the P12 registration, open the Galla agent and ask the same dues question. | Agent Engine reads the same records through the gateway using its scoped read-only login. |

The release and data checks are tracked in the [deployment journal](../first-deploy.md) and [demo runbook](demo-runbook.md).
