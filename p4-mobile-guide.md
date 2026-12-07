# P4 Mobile App — Remaining Work and Rules

> **Note (7 Dec 2026):** the phase hand-off logs (`pNN-dev.md`) and the first product plan (`plan.md`) were removed from the repository. Read them in git history, for example `git show da54c17:p16-dev.md`.

**Audience:** any coding agent picking up this work with no prior context.
**Goal:** finish the Galla mobile app so that a voice recording made on the phone becomes a pending khata entry that the owner approves on the phone, and the app looks exactly like the web dashboard.
**Status on 6 Dec 2026:** most of the app is built and tested. **The app cannot record audio yet.** This file lists what is left (§4), the rules you must follow (§3), and how to prove you are done (§5, §6).

Read the whole file before you change anything.

---

## 1. What this project is (60-second context)

- **Galla / Voice Book Keeper**: a voice khata (credit ledger) assistant for small Indian shops. The shop's audio is recorded in chunks and uploaded. The backend uses Gemini to transcribe it (Hindi, Bengali) and extract khata entries (who owes how much), demand and feedback. **Every new khata entry is pending until the owner confirms it.**
- **Repository layout** (repo root = the folder holding this file):

| Folder | What it is | You may edit? |
|---|---|---|
| `mobile/` | **The mobile app** (Expo SDK 54, React Native 0.81, TypeScript, expo-router). All your work goes here. | **Yes** |
| `frontend/` | Web dashboard (React + SCSS). The visual reference. | **No** (read only) |
| `backend/` | Go API server, fake Gemini server, frozen API contract | **No** (read only) |
| `agent/`, `deploy/` | Gemini Enterprise agent, Terraform | **No** |
| `qa/p4/` | QA test plan and report for this phase | Yes (append only) |
| `docs/mobile/p4/` | Screenshots and evidence for this phase | Yes |
| `p4-mobile-dev.md` | Running dev log for this phase | Yes (append only) |
| `execution-plan.md` | Project plan | Only the P4 status line |
| `docker-compose.yml` | Local stack + test services | Only the `mobile-test` service |

- **Git branch:** `p4-mobile-app` (already exists, 13+ commits ahead of `main`). Keep working on it.

### 1.1 Documents you must read first

1. **This file.**
2. `docs/api-contract.md` **§11** (the frozen contract, short) and the JSON files in `backend/internal/contract/examples/`. These define every call the app may make.
3. `p4-mobile-dev.md` (what was done, and the open bugs).
4. `qa/p4/report.md` (bug details with file and line).
5. `mobile/README.md`.
6. The web screenshots `docs/ui-revamp/after/{dashboard,device,khata,login}-390.png`. These show how the app must look.

### 1.2 What is already done (do not redo it)

| Area | Where | State |
|---|---|---|
| Design tokens, hard shadow, fonts, icons, Bangla ornaments | `mobile/src/design/` | Done, with parity tests against `frontend/src/design/tokens.css` |
| UI components (Button, Card, Stat, Sticker, Ledger, Notice, Dialog, Toast, Waveform, …) | `mobile/src/components/ui/` | Done |
| App shell (red binding, header, date stamp, folder tabs, book page, bottom bar, More dialog, recording indicator) | `mobile/src/components/layouts/app-shell/` | Done |
| API client, GraphQL operations, token storage, errors | `mobile/src/lib/{api,operations,storage,errors,client,config}.ts` | Done |
| Chunk metadata + checksum + per-day sequence | `mobile/src/lib/chunker.ts` (`buildChunkMeta`, `checksumHex`, `ChunkSequencer`) | Done, **not used by any screen** |
| Upload queue (persist first, ack rules, backoff, 401 pause) | `mobile/src/lib/uploadQueue.ts` (`UploadQueue`, `ChunkFileStore` interface) | Done, **not used by any screen** |
| Recorder state machine + per-platform audio format table | `mobile/src/lib/recorder.ts` (`transition`, `RECORDER_OPTIONS`, `chunkFileName`, `AudioRecorder` interface) | Done, **no real implementation** |
| Test fakes | `mobile/src/testing/fakes.ts` (`FakeApiClient`, `FakeRecorder`, `MemoryStorage`, `FakeClock`, `FakeFileStore`) | Done |
| Screens: Login, Today, Review, Dues | `mobile/app/` | Done (small open bugs, §4) |
| Screen: Record | `mobile/app/(shop)/record.tsx` | **UI only: buttons change state, nothing records, chunk list hard-coded to 0** |
| Tests | 19 suites, 263 tests, `src/lib` line coverage 90.63 % (80 % enforced) | Green |

---

## 2. Commands

All builds and tests run in **Docker**. Running `npm`, `npx`, `jest` or `expo` directly on the host does not count as a pass.

```bash
# Full gate: jest + coverage (≥80 % on src/lib) + eslint + tsc
docker compose --profile test run --rm mobile-test

# One test file, quick
docker compose --profile test run --rm mobile-test npx jest <path> --coverage=false

# Web export (must succeed)
docker build --target web -t galla-mobile-web ./mobile

# Local backend stack: fake-gemini :8090, backend :8080, web dashboard :5173
docker compose up -d --build
```

Seed login: `owner@mondal.store` / `demo1234` (shop `shop-1`, time zone `Asia/Kolkata`).
The Android emulator reaches the host backend at `http://10.0.2.2:8080`.

---

## 3. Rules (strict: breaking any one means the work is not accepted)

### 3.1 Scope

- **R1.** Edit only the paths marked "Yes" in §1. Never change `backend/`, `frontend/`, `agent/`, `deploy/` or the API contract. If the backend or contract seems wrong, write it in `qa/p4/report.md` under "Questions for the owner" and carry on with the rest.
- **R2.** Do not add screens, features or dependencies beyond §4. Allowed new dependencies: none, except one small IndexedDB wrapper for the web build if you need it (W2). Write the reason in the dev log.
- **R3.** Do not import code from `../frontend`. Port it, and keep the parity tests green.
- **R4.** Do not rewrite finished modules (§1.2). Change them only to fix a listed bug or to connect them to a screen.

### 3.2 Data honesty (from contract §11.2)

- **R5.** Never show sample, demo or invented data, and never show a success message for something that failed. If a call fails, show the error (`Notice` or error `Toast`).
- **R6.** A khata `amount` of `null` is shown as **"amount unclear"** (i18n key `amount.unclear`). Never `₹0`, never blank.
- **R7.** Never write text on screen that may be false (for example "No khata entries yet today" when you do not know that).
- **R8.** If `/healthz` returns `mock: true` or `gemini` is `"fake"` or `"mock"`, the mock banner must be visible.

### 3.3 Audio and uploads (from contract §5 and §11.2 rule 6)

- **R9.** Record only in formats the backend accepts: **Android webm/Opus (`audio/webm`), iOS WAV (`audio/wav`), web webm (`audio/webm`)**. Use `RECORDER_OPTIONS` in `src/lib/recorder.ts`. Never `.m4a`/AAC/`audio/mp4`: the backend rejects it with 415.
- **R10.** **Persist first.** A finished chunk file is moved into the queue directory and its entry saved (`UploadQueue.enqueue`) **before** any upload attempt.
- **R11.** **Delete only on acknowledgement:** HTTP 201, or HTTP 200 with `duplicate: true`. Every other result keeps the file. No code path may delete a chunk file that the server has not acknowledged.
- **R12.** `chunkSeq` comes only from `ChunkSequencer.next()`. It is an integer ≥ 0, increases by one per chunk, per device, per **shop-local day**, and survives app restarts. Never hard-code it, never reset it per session, never renumber a chunk that is already queued.
- **R13.** `checksum` = lowercase hex SHA-256 of the exact bytes being uploaded (`checksumHex`).
- **R14.** Uploads run one at a time, oldest first. `409 CHUNK_CONFLICT` and permanent errors (400, 403, 413, 415) mark the chunk `failed` and keep it. `401` pauses the queue, sends the user to Login and resumes after login.

### 3.4 Design (the app must look like the web dashboard)

- **R15.** Every colour, size, spacing, radius, border width, shadow and duration comes from `mobile/src/design/tokens.ts` (`color`, `space`, `radius`, `border`, `fs`, `tap`, `motion`, `shadow`) and the helpers `hardShadow()`, `inkBox()`, `font()`. No hex/rgb literals, no numeric `fontSize`/`borderRadius`/`borderWidth`/`margin`/`padding` literals outside `src/design/`. The guard test enforces this; do not weaken it.
- **R16.** Build new UI only from the existing components in `src/components/ui/`. No UI kits, no emoji, no other icon set, no blurred shadows, no `elevation`.
- **R17.** For a new visual element, find the web equivalent in `frontend/src/` (`.tsx` + `.module.scss`) and copy its values. For the chunk list that is `frontend/src/app/routes/device.tsx` + `frontend/src/features/device/components/chunk-row.*`: a `Ledger`, margin text `#<seq>`, body `duration · size` in `font("mono", 600)` size `fs[14]` with tabular numbers, a state `Sticker` (uploaded → `ok`, uploading → `info`, failed → `danger`, queued → `neutral`, labels `device.chunk.*`).
- **R18.** All user-facing text goes through `t()` from `src/lib/i18n.tsx`. A new key is added to **en-IN, bn-IN and hi-IN** together. If the same key exists on the web (`frontend/src/lib/i18n.tsx`), use the web wording exactly.
- **R19.** Respect reduced motion (`useReducedMotion()`): no movement when it is on. The waveform moves only while recording.

### 3.5 Code quality

- **R20.** Hardware and I/O sit behind the interfaces that already exist (`AudioRecorder`, `ChunkFileStore`, `Storage`, `Clock`, `ApiClient`). Screens and hooks receive them so tests can use the fakes. Environment variables are read only in `app.config.ts` / `src/lib/config.ts`.
- **R21.** Before using an Expo API (`expo-audio`, `expo-file-system`, `expo-keep-awake`), read its type definitions in `mobile/node_modules/<package>/build/*.d.ts` for the installed version. Do not code from memory: these APIs changed between SDK versions.
- **R22.** Every new module starts with a header comment: what it is responsible for and what it must never do. Every exported function documents inputs, outputs, errors and side effects. Comments explain *why*, not *what*.
- **R23.** Every fix and feature comes with tests, named by behaviour, with no network access. Write the test first for bugs, and confirm it fails before the fix.
- **R24.** Never delete, skip or loosen an existing test to make the gate pass. Coverage on `src/lib` stays ≥ 80 %.

### 3.6 Process and honesty

- **R25.** Git: small commits on `p4-mobile-app`, one per task (W1, W2, …). **Never add a `Co-Authored-By` line.** Do not push, open a PR or merge unless the owner asks.
- **R26.** After each task, append an entry to `p4-mobile-dev.md` in the existing format: task, files, the Docker command you ran, the result, the commit hash.
- **R27.** Report only what you ran and saw. If a step cannot be done (for example no Android emulator), write **BLOCKED** with the exact reason. Never fake a screenshot, a test result or an end-to-end run.
- **R28.** Do not mark P4 "Done — QA passed" in `execution-plan.md` until every item in §6 is true.

---

## 4. Pending work (do in this order)

Each task lists what to build, the acceptance criteria, and the tests to add. Bug ids (BUG-…) refer to `qa/p4/report.md`.

### W1 — Real audio recorder (`AudioRecorder` implementation)

**Build:** `mobile/src/features/recorder/expoAudioRecorder.ts` (native, `expo-audio`) and a web implementation using `MediaRecorder`, selected by `Platform.OS`. Both implement the existing `AudioRecorder` interface (extend it if needed, for example with a method that finishes the current file and returns `{ uri, durationSec, startedAt }`).

**Acceptance:**
- Uses `RECORDER_OPTIONS[platform]` (R9); file names from `chunkFileName(seq, platform)`.
- Asks for microphone permission before the first recording. If refused: `Notice tone="error"` with key `device.micDenied`, state stays `idle`.
- Sets the audio mode so recording is allowed (iOS) and keeps the screen awake while recording (`expo-keep-awake`); releases both on stop.
- **Chunk rotation:** every `config.chunkSeconds` (already clamped 30–60) of *recorded* time, finish the current file, hand it to W3, and start a new one with no user action. Pause time does not count. **Stop** finishes the partial chunk and hands it over too.
- Errors become rejected promises with a clear message, never a crash or silent stop.

**Tests:** with a fake clock and a fake native module: rotation happens at N seconds of recording and not during pause; Stop emits the final partial chunk; permission denied leaves `idle` and shows the error; options passed match `RECORDER_OPTIONS` per platform.

### W2 — Real chunk file store (`ChunkFileStore` implementation)

**Build:** native implementation with `expo-file-system` storing files under the **document directory** in `chunks/` (not the cache directory, which the OS may clear). Web implementation backed by IndexedDB (R2).

**Acceptance:** `moveIntoQueue` moves (not copies) the recorded file and returns the new URI; `readBytes` returns the exact bytes; `remove` deletes; files survive an app restart.

**Tests:** against an in-memory fake of the file system API: move then read returns the same bytes; remove deletes; a missing file gives a clear error.

### W3 — Connect recorder → sequencer → queue on the Record screen

**Build:** a hook `mobile/src/features/recorder/useRecorderSession.ts` that owns one `UploadQueue` and one `ChunkSequencer` for the app (create them once in a provider in `app/_layout.tsx`; deps: `api`, AsyncStorage `Storage`, the W2 store, `systemClock`). For each finished chunk:

1. `seq = await sequencer.next()` (R12)
2. `bytes = await files.readBytes(uri)`
3. `meta = buildChunkMeta({ deviceId: config.deviceId, shopId: shop.id, chunkSeq: seq, startedAt, timeZone: shop.timezone, durationSec, sampleRate, codec, bytes, clientChunkId: <new UUID> })`
4. `await queue.enqueue({ tempUri: uri, fileName: chunkFileName(seq, platform), meta })` (R10)
5. start `queue.drain()` without blocking recording.

Also: `queue.load()` and `drain()` on app start, when the app returns to the foreground (`AppState`), and after login (`resume()`). `onPaused` (401) routes to Login.

**Rewrite `app/(shop)/record.tsx`** to use the hook:
- Start/Pause/Resume/Stop call the real recorder.
- **Start is disabled while the shop-open switch is off** (BUG-B3-7). Turning the switch off while recording stops recording, finishes the chunk and drains the queue (contract §5.5 rule 4).
- Status sticker uses `deriveDeviceStatus(shopOpen, recording, queue.hasPending())` (BUG-B3-7; currently hard-coded `false`).
- Chunk list: title `device.chunks` with the real count, then the `Ledger` rows from `queue.snapshot()` as in R17, plus a **Retry** button (`Button size="sm" variant="secondary"`) on failed rows calling `queue.retryFailed(id)`. `EmptyState` (icon `mic`, key `device.noChunks`) only when the queue is empty.
- Show the queue's error message (`lastError`) on failed rows.
- **Dev fixture button** (BUG-B3-4): keep it behind `__DEV__`, but send it through the same path: write the bytes `FIXTURE:hi-credit-suresh` to a temp file, then steps 1–5. No hard-coded seq or `clientChunkId`.

**Tests:** finishing a chunk enqueues it with the next seq and the right checksum before any upload is attempted; Start disabled when shop is closed; switching shop off while recording stops and drains; sticker shows Uploading while the queue has pending entries; failed row shows Retry and calls `retryFailed`; fixture button goes through the queue and two taps produce seq 0 then 1.

### W4 — Upload queue fixes

- **BUG-B2-2:** `UploadQueue.discard()` deletes a chunk without acknowledgement, which breaks R11. **Remove it** (no UI uses it) and its tests.
- **BUG-B2-3:** `drain()` retries a failing entry forever, so a caller awaiting it never finishes while the backend is down. Change it so that when an entry fails with a retryable error, `drain()` schedules the next attempt after `backoffMs(attempts)` (via `Clock`) and **returns**. Only one drain runs at a time. Foreground/login/new chunk triggers still start a drain.
- **BUG-B2-1:** a corrupt saved sequence state silently restarts at 0. On unreadable state, recover with `max(seq of today's queue entries) + 1` (0 if none) and write a warning to the console. Add a test.

**Tests:** no exported method deletes a file without an ack; with the backend down, `drain()` resolves after one failed attempt and a retry is scheduled at the backoff delay; corrupt state with queued seq 4 gives next seq 5.

### W5 — Process Now (BUG-B3-3)

In `app/(shop)/_layout.tsx` / `src/features/processing/processNow.ts`:
- While `queue.hasPending()` is true, Process Now is disabled and pressing it shows an info toast explaining that chunks are still uploading (add the key in en/bn/hi).
- The toast tone follows the job state: `DONE` → success, `FAILED` → error with the job message, anything else → info. Never a success toast for `FAILED` (R5).
- On `DONE`, invalidate the `dashboard`, `review` and `dues` queries (already done; keep it).

**Tests:** disabled with pending chunks; FAILED shows an error toast; DONE shows success and invalidates the three queries.

### W6 — Today screen: the "Today's khata" card (R7)

The card always says "No khata entries yet today". That can be false: no contract call for mobile returns today's entries, so the app cannot know.
- **Do not change the contract** (R1). Replace that sentence with figures the app does have from the `12-dashboard` call: credit given today (`totalKhataGivenToday`, formatted with `formatINR`) and the number waiting for review (`needsReviewCount`), with a link to the Review tab when that count is > 0. Show "No khata entries yet today" **only** when both are 0.
- Make the "Open khata book" link use `color.text` (it is credit red now; the web uses the text colour).
- Add to "Questions for the owner" in `qa/p4/report.md`: "Should `khataLedger` be made available to mobile so Today can list entries like the web?"

**Tests:** the empty sentence is shown only when both figures are 0; otherwise the figures and the Review link are shown.

### W7 — Remaining small bugs

| Bug | Fix |
|---|---|
| BUG-B1-1 | `font("indic", 600)` must pick the nearest loaded weight (700), as its comment says. |
| BUG-B1-3 | If fonts fail to load, hide the splash and render the app with fallback fonts. Never a permanent blank screen. Log the error. |
| BUG-B3-5 | The dismiss confirmation dialog shows "amount unclear" for a `null` amount (R6). |
| BUG-B3-6 | `KhataLine`: a quantity of `0` is still shown; a non-numeric confidence shows the "Needs Review" sticker (treat it as 0). |
| BUG-B3-8 | Login: a failed login shows the error on the field (Field `error`) as well as the Notice; the logged-in shop (`id`, `name`, `timezone`, `preferredLanguage`) is saved and restored after an app restart, so the user stays logged in while the token is valid. |
| §5.3 of the design | Re-check `/healthz` when the app returns to the foreground (invalidate the `healthz` query on `AppState` → `active`). |

Each fix gets a test that failed before it (R23).

### W8 — Visual check and end-to-end proof

This is the evidence for §6. Do it last.

**A. Screenshots (can be done without Android):**
1. `docker compose up -d --build`, then serve the web export (`galla-mobile-web` image) in Docker.
2. Use Playwright with Chromium in Docker at **390 × 844**. Log in with the seed account. Capture: Login, Today, Record (idle), Record (recording), Record (with chunk rows), Review, Dues, the More dialog, a toast, and Review with the browser zoom/text at 200 %.
3. Save as `docs/mobile/p4/web-<screen>-390.png`.
4. Compare each with `docs/ui-revamp/after/<screen>-390.png`. Check: red binding; header layout; date stamp rotated; current folder tab merging into the page; page top-left corner square; shadows solid and offset with no blur; KPI tile colours; ledger double red margin line; fonts (Bricolage Grotesque for text, IBM Plex Mono for money and numbers, Tiro Bangla for the Bangla ornaments); active bottom bar item yellow. Write every difference in `qa/p4/report.md` and fix it, or explain why it is a platform limit.

**B. End-to-end:**
1. **Web build (no Android needed):** in Playwright, start Chromium with `--use-fake-ui-for-media-stream --use-fake-device-for-media-stream`, record one chunk, then use the dev fixture button. Expected: chunks show "Stored"; Process Now gives DONE; the Ramesh/Suresh entry appears in **Review** on the mobile app **and** as Needs Review on the web dashboard (`http://localhost:5173`); Confirm removes it from Review and it appears in **Dues** on both. Save screenshots of each step to `docs/mobile/p4/e2e-*.png`.
2. **Android emulator:** same flow with the host microphone, screenshots to `docs/mobile/p4/android-*.png`. If there is no Android SDK or emulator on the machine (`ANDROID_HOME` unset), write **BLOCKED: no Android SDK** in the report (R27) and stop this step. Do not install system software without the owner's approval.

---

## 5. How to work each task

1. Read the files you will touch, and the bug entry in `qa/p4/report.md`.
2. For a bug: write the failing test and run it in Docker; confirm it fails.
3. Implement, following §3.
4. Run the full gate: `docker compose --profile test run --rm mobile-test`. It must exit 0.
5. After W3 and W8, also run the web export build.
6. Commit (R25), append to `p4-mobile-dev.md` (R26).
7. Add the QA cases for the task to `qa/p4/test-plan.md` (expected default behaviour + negative cases), run them, and record pass/fail in `qa/p4/report.md`. Mark the bug **RESOLVED** with the commit hash.

If you find a new bug, add it to `qa/p4/report.md` as `BUG-B5-<n>` with priority (P1 data loss or wrong money, P2 wrong behaviour, P3 minor), file, line and how to reproduce it. P1 and P2 bugs must be fixed before §6.

---

## 6. Definition of done

All must be true. Copy this list into the final dev log entry with ✅ or ❌ and evidence for each.

- [ ] W1–W7 committed; their QA cases pass.
- [ ] No open P1 or P2 bugs in `qa/p4/report.md`.
- [ ] `docker compose --profile test run --rm mobile-test` exits 0 (tests, coverage ≥ 80 % on `src/lib`, eslint, tsc).
- [ ] `docker build --target web -t galla-mobile-web ./mobile` succeeds.
- [ ] The guard and parity tests are unchanged or stricter (R15, R24).
- [ ] W8-A screenshots are saved and compared; every difference is fixed or explained.
- [ ] W8-B1 web end-to-end passes, with screenshots.
- [ ] W8-B2 Android end-to-end passes, with screenshots, **or** is reported BLOCKED with the reason.
- [ ] `mobile/README.md` updated: how recording and the upload queue work, permissions, known limits (no background recording).
- [ ] No `Co-Authored-By` in any commit on the branch (`git log main..HEAD`).
- [ ] `execution-plan.md` P4 line: "✅ Done — QA passed" only if every item above is ✅ and the Android run passed; otherwise keep "✅ Done (QA pending)" and name what is missing.

---

## 7. Design reference (short)

Use this when building or checking UI. The full values are in `mobile/src/design/tokens.ts`, copied exactly from `frontend/src/design/tokens.css`.

| Element | Look |
|---|---|
| Background ("binding") | `color.binding` red `#c8102e`, white text |
| Page ("book") | `color.surface`, ink border 2.5, radius `0 16 16 16`, shadow md |
| Ink border | `border.w` (2.5) in `color.border` (`#121212`); thin = `border.thin` (1.5) |
| Hard shadow | `hardShadow('sm'|'md'|'lg')`: 3 / 4 / 8 px offset down-right, no blur |
| Primary action | `color.highlight` yellow `#ffc928`, ink border, shadow md, radius md, min height 52 |
| Money given / recovered | `color.credit` red / `color.payment` green, IBM Plex Mono 600, tabular numbers |
| Needs review | `color.review` yellow sticker; section background `color.reviewBg` |
| Text fonts | Bricolage Grotesque (Latin), Hind Siliguri (Bengali), Noto Sans Devanagari (Hindi); `font(role, weight)` picks the family |
| Ornaments | Bangla words from `src/design/decorative.ts` in Tiro Bangla, hidden from screen readers |
| Spacing | `space[1..8]` = 4, 8, 12, 16, 20, 24, 32 |
| Press feedback | moves 3 px down-right, shadow shrinks to 1 px, 100 ms |

When unsure how something should look, open the web source file and the 390 px screenshot of the same screen and match them.
