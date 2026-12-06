# Live Gemini accuracy (P11)

Measured on 6 Dec 2026 against the deployed API in `build-with-gemini-516904` / `asia-south1`.
Every number on this page comes from a real run. Nothing was estimated, and no sample data was used.
The pass rule and the expected records come from the locked
[`audio-sample/expected.md`](../audio-sample/expected.md). It was not edited.

## Result

| | Deployed build | Audio model | Clips passed |
|---|---|---|---|
| Run 1 (baseline) | `0fe08f50d9be` (`galla-api-00002-g75`) | `gemini-3.5-flash-lite` | **2 / 4** |
| Run 2 | `3a9367d7cb0f` (`galla-api-00003-dpf`) | `gemini-3.5-flash` + tuned prompts | **4 / 4** |
| Run 3 | `3a9367d7cb0f` (`galla-api-00003-dpf`) | `gemini-3.5-flash` + tuned prompts | **3 / 4** |
| Run 4 (independent verifier, own scorer) | `3a9367d7cb0f` (`galla-api-00003-dpf`) | `gemini-3.5-flash` + tuned prompts | **4 / 4** |

**P11 gate met: at least 3 of 4 clips pass in every run on the current release** (11 of 12 clip-runs).
The text model is `gemini-3.5-flash` in every run. Health check: `mock:false, gemini:"google"`.

Golden fixtures: the live extraction test passed 4 / 4. It runs the text model over
`backend/internal/fixtures/data`. Three fixtures call Gemini; `no-speech` has an empty transcript, so
`Extract` returns early without a model call, as designed.

```bash
GOOGLE_CLOUD_PROJECT=build-with-gemini-516904 go test -tags=live -run Live -v ./internal/llm/
```

## Method

1. Signed in as the demo shop's owner (`shop-c57d64faaf61`, judge account, live Identity
   Platform token, then `signInWithPassword`).
2. `scripts/upload-samples.sh` uploaded each clip as one `audio/mpeg` chunk. The checksum was the SHA-256 of the file and the `startedAt` was 10:00 IST. Each clip went to **its own shop day**: `hindi-sample-00` → 2 Dec, `hindi-sample-01` → 3 Dec,
   `bengali-sample-00` → 4 Dec, `bengali-sample-01` → 5 Dec. The script then ran `triggerProcessing` for that day and read the transcript and records back through GraphQL. With one day per clip, each clip forms its own session. Otherwise the backend joins a whole day into one transcript.
3. Runs 2–4 re-uploaded the same files. The server answered `duplicate:true`, and processing replaced
   the day's unreviewed records. Every khata record is still **pending the owner's approval**.
4. A script applied the locked pass rule to each run. The scoring covers customer, type, accepted amount, no extra khata, and the expected demand and feedback.
   Raw output of every run: [`docs/accuracy-runs/`](accuracy-runs/).

## Per clip (current release)

The tables show **run 2**. Differences in runs 3 and 4 are noted under each table. Native-script excerpts are copied
from the stored records. "Unclear" means `amount: null`, which the owner enters on approval.

### 1. `hindi-sample-00.mp3`: run 2 ✅, run 3 ❌, run 4 ✅

| Expected | Got (run 2) | Excerpt |
|---|---|---|
| Gupta ji · CREDIT · 50 or unclear | गुप्ता जी · CREDIT · unclear | गुप्ता जी का 50 पैसा pending है |
| Mishra ji · PAYMENT · 100 | मिश्रा जी · PAYMENT · 100 | मिश्रा जी ने आज 100 रुपए का payment किया है |
| Chaudhary babu · CREDIT · 100 | चौधरी बाबू · CREDIT · 100 | चौधरी बाबू का 100 रुपए pending है |
| feedback QUALITY / NEGATIVE (methi) | QUALITY / NEGATIVE | अ मेथी का stock इस बार अच्छा नहीं आया है |

Run 3 had the same three khata records (Chaudhary's excerpt read "100 रुपया") and **missed the methi feedback**, its only
failure. Run 4 found all four items. Gupta ji's amount is unclear in every run, with confidence 0.3 (threshold / 2). That
means the evidence check removed a model amount that is not written in the excerpt. A reading of ₹0.50 for "50 पैसा" is the
likely cause, and unclear is an accepted outcome. No record was created for the Pepsodent line, as expected.

### 2. `hindi-sample-01.mp3`: run 2 ✅, run 3 ✅

| Expected | Got | Excerpt |
|---|---|---|
| Mishra ji · PAYMENT · 100 or unclear | मिश्रा जी · PAYMENT · 100 | अच्छा, 100 रुपए मिश्रा जी के आज मिल गए। |
| Gupta ji · CREDIT · 300 or unclear (due tomorrow) | गुप्ता जी · CREDIT · 300 · due "कल दोगे" | …ठीक है, गुप्ता जी के 300 रुपए बाकी हैं फिर। |
| feedback QUALITY / NEGATIVE (toothpaste) | QUALITY / NEGATIVE | क्या? कल का टूथपेस्ट का स्टॉक खराब आया है? |

The transcription prompt now writes clear amounts as digits, so the amounts are kept rather than unclear. Run 3
wrote the feedback line as "कल का toothpaste का stock खराब आया है?" (English words in Latin) and passed too.

### 3. `bengali-sample-00.mp3`: run 2 ✅, run 3 ✅

| Expected | Got | Excerpt |
|---|---|---|
| Ramesh · CREDIT · 500 | রমেশ · CREDIT · 500 | রমেশের 500 টাকা বাকি |
| Shyam · PAYMENT · 40 | শ্যাম · PAYMENT · 40 | শ্যাম 40 টাকা আজ দিয়ে গেল |
| Montu kaku · CREDIT · 50 (tomorrow) | মন্টু কাকু · CREDIT · 50 | মন্টু কাকু 50 টাকা দেবে কালকে |
| Rahul · CREDIT · 30 | রাহুল · CREDIT · 30 | পাশের ফ্ল্যাটের রাহুল 30 টাকার টুথপেস্ট নিল |
| demand Pepsodent (out of stock) | demand "Pepsodent" | পেপসোডেন্টের স্টকটা শেষ হয়ে গেল আজকে |

### 4. `bengali-sample-01.mp3`: run 2 ✅, run 3 ✅

| Expected | Got | Excerpt |
|---|---|---|
| Mitra babu · PAYMENT · 500 | মিত্রবাবু · PAYMENT · 500 | মিত্রবাবু আজকে 500 টাকা দিয়ে গেল |
| Shyam babu · CREDIT · 300 (in two days) | শ্যামবাবু · CREDIT · 300 · due "দুদিন পর দেবে" | শ্যামবাবু বলেছে 300 টাকা দুদিন পর দেবে |
| feedback QUALITY / NEGATIVE (salt) | QUALITY / NEGATIVE | এবারে নুনটা ভালো আসেনি, damaged এসেছে |

There was no record for greeting Ramesh kaka, as expected.

## Run 1: what failed and what changed

On the first deployed build, `gemini-3.5-flash-lite` **romanized every clip**, for example
"Gupta ji ka pachaas paisa pending hai" and "Ramesh er 500 taka baki". Hindi amounts were partly written as words ("ek sau", "teen sau"; `hindi-sample-01` had "100" once).
`hindi-sample-00` kept only one khata record, Mishra ji with an unclear amount. It lost Gupta ji's and Chaudhary babu's credits
and the methi feedback. `bengali-sample-00` recorded the Pepsodent demand as "toothpaste".
Raw output: `accuracy-runs/p11-run1-*.json`.

Diagnosis with direct live calls, outside the deployed API. The logs are in `accuracy-runs/predeploy-*.log`:

- The shop's language hint (`en-IN`) was **not** the cause. `flash-lite` romanized with `en-IN`, native, or
  `unknown` hints.
- `flash-lite` with an explicit native-script prompt wrote `bengali-sample-01` **in Devanagari**,
  and it dropped records between runs. Only 2 of 8 clip-runs passed (`predeploy-2`). The first log
  (`predeploy-1`) compares raw transcripts: `flash` with the old prompt against `flash-lite` with the script rule.
- `gemini-3.5-flash` with the final prompts passed 8 of 8 clip-runs, each clip twice (`predeploy-3`).

Changes, commit `3a9367d`. Each has a unit test that fails without it:

| Change | Where |
|---|---|
| The transcription prompt requires Hindi in Devanagari and Bengali in Bengali script, never romanized, with clear amounts as digits | `backend/internal/stt/stt.go` |
| The extraction prompt keeps brand names ("Pepsodent", not "toothpaste") and names the credit cues "pending", "will pay later", and "taken for an amount" | `backend/internal/llm/gemini_provider.go` |
| The cloud transcription model defaults to `gemini-3.5-flash` | `deploy/terraform/envs/demo/variables.tf` (+ test) |

The backend's compiled default is still `gemini-3.5-flash-lite`. It only applies when `GEMINI_AUDIO_MODEL` is unset. Cloud Run
sets it from Terraform. An existing QA test injects failures by model name, so the two model names must
stay distinct in the offline suite. ADR-003 named `-lite` for transcription. This measurement replaces
that choice for the cloud deployment.

## Observations (not scored)

- **Shopkeeper-spoken feedback is flaky.** The methi complaint in `hindi-sample-00` is the
  shopkeeper's own note, and the prompt describes feedback as *customer* comments. It was found in
  4 of 5 runs with the current prompts: two pre-deploy runs and deployed runs 2 and 4. It was missed in run 3. The fix would be to name shopkeeper
  stock-quality notes in the feedback rule. That change was not made in P11 because the gate was met. It is backlog.
- Mixed speech stays mixed. English words such as "pending", "payment", "stock", "damaged", and "Pepsodent" are
  written in Latin letters inside native-script lines. The transcription rules allow this.
- `dueHint` sometimes repeats words from the line, for example "pending" (run 2) or "कल दोगे". It is not scored.
- Golden fixtures: the model also lists items a customer *asked for* as demand (rice, mustard oil, sugar,
  soap). The prompt asks for this. They are extra entries, not failures.
- Processing took 9–12 s per clip on Cloud Run in run 2 (`startedAt` → `finishedAt`).

## State left in the demo shop

The judge shop `shop-c57d64faaf61` holds the **run 4** records for 2–5 Dec, all **pending approval**. Each
day's last run replaces its unreviewed records. The shop also holds the four uploaded clips. The Today view (6 Dec) is empty. The P13 demo reset (`docs/demo-runbook.md`) has to
decide whether to keep them.

---

## v4 pipeline (P18): timed native-script transcription + line labelling

Measured on 6 Dec 2026 in `build-with-gemini-516904` / `asia-south1` via `GOOGLE_CLOUD_PROJECT=build-with-gemini-516904 go test -tags=live -run TestLive_P18 -v -count=1 ./cmd/transcript-service`.

- **Architecture note (operator decision, 6 Dec 2026):** The external Google AI Studio Decisions API (`gemini-decision-1`) returned HTTP `402 payment_required` (AI Studio prepay wallet separate from GCP billing). Per the operator's decision, P18 dropped the Decisions API and uses **Vertex AI `gemini-3.5-flash-lite` in `asia-south1`** directly on masked text (`internal/mask`), keeping 100% of audio and transcript processing inside Mumbai while enforcing the `0.80` `NOT_BUSINESS` probability threshold.
- **Audio transcription:** `stt.Gemini.TranscribeTimed` (`gemini-3.5-flash`, `asia-south1`) using the P11 native-script & digit rules plus `start_sec`/`end_sec` and line IDs `L0001`….
- **Hard gate result:** **Passed twice in a row (Run 1 and Run 2, 8/8 clip-runs, 36/36 lines).** Every clip produced native Devanagari or Bengali script with digits and timestamps, and **0 lines carrying an expected record from `audio-sample/expected.md` were labelled `NOT_BUSINESS`**.

| Clip | Line | Run 1 label (`p_nb`) | Run 2 label (`p_nb`) | Masked excerpt (Run 1) |
|---|---|---|---|---|
| `hindi-sample-00.mp3` | L0001–L0005 (all 5 lines) | `BUSINESS` (`0.00`) | `BUSINESS` (`0.00`) | `[CUSTOMER_1] का 50 पैसा पेंडिंग है`, `[CUSTOMER_1] ने आज 100 रुपए का पेमेंट किया है`, `मेथी का स्टॉक…`, `पेप्सोडेंट का नया स्टॉक…`, `[CUSTOMER_1] का 100 रुपया पेंडिंग है` |
| `hindi-sample-01.mp3` | L0001 (greeting + "what do you need?") | `BUSINESS` (`0.20`) | `BUSINESS` (`0.10`) | `और [CUSTOMER_1], बताइए क्या चल रहा है? घर पे सब ठीक-ठाक? आज बोलिए क्या चाहिए?` |
| `hindi-sample-01.mp3` | L0002–L0004 (records) | `BUSINESS` (`0.00`) | `BUSINESS` (`0.00`) | `100 रुपए [CUSTOMER_1] के आज मिल गए`, `[CUSTOMER_1] के 300 रुपए बाकी हैं`, `कल का टूथपेस्ट का स्टॉक खराब आया है` |
| `bengali-sample-00.mp3` | L0001–L0005 (all 5 lines) | `BUSINESS` (`0.00`) | `BUSINESS` (`0.00`) | `[CUSTOMER_1]ের 500 টাকা বাকি`, `[CUSTOMER_1] 40 টাকা…`, `[CUSTOMER_1] 50 টাকা…`, `পাশের ফ্ল্যাটের [CUSTOMER_1] 30 টাকার টুথপেস্ট নিল`, `পেপসোডেন্টের স্টকটা শেষ হয়ে গেল আজকে` |
| `bengali-sample-01.mp3` | L0001–L0003 (records) | `BUSINESS` (`0.00`) | `BUSINESS` (`0.00`) | `[CUSTOMER_1] আজকে 500 টাকা দিয়ে গেল`, `[CUSTOMER_1] বলেছে 300 টাকা দুদিন পর দেবে`, `এবারে নুনটা ভালো আসেনি, damaged এসেছে` |
| `bengali-sample-01.mp3` | L0004 (greeting Ramesh kaka) | `NOT_SURE` (`0.85`) | `NOT_SURE` (`0.85`) | `আরে [CUSTOMER_1] তুমি কেমন আছো? বাড়িতে সব ঠিকঠাক চলছে তো?` |

Every expected business record scored `BUSINESS` (`p_nb = 0.00`) in both runs; the pure personal greeting in `bengali-sample-01` scored `NOT_SURE` (`p_nb = 0.85`) and was safely kept.
