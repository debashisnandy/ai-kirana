# Expected results for the real audio samples

> **Status: LOCKED — accepted by the user on 6 Dec 2026.** Change only with the user's
> agreement; never edit it to make a P11 run pass.
>
> Origin: drafted by Claude from two Gemini transcriptions (`gemini-3.1-pro-preview`, global
> endpoint, and `gemini-3.5-flash`, `asia-south1`), which agreed on every customer and amount;
> reviewed and accepted by the user. The open questions of the draft are settled in the
> **Decisions** under each clip.
>
> Used by: execution-plan P11 (live Gemini check) and P13 (demo). Unit tests do not read it.

**Vocabulary** (same as the backend, `backend/internal/graph/schema.graphqls`):
khata `type` = `CREDIT` (customer owes the shop) or `PAYMENT` (customer paid);
demand = an item asked for or out of stock; feedback `category` = `QUALITY | PRICE | SERVICE |
CLEANLINESS | OTHER`, `sentiment` = `POSITIVE | NEUTRAL | NEGATIVE`.
Amounts are rupees. `excerpt` must be words from the native-script transcript (the backend drops a
record whose excerpt is not in the transcript, and an amount not written in its excerpt becomes
"amount unclear").

**Pass rule for P11:** a clip passes when every expected khata record is found with the same
customer and type, its amount is one of the **accepted amounts** in the table, no extra khata
record is created, and the demand/feedback items match (kind, item, category, sentiment).
"Unclear" means the backend returns `amount: null` ("amount unclear"). Customer names match in
either script or in Latin transliteration. Speaker roles, the wording of `text` and digits vs
words in the transcript are not scored.

All four clips are mostly the shopkeeper speaking (notes read aloud plus short talk with
customers). Both models labelled every line as the shopkeeper.

---

## 1. `hindi-sample-00.mp3` (Hindi, 29 s)

**Transcript (pro model):**

| # | Hindi | English |
|---|---|---|
| 1 | गुप्ता जी का 50 पैसा पेंडिंग है। | Gupta ji's "50 paisa" is pending. |
| 2 | मिश्रा जी ने आज 100 रुपये का पेमेंट किया है। | Mishra ji paid 100 rupees today. |
| 3 | मेथी का स्टॉक इस बार अच्छा नहीं आया है। | The methi stock was not good this time. |
| 4 | पेप्सोडेंट का नया स्टॉक आ गया है। | New Pepsodent stock has arrived. |
| 5 | चौधरी बाबू का 100 रुपया पेंडिंग है। | Chaudhary babu's 100 rupees is pending. |

**Expected records:**

| Kind | Customer | Type / category | Accepted amount | Due hint | Excerpt |
|---|---|---|---|---|---|
| khata | Gupta ji | CREDIT | 50 **or** unclear | — | गुप्ता जी का 50 पैसा पेंडिंग है |
| khata | Mishra ji | PAYMENT | 100 | — | मिश्रा जी ने आज 100 रुपये का पेमेंट किया है |
| khata | Chaudhary babu | CREDIT | 100 | — | चौधरी बाबू का 100 रुपया पेंडिंग है |
| feedback | — | QUALITY, NEGATIVE | — | — | मेथी का स्टॉक इस बार अच्छा नहीं आया है |

**Decisions:**
- Line 1 ("50 पैसा"): spoken amount is ambiguous (50 paise, or "50" in everyday speech). Accepted:
  **50**, or **unclear**. A model reading of ₹0.50 cannot reach the owner: the backend check
  `AmountInText` (`backend/internal/llm/gemini_provider.go`) finds only "50" in the excerpt and
  turns 0.50 into unclear.
- Line 4 ("new Pepsodent stock arrived"): **no record**. A feedback entry for it does not fail
  the clip (an extra feedback is reported, not scored); an extra khata record does.

---

## 2. `hindi-sample-01.mp3` (Hindi, 40 s)

**Transcript (pro model):**

| # | Hindi | English |
|---|---|---|
| 1 | और मिश्रा जी, बताइए क्या चल रहा है? घर पे सब ठीक-ठाक? आज बोलिए क्या चाहिए? | Mishra ji, how are things? All well at home? What do you need today? |
| 2 | अच्छा, सौ रुपये मिश्रा जी के आज मिल गए। | OK, received 100 rupees from Mishra ji today. |
| 3 | अरे गुप्ता जी, वो तीन सौ रुपये का क्या हुआ? आज नहीं दोगे क्या? कल दोगे तीन सौ रुपये? ठीक है, गुप्ता जी के तीन सौ रुपये बाकी हैं फिर। | Gupta ji, what about the 300 rupees? Not today? You'll give 300 tomorrow? OK, Gupta ji owes 300 then. |
| 4 | और श्याम बाबू, क्या चाहिए? क्या? कल का टूथपेस्ट का स्टॉक खराब आया है? | Shyam babu, what do you need? What? Yesterday's toothpaste stock was bad? |

**Expected records:**

| Kind | Customer | Type / category | Accepted amount | Due hint | Excerpt |
|---|---|---|---|---|---|
| khata | Mishra ji | PAYMENT | 100 **or** unclear | — | सौ रुपये मिश्रा जी के आज मिल गए |
| khata | Gupta ji | CREDIT | 300 **or** unclear | tomorrow | गुप्ता जी के तीन सौ रुपये बाकी हैं फिर |
| feedback | (Shyam babu) | QUALITY, NEGATIVE | — | — | कल का टूथपेस्ट का स्टॉक खराब आया है |

**Decisions:**
- Amounts are spoken as words ("सौ", "तीन सौ"). The backend keeps an amount only if it is
  written in digits in the excerpt (`AmountInText`, P2 D-4); both models wrote the words, so
  **unclear counts as a pass** here. Accepting Hindi/Bengali number words is a backend change
  in the backlog (execution-plan §7), not part of v3.
- Gupta ji's 300 is a **new credit** in this clip.

---

## 3. `bengali-sample-00.mp3` (Bengali, 34 s)

**Transcript (pro model):**

| # | Bengali | English |
|---|---|---|
| 1 | রমেশের ৫০০ টাকা বাকি | Ramesh owes 500 rupees. |
| 2 | শ্যাম ৪০ টাকা আজ দিয়ে গেল | Shyam paid 40 rupees today. |
| 3 | মন্টু কাকু ৫০ টাকা দেবে কালকে | Montu kaku will give 50 rupees tomorrow. |
| 4 | পাশের ফ্ল্যাটের রাহুল ৩০ টাকার টুথপেস্ট নিল | Rahul from the next flat took toothpaste for 30 rupees. |
| 5 | পেপসোডেন্টের স্টকটা শেষ হয়ে গেল আজকে | The Pepsodent stock ran out today. |

**Expected records:**

| Kind | Customer | Type / category | Accepted amount | Due hint | Excerpt |
|---|---|---|---|---|---|
| khata | Ramesh | CREDIT | 500 | — | রমেশের ৫০০ টাকা বাকি |
| khata | Shyam | PAYMENT | 40 | — | শ্যাম ৪০ টাকা আজ দিয়ে গেল |
| khata | Montu kaku | CREDIT | 50 | tomorrow | মন্টু কাকু ৫০ টাকা দেবে কালকে |
| khata | Rahul | CREDIT | 30 | — | পাশের ফ্ল্যাটের রাহুল ৩০ টাকার টুথপেস্ট নিল |
| demand | — | Pepsodent (out of stock) | — | — | পেপসোডেন্টের স্টকটা শেষ হয়ে গেল আজকে |

**Decisions:**
- Line 4: Rahul took the toothpaste **on credit** (CREDIT 30).
- Line 5: out of stock is a **demand** signal (same rule as the golden fixture
  `hi-credit-suresh`, "Maggi खत्म हो गई"). A feedback entry instead of demand fails this item.
- The name is "শ্যাম" (Shyam); "স্যাম" also matches (same name, spelling variant).

---

## 4. `bengali-sample-01.mp3` (Bengali, 23 s)

**Transcript (pro model):**

| # | Bengali | English |
|---|---|---|
| 1 | মিত্র বাবু আজকে 500 টাকা দিয়ে গেল | Mitra babu paid 500 rupees today. |
| 2 | শ্যাম বাবু বলেছে 300 টাকা দুদিন পর দেবে | Shyam babu said he will give 300 rupees in two days. |
| 3 | এবারে নুনটা ভালো আসেনি ড্যামেজড এসছে | The salt was not good this time, it came damaged. |
| 4 | আরে রমেশ কাকা তুমি কেমন আছো | Hey Ramesh kaka, how are you? |
| 5 | বাড়িতে সব ঠিকঠাক চলছে তো | All well at home? |

**Expected records:**

| Kind | Customer | Type / category | Accepted amount | Due hint | Excerpt |
|---|---|---|---|---|---|
| khata | Mitra babu | PAYMENT | 500 | — | মিত্র বাবু আজকে 500 টাকা দিয়ে গেল |
| khata | Shyam babu | CREDIT | 300 | in two days | শ্যাম বাবু বলেছে 300 টাকা দুদিন পর দেবে |
| feedback | — | QUALITY, NEGATIVE | — | — | এবারে নুনটা ভালো আসেনি ড্যামেজড এসছে |

Lines 4–5 (greeting Ramesh kaka): **no record**.

**Decisions:**
- Line 2: Shyam babu **owes** 300 (new CREDIT, due in two days).
- Mitra babu's PAYMENT 500 has no earlier credit in these clips; that is intended.

---

## 5. Across clips (for the P13 demo)

If all four clips are uploaded to one shop on one day and every record is approved:

| Customer | Credits | Payments | Note |
|---|---|---|---|
| Gupta ji | ₹50 or unclear (clip 1) + ₹300 or unclear (clip 2) | — | Two separate credits |
| Mishra ji | — | ₹100 (clip 1) + ₹100 or unclear (clip 2) | Two separate payments |
| Chaudhary babu | ₹100 | — | |
| Ramesh | ₹500 | — | Also greeted in clip 4 (no record) |
| Shyam / Shyam babu | ₹300 (clip 4) | ₹40 (clip 3) | The backend groups customers by name, so "শ্যাম" and "শ্যাম বাবু" (and Hindi "श्याम बाबू" in clip 2, feedback only) may show as separate customers; either is accepted |
| Montu kaku | ₹50 | — | |
| Rahul | ₹30 | — | |
| Mitra babu | — | ₹500 | |

For the agent question "Who owes me money?", the expected answer lists the customers with
approved credits above (only after the owner approves them).
