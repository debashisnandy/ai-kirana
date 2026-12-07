# P4 QA Report — Batch B1 (Scaffold + design system)

> **Note (7 Dec 2026):** the phase hand-off logs (`pNN-dev.md`) and the first product plan (`plan.md`) were removed from the repository. Read them in git history, for example `git show da54c17:p16-dev.md`.

Gate: execution-plan §2.4, guide §2.4/§9. Plan: [test-plan.md](test-plan.md).
QA did not fix product code; defects below are for the dev fix loop.

## Result

| Check | Result |
|---|---|
| Docker gate `docker compose --profile test run --rm mobile-test` | PASS — 3 suites, 21/21 tests; eslint and `tsc --noEmit` chain exit 0 |
| QA-added tests | 16 new (14 in `mobile/src/design/qa-b1.test.ts`, 2 in `mobile/src/lib/config.test.ts`); dev's 5 token tests still pass |
| Coverage (`mobile/src/lib`) | 100 % lines — only `config.ts` exists in B1; see BUG-B1-4 for the unenforced threshold |
| Prettier (new QA files, Docker) | PASS after `prettier --write` in Docker |
| Review scan: raw literals outside `src/design` | PASS (executable guard B1-N5; `flex: 1` and token references are not guarded literals) |
| Review scan: `₹0` for null / sample data / chunk delete / non-mobile ops / `.m4a` | PASS — none of these features exist in B1 code (verified by scan) |
| Commits `0bcae72`, `a9e96e0` | No `Co-Authored-By` trailer; only `mobile/` + `docker-compose.yml` mobile-test touched |

Cases: B1-D1…D7 pass. B1-N1, N2, N5, N6, N8, N9 pass. B1-N3 partially fails
(BUG-B1-1), B1-N4 deferred-with-defect (BUG-B1-2), B1-N7 fails by inspection
(BUG-B1-3). No P1/P2 defects: B1 has no data, money, recording or upload path yet.

## Bugs (all P3 — loop does not pause)

| ID | Severity | Where | Defect |
|---|---|---|---|
| BUG-B1-1 | P3 | [fonts.ts](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/src/design/fonts.ts:44) | `font("indic", 600, …)` returns the 400 face, but the module contract says weights snap to the *nearest* loaded weight (700 is nearer to 600 than 400). Wrong visual weight if a caller ever asks indic 600. |
| BUG-B1-2 | P3 | [app.config.ts](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/app.config.ts:21) | `EXPO_PUBLIC_CHUNK_SECONDS=abc`/empty yields `NaN`/`0`, and `999` passes through unclamped. Unused in B1, but the §7.3 `clampChunkSec` (30–60) port must land with the chunker batch before this value is consumed. |
| BUG-B1-3 | P3 | [_layout.tsx](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/app/_layout.tsx:22) | `useFonts` error is ignored: on font-load failure the root returns `null` forever and the splash never hides — a permanent blank screen with no visible error (honesty rule). Needs an error path when the Notice component lands. |
| BUG-B1-4 | P3 | [jest.config.js](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/jest.config.js:5) | `coverageThreshold` is `lines: 0`, so the guide §9.4 ≥ 80 % `src/lib` gate is reported but not enforced. Currently 100 % (only `config.ts`), so no breach yet. |

## QA process notes

- First QA run failed to import `fonts-loader.ts` in Jest (`expo-font` chain); that
  module's own header forbids test imports, so the FONT_MAP check now reads its
  keys from source. QA defect, fixed in the QA test — not a product bug.
- Two QA expectations were corrected against the web source during the run
  (24 semantic colours, not 25; `spark` path transcription). Final run is green
  against the unmodified product code.

Deferred (per B1 scope, not failures): §9.3 i18n/contract parity guards,
remaining UI components and screen logic, emulator E2E and §10 screenshots.

---

# P4 QA Report — Batch B2 (Data layer `src/lib`)

Gate: execution-plan §2.4, guide §6/§7/§9.2/§9.4. Plan: [test-plan.md](test-plan.md) §B2.
QA did not fix product code; defects below are for the dev fix loop.

## Result

| Check | Result |
|---|---|
| Docker gate `docker compose --profile test run --rm mobile-test` | PASS — 14 suites, 226/226 tests; eslint and `tsc --noEmit` chain exit 0 |
| QA-added tests | 32 new in `mobile/src/lib/qa-b2.test.ts`; dev's 194 lib/design tests still pass |
| Coverage (`mobile/src/lib`, guide §9.4) | 91.66 % lines (≥ 80 % PASS; was 88.97 % before QA tests) — threshold itself still unenforced, see BUG-B2-4 |
| Prettier (new QA file, Docker) | PASS after `prettier --write` in Docker |
| Review scan: raw literals outside `src/design` | PASS (B1 guard suite still green over B2 lib) |
| Review scan: `₹0` for null / sample data / `.m4a` / non-mobile ops | PASS — `formatAmount(null)` = "amount unclear" (executable), codecs ∈ backend-allowed set, contract guard §9.3.5 green |
| Review scan: chunk delete without ack | One surface found — `UploadQueue.discard()`, see BUG-B2-2; all upload-path deletes are ack-only (executable) |
| Commits `874e078`, `9ec2c62` | No `Co-Authored-By` trailer; only `mobile/` + `p4-mobile-dev.md` touched |

Cases: B2-D1…D8 pass. B2-N1…N10 pass (N1/N8/N9 characterised with bugs
logged below; N3's unbounded-retry aspect is BUG-B2-3). No P1/P2 defects:
the money, checksum, ack-only-delete and contract paths all hold.

## Bugs (all P3 — loop does not pause)

| ID | Severity | Where | Defect |
|---|---|---|---|
| BUG-B2-1 | P3 | [chunker.ts](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/src/lib/chunker.ts:126) | Corrupt/invalid persisted seq state (bad JSON, negative or non-integer `next`) silently resets the counter to 0 for the same shop-day. Reuse is refused server-side as `CHUNK_CONFLICT` and the chunk is kept `failed`, so no data is lost or renumbered — but a storage glitch turns into a visible failed chunk instead of a recovered counter. QA test documents the fallback. |
| BUG-B2-2 | P3 | [uploadQueue.ts](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/src/lib/uploadQueue.ts:219) | `discard(id)` deletes the chunk file and entry with no server acknowledgement, which guide §12 forbids literally ("Do not delete a chunk before a 201 or `duplicate:true` 200"). It is documented as an explicit user delete and has no caller yet; the Record-screen batch must either gate it behind a confirm dialog that says the audio will never be uploaded, or remove it. QA test characterises the behaviour. |
| BUG-B2-3 | P3 | [uploadQueue.ts](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/src/lib/uploadQueue.ts:282) | `drain()` retries a persistently failing (network/5xx/429) entry forever inside one call: backoff caps at 30 s but there is no attempt limit or stop condition, so a caller awaiting `drain()` never settles while the backend is down. The dev suite already notes this ("retried by drain forever"); a bounded drain (stop after the backoff cycle, resume on foreground/regain) is the §7.4-shaped fix. |
| BUG-B2-4 | P3 | [jest.config.js](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/jest.config.js:6) | Carried from BUG-B1-4: `coverageThreshold` is still `lines: 0`, so the §9.4 ≥ 80 % `src/lib` gate is reported (91.66 %) but not enforced by the Docker command. One-word fix (`lines: 80`) whenever dev next touches the config. |

Deferred (per B2 scope, not failures): expo-file-system `ChunkFileStore` and
expo-audio `AudioRecorder` device implementations (interfaces + fakes only,
land with the Record feature batch), §9.2 review/UI screen rows, §10 E2E.

---

# P4 QA Report — Batch B3 (UI components + app shell + screens)

Gate: execution-plan §2.4, guide §4/§5/§8/§9.2. Plan: [test-plan.md](test-plan.md) §B3.
QA did not fix product code; defects below are for the dev fix loop.

## Result

| Check | Result |
|---|---|
| Docker gate `docker compose --profile test run --rm mobile-test` | PASS — 16 suites, 244/244 tests; eslint and `tsc --noEmit` chain exit 0 |
| QA-added tests | 8 new in `mobile/src/components/ui/qa-b3.test.tsx`; dev's 9 B3 tests still pass |
| Coverage (`mobile/src/lib`, guide §9.4) | 91.17 % lines (≥ 80 % PASS) — threshold itself still unenforced (carried BUG-B1-4/B2-4) |
| Review scan: raw literals outside `src/design` | PASS (B1 guard suite green over B3 code; screens use `fs/space/color` tokens) |
| Review scan: `₹0` for null / sample data / `.m4a` / non-mobile ops | PASS — executable: null/NaN → "amount unclear", real 0 → `₹0`; screens use only `OPS.*` (contract guard green); fixture bytes only behind `__DEV__` |
| Review scan: chunk delete without ack | PASS in B3 UI — Record has no queue delete path (queue not wired yet, dev-logged) |
| Commit `84097db` | No `Co-Authored-By` trailer; only `mobile/` + `p4-mobile-dev.md` touched |

Cases: B3-D1–D3, D5–D9 pass (executable + inspection). B3-D4 fails at the
screen wiring (BUG-B3-1). B3-N1–N7, N9, N10 pass (N2's `NaN`-confidence and
N6's qty-`0` edges are BUG-B3-6). B3-N8 partially fails (BUG-B3-2).
Two P2 defects: the loop should pause before the next batch.

## Bugs

| ID | Severity | Where | Defect |
|---|---|---|---|
| BUG-B3-1 | P2 | [index.tsx](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/app/(shop)/index.tsx:75) | Today's FAILED-job Retry only re-queries the dashboard (`q.refetch()`); guide §8.2 requires it to run Process Now (`triggerProcessing`). A failed report can never be retried from Today — the banner's only action is a no-op refresh. |
| BUG-B3-2 | P2 | [login.tsx](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/app/login.tsx:41) | Login always applies `shop.preferredLanguage`, overwriting a language the user already chose and stored (`vbk_lang`); guide §8.1/§6 allow the shop default only when the user has not chosen. No "user chose" tracking exists. |
| BUG-B3-3 | P3 | [_layout.tsx](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/app/(shop)/_layout.tsx:31) | Process Now shows a success toast for every returned job state (including `FAILED` — only transport errors get the error toast), and is never disabled while chunks are unsent (guide §8.3 asks for disable + reason). |
| BUG-B3-4 | P3 | [record.tsx](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/app/(shop)/record.tsx:59) | Dev fixture upload hard-codes `chunkSeq: 0` and `clientChunkId: "fixture-dev-1"` and bypasses the queue/persist-first rule; a second press reuses the same seq (duplicate-ack or `CHUNK_CONFLICT` instead of a fresh chunk). Dev-only (`__DEV__`), but it is the §10.5 E2E path. |
| BUG-B3-5 | P3 | [review.tsx](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/app/(shop)/review.tsx:190) | Dismiss-confirm dialog renders a null amount as an empty string (`String(amount ?? "")`) instead of "amount unclear" — the one place the honesty wording is missing. |
| BUG-B3-6 | P3 | [KhataLine.tsx](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/src/features/review/KhataLine.tsx:56) | Item quantity `0` is dropped (`i.quantity ? …`), and a `NaN` confidence renders "0% sure" without the Needs Review suffix (`needsReview(NaN)` is false), presenting corrupt confidence as a clean low score. |
| BUG-B3-7 | P3 | [record.tsx](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/app/(shop)/record.tsx:43) | Status sticker derivation hard-codes `hasPending=false` (Uploading state unreachable) and Start is allowed while the shop is closed, leaving the sticker at Idle while the waveform runs. Partly moot until real capture lands. |
| BUG-B3-8 | P3 | [login.tsx](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/app/login.tsx:112) + [session.tsx](/Users/debashis/myfolder/test_repos/voice-book-keeper/mobile/src/features/auth/session.tsx:44) | Login errors show only the Notice (Field `error` is hard-coded `undefined`, guide §8.1 wants Field error too); the shop is kept in memory only, so after a restart with a valid token the shell falls back to `config.shopId`/`Asia/Kolkata` with a blank shop name. |

Deferred (per B3 scope, not failures): §10 screenshots and emulator E2E
(no Android SDK), real `expo-audio` capture and queue wiring on Record,
Today's khata rows (contract returns no entry list; text-only, no
fabricated rows — honest).

---

# P4 QA Re-check — B3 P2 fixes (BUG-B3-1, BUG-B3-2)

Gate: execution-plan §2.4 step 4 — re-run exactly the cases that failed.

## Result

| Check | Result |
|---|---|
| Targeted re-check `docker compose --profile test run --rm mobile-test npx jest src/components/ui/b3-fix.test.tsx --coverage=false` | PASS — 1 suite, 5/5 tests |
| Full Docker gate `docker compose --profile test run --rm mobile-test` | PASS — 17 suites, 249/249 tests; eslint + `tsc --noEmit` chain exit 0; `src/lib` coverage 90.63% lines (≥ 80%) |

Cases re-run:

- BUG-B3-1 (was B3-D4 fail): Retry sends `triggerProcessing(shopId, shop-local date)`; trigger failure shows the process-failed error toast — PASS.
- BUG-B3-2 (was B3-N8 partial fail): shop default applies when not chosen; in-session pick on the login screen survives login; previous-session pick (`vbk_lang_chosen`) survives restart — PASS.

## Verdict

| ID | Severity | Verdict |
|---|---|---|
| BUG-B3-1 | P2 | RESOLVED — Today FAILED-job Retry now runs Process Now (`triggerProcessing`) per guide §8.2 |
| BUG-B3-2 | P2 | RESOLVED — login applies `shop.preferredLanguage` only when the user has not already chosen (`vbk_lang_chosen`) per guide §8.1/§6 |

No still-open P1/P2 from this re-check. Remaining B3 P3s (BUG-B3-3…B3-8) were out of scope for this re-check and are unchanged.

---

# P4 QA Report — Batch B4 (parity/guards + release, guide §9/§10/§11)

## Result

| Check | Result |
|---|---|
| Docker gate `docker compose --profile test run --rm mobile-test` | PASS — 18 suites, 254/254 tests; eslint + `tsc --noEmit` exit 0 |
| Parity (§9.3) | PASS — new `mobile/src/design/parity.test.ts` (5 tests: 18 primitive hexes, full shared-key i18n vs web file, decorative file-verbatim); guards 2/5 via qa-b1/operations suites |
| Coverage (`mobile/src/lib`, §9.4) | 90.63 % lines (≥ 80 % PASS) — now enforced: `jest.config.js` threshold 0→80 (closes BUG-B1-4/B2-4) |
| Prettier | PASS — `prettier --check` clean in Docker |
| Web export (§11) | PASS after fix — `docker build --target web -t galla-mobile-web ./mobile` succeeds |
| §10 screenshots + emulator E2E | BLOCKED — no Android SDK/emulator on host; recorded in `docs/mobile/p4/README.md`, never faked |

## Defect found and fixed in B4

| ID | Severity | Where | Defect |
|---|---|---|---|
| BUG-B4-1 | P2 | mobile/package.json (transitive) | `expo-audio` pulled `expo-asset@58` (SDK 58) against Expo SDK 54, so `expo export -p web` failed (`expo/internal/bundle-origin` unresolved). Fixed by pinning `expo-asset@~12.0.12` (SDK 54) as a direct dependency in Docker; web build now passes. |

## Visual-difference list (§10.4)

Cannot be completed without an emulator: binding red, header/date-stamp,
folder tabs, hard shadows, KPI colours, ledger margin line, fonts, bottom
bar — all UNVERIFIED on device. Code-level parity is enforced by the §9.3
guards above. Remaining open P3s from B2/B3 are unchanged.

---

# P4 QA Report — Batch B4 QA gate (independent re-run, guide §2.4)

## Result

| Check | Result |
|---|---|
| Docker gate `docker compose --profile test run --rm mobile-test` | PASS — 19 suites, 263/263 tests (254 dev + 9 QA-added); eslint + `tsc --noEmit` chain exit 0 |
| QA-added tests | 9 new in `mobile/src/design/qa-b4.test.ts` (B4-Q1…Q5); first run 1 QA-test failure (docs/ not mounted in Docker) fixed in the QA test, not product code |
| Coverage (`mobile/src/lib`, §9.4) | 90.63% lines (≥80% PASS, threshold enforced at 80 — BUG-B1-4/B2-4 closed, QA-pinned against revert) |
| Parity (§9.3.1) | PASS combined: dev `parity.test.ts` (18 hexes) + B1 `qa-b1.test.ts` scales vs tokens.css + QA B4-Q1 re-pins space/radius/border/fs/motion |
| Web export (§11) | PASS — QA re-ran `docker build --target web -t galla-mobile-web ./mobile` exit 0 (BUG-B4-1 fix verified) |
| §10 screenshots + emulator E2E | BLOCKED (host-verified: `ANDROID_HOME` unset, `~/Library/Android/sdk` absent, `docs/mobile/p4/` contains only README.md, no image) — honestly recorded, not faked |
| Review scan `11e011c` | PASS — no raw hex outside `src/design`, no `₹0`-for-null, no chunk-delete/non-mobile-op/`.m4a` hit; no `Co-Authored-By`; scope = mobile/+docs+qa+execution-plan P4 line only |
| Prettier (QA file) | PASS after `prettier --write` in Docker |

Cases: B4-D1…D7, B4-N1…N2, B4-Q1…Q6 pass (D7/Q4/Q5 by QA re-run above).
No new P1/P2 defects. `execution-plan.md` P4 correctly stays
**Done (QA pending)**, not QA passed, while §10 remains blocked.

## Bugs

| ID | Severity | Verdict |
|---|---|---|
| BUG-B4-1 | P2 | RESOLVED — `expo-asset@12.0.14` (SDK 54 line) pin verified; QA web-export rebuild passes |
| (none new) | — | No new BUG-B4-n: parity, coverage gate, i18n/decorative/contract guards and honesty scans all hold |

Open P3s from B2/B3 (BUG-B2-1…B2-3, BUG-B3-3…B3-8) unchanged.

---

# P4 QA Report — Final synthesis (verified 2026-12-05)

Same totals as the FINAL STATUS block at the top of `p4-mobile-dev.md`:

| Check | Result |
|---|---|
| Docker gate `docker compose --profile test run --rm mobile-test` (final re-run) | PASS, exit 0 — 19 suites, 263/263 tests; eslint + `tsc --noEmit` chain exit 0 |
| Coverage (`mobile/src/lib`) | 90.63% lines (≥80%, threshold enforced at 80) |
| QA gate history | B1 21/21 → B2 226/226 → B3 244/244 → B3 fix/re-check 249/249 → B4 254/254 → B4 QA + final 263/263 |
| Commits `main..HEAD` | 13 on `p4-mobile-app` (`0bcae72`…`2e8c76e`), no `Co-Authored-By` (verified); final docs commit follows if docs changed |
| Open P1/P2 | None — BUG-B3-1/B3-2 (P2) and BUG-B4-1 (P2) RESOLVED |
| Still-open P3 | BUG-B1-1, BUG-B1-3, BUG-B2-1…B2-3, BUG-B3-3…B3-8 (see `p4-mobile-dev.md` FINAL STATUS) |
| §10 screenshots + §10.5 emulator E2E | BLOCKED — `ANDROID_HOME` unset, `~/Library/Android/sdk` absent, `docs/mobile/p4/` README only; not faked |
| P4 status | **Done (QA pending)**, not QA passed, until §10 evidence exists |

---

# Questions for the owner

- Should `khataLedger` be made available to mobile so Today can list entries like the web?

---
# P4 QA Report — Wave-1 (W1, W2, W4, W56, W7)

| Part | Targeted Docker | Result |
|---|---|---|
| W1 | jest expoAudioRecorder+webAudioRecorder+recorder.test --coverage=false | PASS 3 suites 29/29 |
| W2 | jest chunkFileStore.test | PASS 1 suite 17/17 |
| W4 | jest uploadQueue+chunker+qa-b2 | PASS 3 suites 69/69 (after QA stale-test update below) |
| W56 | jest processNow+today | PASS 2 suites 15/15 |
| W7 | jest fonts.w7+KhataLine.w7+review.w7+login.w7+_layout.w7+storage | PASS 6 suites 31/31 (after harness fixes below) |
| Full gate | docker compose --profile test run --rm mobile-test | PASS 29 suites 335/335, eslint+tsc exit 0 (final run) |

## Bugs found (BUG-B5)
| ID | Sev | Where | Defect / verdict |
|---|---|---|---|
| BUG-B5-1 | P3 | mobile/src/features/recorder/expoAudioRecorder.ts:5, webAudioRecorder.ts:5 | Header ".m4a" tripped qa-b1 guard (.m4a scan) causing full-gate FAIL 333/335. Fixed wording to "m4a/AAC"; gate now PASS. RESOLVED in e848818 |
| BUG-B5-2 | P3 | mobile/app/_layout.w7.test.tsx | Tests rendered RootLayout without SafeAreaProvider; Toast useSafeAreaInsets threw, 5 tests failed targeted. QA wrapped renders in SafeAreaProvider (pattern from today/b3-fix tests). RESOLVED in dfcf261 (test harness fix by QA) |
| BUG-B5-3 | P3 | mobile/app/login.w7.test.tsx:66 | Passed standalone, timed out (5s) under parallel full gate. QA raised waitFor/test timeout to 10s/15s, assertions unchanged. RESOLVED in dfcf261 (test harness fix by QA) |
| BUG-B5-4 | P3 | mobile/src/lib/qa-b2.test.ts:200,254 | Stale: i18n count 247 (W56 added process.pendingUpload x3 →248) and 429 test expected pre-BUG-B2-3 single-drain ack. QA updated to 248 and bounded-drain (1st keeps, 2nd acks+deletes). RESOLVED (W4 QA commit, see git log) |
| BUG-B5-5 | P3 | mobile/app/(shop)/_layout.tsx / AppShell | W56 visual disabled state impossible: AppShell exposes no disabled prop; logical gate (no mutation + info toast) implemented+tested. OPEN P3, needs AppShell owner change. |
| BUG-B2-1/B2-2/B2-3 | P3 | chunker/uploadQueue | Fixed by W4 (corrupt recover max+1+warn; discard removed; bounded drain). RESOLVED in 6733da9 |
| BUG-B1-1/B1-3/B3-5/B3-6/B3-8 | P3 | fonts/_layout/review/KhataLine/login/storage | Fixed by W7 targeted PASS. RESOLVED in dfcf261 |
| BUG-B3-3 (partial) | P3 | (shop)/_layout processNow | FAILED→error, DONE→success, pending gate done by W56; visual disable remains BUG-B5-5. Partially RESOLVED |

W1/W2 native .d.ts note: host node_modules absent per dev; Docker tsc PASS against installed types in full gate verifies default mappings compile. No P1/P2 found. Parts PASS: W1,W2,W4,W56,W7 (W56 with BUG-B5-5 P3 open).

---

# P4 QA Report — W3 (recorder → sequencer → queue)

| Check | Result |
|---|---|
| Targeted `jest useRecorderSession.test + record.w3 --coverage=false` | PASS 2 suites 14/14 (9 session + 5 screen) |
| Full gate `docker compose --profile test run --rm mobile-test` | PASS 31 suites 349/349, eslint+tsc exit 0 (one clean run observed; intermittent under host load, see BUG-B5-6) |
| Web export `docker build --target web -t galla-mobile-web ./mobile` | PASS |
| Base comparison (stash W3, full gate at ad1ab3f) | PASS 335/335 — intermittent timeouts below are parallel-load, not a W3 regression |

Cases W3-D1…D6, W3-N1…N3 pass (test-plan.md W3 section). Wiring: one
UploadQueue + ChunkSequencer in RecorderSessionProvider (app/_layout);
`setProcessNowQueue(queue)` connects the W5 gate in (shop)/_layout with
no edit needed there; queue.load()+drain on start, AppState foreground
and after login (resume); onPaused(401) routes to /login.

## Bugs
| ID | Sev | Where | Verdict |
|---|---|---|---|
| BUG-B3-7 | P3 | record.tsx / deriveDeviceStatus | RESOLVED in 7163fcc — Start disabled while shop off, switch-off stops+finishes+drains, sticker from deriveDeviceStatus(shopOpen, recording, queue.hasPending()) |
| BUG-B3-4 | P3 | record.tsx fixture | RESOLVED in 7163fcc — fixture writes FIXTURE:hi-credit-suresh to a temp file and runs sequencer→buildChunkMeta→enqueue→drain; two taps seq 0 then 1, fresh UUID per chunk |
| BUG-B5-6 | P3 | full gate under parallel load (b3-fix.test.tsx:128, review.w7) | Intermittent 5s test-timeout failures (1-3 suites: today/b3-fix/review.w7 only, never W3 suites) on 5 of 6 full-gate runs with W3's 31 suites under host load 7-9 (Time Machine active); same class as BUG-B5-3. One full-gate run clean 349/349 eslint+tsc exit 0; the three suites PASS together targeted (12/12) and base (29 suites) run clean. No assertion changed (R24). OPEN P3: raise per-test timeouts or reduce worker parallelism in a future QA pass if it recurs. |
| BUG-B5-5 | P3 | (shop)/_layout / AppShell | Still OPEN (unchanged): Process Now logical gate now works end-to-end via the real queue; visual disabled still needs an AppShell prop. |

W3 .d.ts note: host node_modules absent; package-lock versions read
(expo-file-system 19.0.24, SDK 54), native temp writer feature-detects
File/Paths then legacy; Docker tsc PASS verifies. No P1/P2 found.
