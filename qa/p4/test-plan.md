# P4 QA Test Plan — Batch B1 (Scaffold + design system)

> **Note (7 Dec 2026):** the phase hand-off logs (`pNN-dev.md`) and the first product plan (`plan.md`) were removed from the repository. Read them in git history, for example `git show da54c17:p16-dev.md`.

Scope: guide §1 (stack), §2 (folder layout), §3 (design system), §9.1 (Docker skeleton).
Gate: execution-plan §2.4. Product code is not fixed by QA; defects are logged in
[report.md](report.md) and `p4-mobile-dev.md` as `BUG-B1-n`.
Executable tests: `mobile/src/design/qa-b1.test.ts`, `mobile/src/lib/config.test.ts`
(run in Docker via `docker compose --profile test run --rm mobile-test`).

## Default behaviour

| ID | Case | Expected result |
|---|---|---|
| B1-D1 | Token values vs web | Every semantic colour, space, radius, border, fs, tap, ledgerMargin, motion and shadow value in `tokens.ts` equals `frontend/src/design/tokens.css` (rem × 16, s → ms, 3-digit hex normalised). |
| B1-D2 | Hard shadow | `hardShadow(sm/md/lg)` = `"<3/4/8>px <n>px 0px 0px #121212"` (0 blur, ink colour); `inkBox()` = 2.5 border + md radius + md shadow. |
| B1-D3 | Fonts | `font()` returns registered families for loaded weights (body 500–800, mono 600, bangla 400, indic 400/700 by script); `FONT_MAP` keys = `FONT_FAMILIES`. |
| B1-D4 | Script detection | `scriptOf` = bengali for U+0980–09FF, devanagari for U+0900–097F, else latin. |
| B1-D5 | Decorative + icons | `DECORATIVE` equals the web file (5 keys, verbatim Bangla); `PATHS` equals the web icon set (20 names, path-for-path). |
| B1-D6 | Routes + config | Placeholder routes exist for `_layout`, `login`, `(shop)/index|record|review|dues`; `config` falls back to `10.0.2.2:8080` / `shop-1` / `mobile-1` / `30` when `extra` is absent. |
| B1-D7 | Docker gate | `docker compose --profile test run --rm mobile-test`: jest + eslint + `tsc --noEmit` exit 0. |

## Negative / limit / honesty cases

| ID | Case | Expected result |
|---|---|---|
| B1-N1 | Invalid input: `scriptOf("")`, digits, `₹`, mixed/astral text | Never throws; empty/digits/`₹` → `latin`; first Indic block in the string wins. |
| B1-N2 | Limit: script block boundaries U+0900, U+097F, U+0980, U+09FF, and one code point outside each | Boundary code points classify to their block; neighbours outside → `latin`. |
| B1-N3 | Invalid input: unsupported `font()` weights (e.g. indic 600, body 400) | Snaps to the nearest loaded weight (per `fonts.ts` contract); never returns an unregistered family or a `fontWeight`-only style. |
| B1-N4 | Failure: `EXPO_PUBLIC_CHUNK_SECONDS` = `abc` / empty / `0` / `999` in `app.config.ts` | Never `NaN` or out of the 30–60 s range by the time the chunker consumes it (clamp port, guide §7.3); in B1 the value is unused, so this is a deferred-input check. |
| B1-N5 | Contract: raw literals | No hex/`rgb(`, numeric `fontSize`/`borderRadius`/`borderWidth`/`margin*`/`padding*` literals under `mobile/app` or `mobile/src` outside `src/design` (guide §9.3 guard 2); no `elevation`/blurred shadow; no `.m4a`. |
| B1-N6 | Contract honesty | No `₹0`-for-null, sample/demo data, chunk delete without ack, or non-mobile operation in B1 code (none of these features exist yet — verified by scan, re-checked every batch). |
| B1-N7 | Failure: font load error in root `_layout` | Fonts failing to load must not leave a permanent blank screen with no visible error (honesty rule); splash holds only while loading. |
| B1-N8 | Limits: `color`/`space`/etc. completeness | All 24 semantic colours and every scale key from guide §3.1 are present (no silently missing token). |
| B1-N9 | Security/config | `EXPO_PUBLIC_*` is read in exactly one place (`app.config.ts`); no `process.env` under `mobile/src` or `mobile/app`. |

Deferred to later batches (not B1 failures): §9.3 i18n/contract guards, `src/lib`
coverage ≥ 80 % across the full data layer, emulator E2E/screenshots (§10),
remaining UI components and screen logic.

---

# P4 QA Test Plan — Batch B2 (Data layer `src/lib`, guide §6 + §7)

Scope: guide §6 (i18n/money/dates), §7.1 api, §7.2 codecs, §7.3 chunker,
§7.4 uploadQueue, §7.5 recorder, §9.2 lib rows, §9.3.5 contract guard,
§9.4 coverage ≥ 80 % on `src/lib`. Gate: execution-plan §2.4.
Executable tests: dev's 9 lib suites plus QA-added
`mobile/src/lib/qa-b2.test.ts` (Docker: `docker compose --profile test run --rm mobile-test`).

## Default behaviour

| ID | Case | Expected result |
|---|---|---|
| B2-D1 | Checksum | `checksumHex(FIXTURE:hi-credit-suresh)` = hard-coded backend hex `0e35ff…b9ef`; empty bytes = SHA-256 empty vector `e3b0c4…b855`. |
| B2-D2 | ChunkSequencer | `next()` = 0,1,2… per device per shop-day, persisted before return; new instance over same storage continues (no per-session reset); `peek()` never consumes. |
| B2-D3 | Chunk meta | `buildChunkMeta` = `isoWithOffset` shop-zone `startedAt`, rounded `durationSec`, checksum of exact bytes. |
| B2-D4 | ApiClient auth | `Authorization: Bearer` on `gql`/`uploadChunk` only; absent on `healthz`/`login`; login stores token. |
| B2-D5 | Upload ack | Only 201 or 200 `duplicate:true` is `ok`; queue deletes file+entry only then; sequential oldest-first. |
| B2-D6 | Recorder | Legal walk idle→recording⇄paused→stopped→idle; android/web webm/opus 48 kHz, iOS wav PCM 16 kHz, mono; names `chunk-<seq>.webm/.wav`. |
| B2-D7 | Money/dates/i18n | `formatAmount(null)` = "amount unclear"; real 0 = `₹0`; Indian grouping `₹1,20,000`; shop-zone dates; en/bn/hi key sets identical (240 each incl. 4 new mobile keys). |
| B2-D8 | Contract guard | Every `OPS` string verbatim-matches a contract example whose `consumers` include `mobile` (02,04,05,07,08,12,13); no web-only op (06,09,10,11). |

## Negative / limit / honesty cases

| ID | Case | Expected result |
|---|---|---|
| B2-N1 | Invalid seq state: corrupt JSON, non-integer/negative `next` in storage | Sequencer never throws; falls back to seq 0 for the day (risk logged: same-day reuse → server `CHUNK_CONFLICT`, chunk kept failed, no silent renumber). |
| B2-N2 | Limits: `clampChunkSec` 29/30/60/61/`NaN`/`Infinity`; `normalizeChunkDurationSec` ≤0/`NaN`; `splitIntoChunks` 0/negative/`NaN` | 30/30/60/60/45/45; duration → 0; split → `[]`; final partial chunk kept. |
| B2-N3 | Failure: upload 5xx/429/network, non-ack 200 | Never `ok`, never deleted; queue backs off 1 s→30 s + jitter on injected clock, retries; 429 is retryable. |
| B2-N4 | Failure: 409 `CHECKSUM_MISMATCH` ×2, 409 `CHUNK_CONFLICT`, 400/403/413/415 | Resend same bytes+seq once then `failed`; conflict `failed` no renumber, file kept; permanent set `failed` in 1 attempt, file kept. |
| B2-N5 | Auth failure: `UNAUTHENTICATED` (GraphQL + upload 401) | Token cleared, callback fired, queue entry kept `queued` and paused; `resume()` after login drains; queue itself is never cleared. |
| B2-N6 | Invalid input: `formatAmount(NaN/Infinity/undefined)`, `formatINR(null)`, invalid timestamps, unknown i18n key/lang | "amount unclear" / `—` (never `₹0` for unknown); `shopTime`/`shopDayMonth` → `""`, `isoDateIn` → `null`; unknown key → en fallback then the key itself; no throw. |
| B2-N7 | Recorder limits: every illegal state×event pair (exhaustive 25-pair matrix) | Same state returned, never throws; no platform yields `.m4a`/AAC or a codec outside backend's allowed list. |
| B2-N8 | Contract scan: raw literals outside `src/design`, `₹0`-for-null, chunk delete without ack, non-mobile ops, `.m4a` | No hits in B2 lib (scan + executable guards); `discard()` delete-without-ack surface is characterised and logged, not silently accepted. |
| B2-N9 | Queue edges: `retryFailed` unknown/non-failed id, `drain` while paused, `hasPending` | Unknown/non-failed = no-op; paused drain makes no upload call; `hasPending` true only for queued/uploading. |
| B2-N10 | Coverage/process | `src/lib` lines ≥ 80 %; jest+eslint+`tsc` exit 0 in Docker; B2 commits carry no `Co-Authored-By`; only `mobile/` (+ dev log) touched. |

Deferred (not B2 failures): expo-file-system `ChunkFileStore` and expo-audio
`AudioRecorder` device implementations (interfaces + fakes only — Record
feature batch), screen-level §9.2 review/UI rows, emulator E2E (§10).

---

# P4 QA Test Plan — Batch B3 (UI components + app shell + screens, guide §4, §5, §8)

Scope: §4 components, §5 AppShell/FolderTabs/BottomNav/DateStamp, §8.1 Login,
§8.2 Today, §8.3 Record, §8.4 Review, §8.5 Dues, §9.2 UI/review rows, §5.3
banners. Gate: execution-plan §2.4. Executable tests: dev's
`mobile/src/components/ui/b3.test.tsx` (9) plus QA-added
`mobile/src/components/ui/qa-b3.test.tsx` (Docker:
`docker compose --profile test run --rm mobile-test`).

## Default behaviour

| ID | Case | Expected result |
|---|---|---|
| B3-D1 | KhataLine amount | CREDIT `₹450` (no sign), PAYMENT `+₹500`, real `0` → `₹0`; name from object or string customer shape. |
| B3-D2 | ConfidenceSticker | `{pct}% sure`; ` • Needs Review` only below 0.6; band high ≥ 0.8. |
| B3-D3 | Mock banner | Shown only for `mock:true` or `gemini:"fake"|"mock"` (§5.3); hidden for `google`/live. |
| B3-D4 | FAILED job | `FAILED` → "Report delayed — retry" + Retry; Retry runs Process Now (`triggerProcessing(shopId, today)`, §8.2). |
| B3-D5 | Stat | Value `numberOfLines=1`, `adjustsFontSizeToFit`, floor 13 px (`minimumFontScale` 13/24). |
| B3-D6 | Review actions | Confirm → `confirmExtraction(id, KHATA)`; Dismiss asks first (dialog), then `dismissExtraction(id, KHATA)`; success invalidates review/dashboard/dues. |
| B3-D7 | Process Now | Header button → `OPS.trigger {shopId, shop-local date}`; DONE invalidates dashboard/review/dues; busy spinner while running. |
| B3-D8 | Dues | `customerDues` cards as returned (no local recompute); `totalDue 0` → "settled" in payment green; pull-to-refresh. |
| B3-D9 | Shell | Red binding, DateStamp in shop tz, folder tabs + bottom bar (active haldi), recording dot + elapsed in header while recording; More dialog with Language + Logout. |

## Negative / limit / honesty cases

| ID | Case | Expected result |
|---|---|---|
| B3-N1 | Invalid amount: `null`, `undefined`, `NaN`, `Infinity` on a khata row | "amount unclear" in every case; never `₹0`, never blank, never a raw number. |
| B3-N2 | Confidence limits: `0.59/0.60`, `0.79/0.80`, `>1`, `<0`, `NaN` | Review suffix only `< 0.6`; percent clamped 0–100; `NaN` must not present as a confident score. |
| B3-N3 | Health values: `gemini "google"|""|"Fake"`, `mock:false`, null health | No banner (contract values are the exact lowercase `fake`/`mock` or `mock:true`). |
| B3-N4 | Job states: `RUNNING/PENDING/DONE/null/""`, lowercase `failed` | No retry notice for any non-`FAILED` state. |
| B3-N5 | Failure: confirm/dismiss/trigger mutation rejects | Error propagates; review row stays; error toast with server message; never a success toast. Today load failure → warning Notice, no demo rows. |
| B3-N6 | Limits: very long Stat figure, long customer name/excerpt, qty `0`/`null` items | Stat stays one line ≥13 px; excerpt never truncated; items render without inventing a quantity. |
| B3-N7 | Contract scan | No raw hex/`rgb(` outside `src/design`; ops used in screens ⊆ `OPS` (all `consumers∋mobile`); no `.m4a`; no chunk delete in B3 UI (Record has no queue wiring yet); no `Co-Authored-By` in `84097db`. |
| B3-N8 | Login limits | Empty email/password → visible error, no API call; success stores token+shop and applies `preferredLanguage` only when the user has not already chosen a language (§8.1/§6). |
| B3-N9 | Record limits | Start/Pause/Resume/Stop follow the pure state machine; status sticker matches `deriveDeviceStatus` (closed shop → Idle); `__DEV__` fixture button only in dev builds. |
| B3-N10 | Process | Docker gate exit 0; `src/lib` lines ≥ 80 %; B3 commit touches only `mobile/` + `p4-mobile-dev.md`. |

Deferred (not B3 failures): §10 screenshots/emulator E2E (no Android SDK),
real `expo-audio` capture + queue wiring on Record (dev-logged), Today's
khata entry rows (dashboard contract returns no entry list — text-only is
the honest rendering, no fabricated rows).

---

# P4 QA Test Plan — Batch B4 (parity guards + release gate, guide §9.1/§9.3/§9.4/§10/§11)

| ID | Case | Expected result |
|---|---|---|
| B4-D1 | Token parity (§9.3.1) | Every primitive hex + space/radius/border/fs/motion equals tokens.css |
| B4-D2 | No raw values (§9.3.2) | No hex/rgb/numeric style literals outside src/design (qa-b1 guard) |
| B4-D3 | i18n parity (§9.3.3) | Every shared en/bn/hi key identical to web i18n.tsx |
| B4-D4 | Decorative parity (§9.3.4) | DECORATIVE equals web decorative.ts file-verbatim |
| B4-D5 | Contract guard (§9.3.5) | Every OPS string matches a mobile-consumer contract example |
| B4-D6 | Coverage gate (§9.4) | jest enforces >=80% lines on src/lib; reported number in report |
| B4-D7 | Web build (§11) | `npx expo export -p web` succeeds in Docker web target |
| B4-N1 | Missing parity source | Guard fails (never silently skips) |
| B4-N2 | §10 screenshots/E2E without emulator | Recorded BLOCKED honestly; no fake screenshots |

### B4 QA-added cases (QA review of dev B4, guide §2.4 step 1)

Executable: `mobile/src/design/qa-b4.test.ts` (Docker gate).

| ID | Case | Expected result |
|---|---|---|
| B4-Q1 | Scale parity §9.3.1: `--space-*`, `--radius-*`, `--border-w*`, `--fs-*` (rem×16), `--motion-*` (s→ms) vs `tokens.ts` | All equal; dev `parity.test.ts` covers only 18 hexes, so QA adds the scale half |
| B4-Q2 | Negative: jest threshold reverted to 0 | QA test fails (`lines` must be exactly 80, `collectCoverageFrom` covers `src/lib`) |
| B4-Q3 | Negative: parity source missing/skipped (B4-N1) | Guard throws via `readFileSync`; QA asserts no `.skip`/`existsSync`/`xit` in `parity.test.ts` |
| B4-Q4 | Limit: `expo-asset` pin (BUG-B4-1) | Stays `12.x` with `expo ~54.x`; a 58.x pull breaks `expo export` again |
| B4-Q5 | Honesty: §10 screenshots | No `.png/.jpg/.webp` in `docs/mobile/p4/`; README says BLOCKED, never a substituted web screenshot |
| B4-Q6 | Contract review: raw literals / ₹0-for-null / chunk delete / non-mobile op / `.m4a` / `Co-Authored-By` in `11e011c` | No hit outside comments/tests; commit body has no trailer; only `mobile/`+docs+qa+execution-plan P4 line touched |

---
# P4 QA Test Plan — Wave-1 (W1, W2, W4, W56, W7)

Gate: `docker compose --profile test run --rm mobile-test` (full) + targeted below.

## W1 Recorder
| ID | Case | Expected |
|---|---|---|
| W1-D1 | Rotation at chunkSeconds recorded time excl. pause; Stop partial | chunk emitted, names from chunkFileName, RECORDER_OPTIONS, never m4a |
| W1-D2 | Web MediaRecorder same | webm/opus, tracks stopped, blob retrievable |
| W1-N1 | Mic denied | rejects device.micDenied, stays idle, no keep-awake/native start |
## W2 ChunkFileStore
| W2-D1 | moveIntoQueue→readBytes exact bytes, restart survives | permanent doc chunks/ URI (native) / IndexedDB URI (web) |
| W2-N1 | missing file, separator/empty name, remove missing | clear error / rejected / no-op, nothing queued |
## W4 Queue/chunker fixes
| W4-D1 | retryable drain bounded; concurrent drain single attempt; no discard | 1 attempt, backoff sleep, returns; file kept without ack |
| W4-D2 | corrupt seq with queued [1,4,2] | next 5 + console.warn; valid state ignores provider |
| W4-N1 | backend down, 429 | drain resolves after 1 attempt, 2nd drain acks+deletes |
## W56 ProcessNow + Today (W5+W6)
| W56-D1 | DONE success+invalidate dashboard/review/dues; credit+Review link when >0 | success toast only DONE |
| W56-N1 | pending queue, FAILED, mutation reject | info/error toast, no mutation/success; empty sentence only both 0 |
## W7 Small bugs
| W7-D1 | indic 600→700, qty0 shown, null amount unclear, login field error+shop persist, font-fail renders, healthz foreground | as guide W7 |
| W7-N1 | NaN/non-numeric confidence, no-token restore, fonts loading | 0%+NeedsReview, no restore, renders nothing while loading |

---

# P4 QA Test Plan — W3 (recorder → sequencer → queue)

Gate: `docker compose --profile test run --rm mobile-test` (full) + targeted below.

## W3 Recorder session + Record screen
| ID | Case | Expected |
|---|---|---|
| W3-D1 | Finished chunk: seq from sequencer, checksum of exact bytes, persisted before any upload (gated upload still in flight) | entry in storage first, seq 0, checksum = checksumHex(bytes), then one upload with same seq/checksum; ack clears it |
| W3-D2 | Second finished chunk | seq 1 (monotonic, R12) |
| W3-D3 | Shop switch off while recording with a queued chunk | recorder stop called, chunk finished, queue drains (2nd upload attempt acks, queue empty) |
| W3-D4 | Pending chunk (backend 500) | hasPending true → sticker Uploading; entry stays queued, file kept |
| W3-D5 | Permanently failed chunk (415) + Retry on the row | row shows lastError + Retry; Retry requeues and uploads again, ack clears the row |
| W3-D6 | Fixture button x2 through the same queue path | uploads seq 0 then 1, FIXTURE:hi-credit-suresh checksum, distinct generated clientChunkIds (never fixture-dev-1) |
| W3-N1 | Start while shop switch off (screen and session) | Start disabled, recorder never started, state stays idle |
| W3-N2 | 401 during drain | queue pauses, onPaused fires (→ Login), chunk kept; resume after login uploads it |
| W3-N3 | App restart with a persisted queued chunk | bootstrap load() restores it and drains it (seq preserved) |
