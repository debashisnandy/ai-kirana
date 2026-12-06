# P4 Mobile — Dev Log

## FINAL STATUS — P4 Mobile (verified 2026-12-05, final synthesis)

- **Verdict:** Implementation + Docker QA gate **PASS**; P4 remains **Done (QA pending)** — not "QA passed" — until §10 Android visual/E2E evidence exists (blocked, see below). No open P1/P2.
- **Batches done:** B1 scaffold+design (T1/T2), B2 data layer `src/lib` (T3/T4/T5), B3 components/shell/routes (T6), B3 P2 fix + QA re-check, B4 parity/guards/release (T7). QA gates run for B1, B2, B3, B3 re-check, B4.
- **Docker gate (final, this run):** `docker compose --profile test run --rm mobile-test` — **PASS, exit 0: 19 suites, 263/263 tests**, eslint clean, `tsc --noEmit` chain exit 0. Web export previously verified PASS (`docker build --target web -t galla-mobile-web ./mobile`, QA B4).
- **Coverage:** `src/lib` **90.63% lines** (≥80%, threshold enforced at 80 in `mobile/jest.config.js`; All-files 90.63% lines in final run).
- **QA totals (cumulative gate history):** B1 21/21 → B2 226/226 → B3 244/244 → B3 fix/re-check 249/249 → B4 254/254 → B4 QA + final synthesis **263/263**. No test failures in final gate (one pre-existing Jest worker-exit warning from Toast timers, tests pass).
- **Commits on `p4-mobile-app` (`main..HEAD`, 13, no `Co-Authored-By` — verified):** `0bcae72` B1 scaffold+design, `a9e96e0` B1 dev log, `20e559d` B1 QA, `874e078` B2 data layer, `9ec2c62` B2 dev log, `1e99a40` B2 QA, `84097db` B3 components/shell/routes, `3473d66` B3 QA, `9cfd1d4` B3 QA prettier, `1492809` B3 P2 fix, `a6e1136` B3 QA re-check, `11e011c` B4 parity/release, `2e8c76e` B4 QA. (Final docs commit, if any, follows this block — see `git log`.)
- **Resolved bugs:** BUG-B1-2 (chunk-seconds clamp, B2), BUG-B1-4/BUG-B2-4 (coverage threshold 0→80, B4), BUG-B3-1 P2 (Today Retry → Process Now), BUG-B3-2 P2 (login keeps user-chosen language), BUG-B4-1 P2 (expo-asset SDK-54 pin, web export).
- **Still-open bugs (all P3, non-blocking):** BUG-B1-1 fonts indic-600 snap; BUG-B1-3 font-load error blank screen; BUG-B2-1 chunker corrupt seq reset; BUG-B2-2 `discard()` without ack (must gate/remove with Record wiring); BUG-B2-3 `drain()` unbounded retry; BUG-B3-3 Process-Now toast/disable; BUG-B3-4 `__DEV__` fixture hard-coded seq bypassing queue; BUG-B3-5 dismiss dialog null-amount blank; BUG-B3-6 KhataLine qty-0/NaN confidence; BUG-B3-7 Record hasPending hard-coded/shop-closed Start; BUG-B3-8 login Field error + shop persistence across restart. Deferred device seams: real expo-audio capture + expo-file-system `ChunkFileStore` wiring on Record (interfaces/fakes only); Today khata rows text-only (contract returns no entry list — no fabricated rows).
- **§10 visual / E2E:** **BLOCKED with reason** — Android screenshots (§10) and emulator E2E record→Stored→Review→Confirm (§10.5) not done: `ANDROID_HOME` unset, `~/Library/Android/sdk` absent (host-verified in final run), `docs/mobile/p4/` contains README only, no images. No screenshots faked. Unblocks when Android SDK/emulator is installed.
- **Scope honesty:** only `mobile/`, `p4-mobile-dev.md`, `qa/p4/`, `docs/mobile/p4/`, `docker-compose.yml` mobile-test service, and the `execution-plan.md` P4 line were touched; untracked `p4-mobile-guide.md` left as found.


## DONE T1 — Scaffold (guide §1, §2, §9.1)
- Guide section: §1 stack, §2 folder layout, §9.1 Docker
- Files: mobile/package.json, package-lock.json, tsconfig.json, jest.config.js, babel.config.js, eslint.config.js, .prettierrc.json, .dockerignore, .gitignore, app.config.ts, expo-env.d.ts, Dockerfile, README.md, app/_layout.tsx, app/login.tsx, app/(shop)/*, src/lib/config.ts, docker-compose.yml (mobile-test service only)
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (jest 5/5, eslint, tsc --noEmit chain exit 0)
- Commit hash: 0bcae7266616897c9f8c0749b6184329a68d28c3

## DONE T2 — Design system (guide §3)
- Guide section: §3.1 tokens, §3.2 shadow, §3.4 fonts, §3.5 decorative, §3.6 icons
- Files: mobile/src/design/tokens.ts, fonts.ts, fonts-loader.ts, decorative.ts, shadow.ts, tokens.test.ts, mobile/src/components/ui/Icon.tsx
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (1 suite, 5 tests: exact hex/scales, hardShadow, font/scriptOf, decorative/Icon parity)
- Commit hash: 0bcae7266616897c9f8c0749b6184329a68d28c3

## QA B1 — Scaffold + design system (guide §2.4 gate)
- Files: qa/p4/test-plan.md, qa/p4/report.md, mobile/src/design/qa-b1.test.ts, mobile/src/lib/config.test.ts
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (3 suites, 21/21 tests, eslint + tsc chain exit 0; src/lib coverage 100% lines, only config.ts in B1)
- Review: no raw literals outside src/design, no ₹0/sample data, no chunk delete, no non-mobile operations, no .m4a, no Co-Authored-By in 0bcae72/a9e96e0
- Bugs (QA did not fix product code):
  - BUG-B1-1 (P3): mobile/src/design/fonts.ts — `font("indic", 600)` snaps to 400, not the nearest loaded 700 its contract promises
  - BUG-B1-2 (P3): mobile/app.config.ts — invalid `EXPO_PUBLIC_CHUNK_SECONDS` yields NaN/out-of-range; clamp (guide §7.3) must land with the chunker batch
  - BUG-B1-3 (P3): mobile/app/_layout.tsx — `useFonts` error ignored; font failure leaves a permanent blank screen with no visible error
  - BUG-B1-4 (P3): mobile/jest.config.js — coverage threshold `lines: 0` does not enforce the §9.4 ≥80% src/lib gate (currently 100%, no breach)

## DONE T3 — Data layer core (guide §7.1, §6 storage/errors)
- Guide section: §7.1 api/operations/storage, §6 (token, errors)
- Files: mobile/src/lib/api.ts, operations.ts, storage.ts, errors.ts, config.ts (chunkSeconds clamp, BUG-B1-2), mobile/jest.setup.js, mobile/jest.config.js (setupFiles)
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (13 suites, 194/194 tests, eslint + tsc chain exit 0; src/lib lines 88.97%)
- Commit hash: 874e078

## DONE T4 — Chunker, upload queue, recorder (guide §7.2–§7.5)
- Guide section: §7.2 codec table, §7.3 chunker, §7.4 uploadQueue, §7.5 recorder
- Files: mobile/src/lib/chunker.ts, uploadQueue.ts, recorder.ts (+ tests; checksum hard-coded 0e35ff…b9ef for FIXTURE:hi-credit-suresh)
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (13 suites, 194/194 tests, eslint + tsc chain exit 0; src/lib lines 88.97%)
- Commit hash: 874e078

## DONE T5 — Helpers, dates, i18n ports + testing fakes (guide §6, §9.2)
- Guide section: §6 text/languages, §9.2 unit tests, §9.3.5 contract guard
- Files: mobile/src/lib/helpers.ts, dates.ts, i18n.tsx (+ nav.review/amount.unclear/device.pause/device.resume in en/bn/hi), operations.test.ts (contract guard), mobile/src/testing/fakes.ts (FakeApiClient/FakeRecorder/MemoryStorage/FakeClock/FakeFileStore)
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (13 suites, 194/194 tests, eslint + tsc chain exit 0; src/lib lines 88.97% ≥ 80%)
- Commit hash: 874e078

## QA B2 — Data layer (guide §6/§7, §9.2 lib rows, §2.4 gate)
- Files: qa/p4/test-plan.md (B2 section), qa/p4/report.md (B2 section), mobile/src/lib/qa-b2.test.ts
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (14 suites, 226/226 tests, eslint + tsc chain exit 0; src/lib coverage 91.66% lines ≥ 80%)
- Review: no raw literals outside src/design, no ₹0-for-null (formatAmount executable), no .m4a/backend-disallowed codec, no non-mobile operations (contract guard green), chunk upload-path deletes ack-only, no Co-Authored-By in 874e078/9ec2c62
- Bugs (QA did not fix product code; all P3, loop does not pause):
  - BUG-B2-1 (P3): mobile/src/lib/chunker.ts — corrupt/invalid persisted seq state silently resets counter to 0 for the same shop-day (server CHUNK_CONFLICT keeps chunk failed, no loss/renumber)
  - BUG-B2-2 (P3): mobile/src/lib/uploadQueue.ts — `discard()` deletes chunk file+entry without a server ack (guide §12 literal); unused, explicit-user-delete — Record batch must gate it behind a confirm dialog or remove it
  - BUG-B2-3 (P3): mobile/src/lib/uploadQueue.ts — `drain()` retries a persistently failing entry forever in one call (30s-capped backoff, no attempt limit); a caller awaiting drain never settles while backend is down
  - BUG-B2-4 (P3): mobile/jest.config.js — coverage threshold still `lines: 0` (carried BUG-B1-4); §9.4 ≥80% reported at 91.66% but not enforced

## DONE T6 — Components, shell, routes (guide §4, §5, §8.1–§8.5)
- Guide section: §4 components, §5 AppShell, §8.1 Login, §8.2 Today, §8.3 Record, §8.4 Review, §8.5 Dues, §10.5 dev fixture button
- Files: mobile/src/components/ui/{Button,IconButton,Card,Stat,Sticker,ConfidenceSticker,Ledger,Notice,EmptyState,Skeleton,Spinner,Stamp,ScoreBadge,Field,Dialog,Toast,SegmentedTabs,Waveform,PageHeader,useReducedMotion}.tsx, mobile/src/components/{page-header/PageHeader,confidence-sticker/index,language-select/LanguageSelect,mock-banner/MockBanner}.tsx, mobile/src/components/layouts/app-shell/{AppShell,FolderTabs,BottomNav,DateStamp}.tsx, mobile/src/features/{auth/session,review/KhataLine,review/actions,dashboard/FailedJobNotice,processing/processNow}.tsx, mobile/src/lib/{client.ts,i18n.tsx (7 new keys x3 langs)}, mobile/app/{_layout,login,ui-gallery}.tsx, mobile/app/(shop)/{_layout,index,record,review,dues}.tsx, mobile/src/components/ui/b3.test.tsx (9 tests); qa-b2 key-count 240->247 for the sanctioned new keys
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (15 suites, 235/235 tests, eslint + tsc --noEmit chain exit 0; src/lib lines 91.17% >= 80%)
- Commit hash: (this commit; see git log)

## QA B3 — Components, shell, screens (guide §4/§5/§8, §2.4 gate)
- Files: qa/p4/test-plan.md (B3 section), qa/p4/report.md (B3 section), mobile/src/components/ui/qa-b3.test.tsx
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (16 suites, 244/244 tests, eslint + tsc chain exit 0; src/lib coverage 91.17% lines ≥ 80%)
- Review: no raw literals outside src/design, no ₹0-for-null (executable: null/NaN → "amount unclear"), no sample data outside __DEV__ fixture, no non-mobile operations, no .m4a, chunk delete n/a in B3 UI, no Co-Authored-By in 84097db
- Bugs (QA did not fix product code):
  - BUG-B3-1 (P2): mobile/app/(shop)/index.tsx — FAILED-job Retry refetches the dashboard instead of running Process Now (guide §8.2)
  - BUG-B3-2 (P2): mobile/app/login.tsx — login overwrites the user's stored language with shop.preferredLanguage (guide §8.1 "unless already chosen")
  - BUG-B3-3 (P3): mobile/app/(shop)/_layout.tsx — Process Now success toast on FAILED job state; never disabled while chunks unsent
  - BUG-B3-4 (P3): mobile/app/(shop)/record.tsx — fixture upload hard-codes chunkSeq 0 / clientChunkId, bypasses queue persist-first
  - BUG-B3-5 (P3): mobile/app/(shop)/review.tsx — dismiss dialog shows blank for a null amount, not "amount unclear"
  - BUG-B3-6 (P3): mobile/src/features/review/KhataLine.tsx — qty 0 dropped; NaN confidence shows "0% sure" without Needs Review
  - BUG-B3-7 (P3): mobile/app/(shop)/record.tsx — status sticker hasPending hard-coded false; Start allowed while shop closed
  - BUG-B3-8 (P3): mobile/app/login.tsx + session.tsx — Field error never set; shop not persisted across restart

## FIX B3 — QA blockers BUG-B3-1, BUG-B3-2 (guide §8.2, §8.1/§6)
- BUG-B3-1 (P2): mobile/app/(shop)/index.tsx — FAILED-job Retry now runs Process Now (`processNow` → `triggerProcessing(shopId, shop-local date)`) with `process.result`/`process.failed` toasts, DONE invalidates dashboard/review/dues, and a busy spinner via new optional `retryLoading` on mobile/src/features/dashboard/FailedJobNotice.tsx (was: `q.refetch()` dashboard-only no-op)
- BUG-B3-2 (P2): mobile/src/lib/i18n.tsx + mobile/app/login.tsx — explicit picks (`setLang`) now persist `vbk_lang` plus a `vbk_lang_chosen` flag; new `applyShopLanguage` applies `shop.preferredLanguage` only when the user has not chosen (checks in-memory ref and re-checks storage, so a previous session's pick wins); login calls `applyShopLanguage` instead of unconditionally overwriting (was: `setLang(preferredLanguage)` on every login)
- Tests: mobile/src/components/ui/b3-fix.test.tsx (5 tests: Retry sends triggerProcessing with shopId+date, trigger failure shows error toast, shop default applies when not chosen, in-session pick on the login screen survives login, previous-session pick survives restart)
- Reproduction: pre-fix `docker compose --profile test run --rm mobile-test npx jest src/components/ui/b3-fix.test.tsx --coverage=false` — 3 failed / 1 passed (Retry never sent triggerProcessing, no failure toast, chosen hi-IN overwritten with bn-IN)
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (17 suites, 249/249 tests, eslint + tsc --noEmit chain exit 0; src/lib lines 90.63% ≥ 80%); targeted b3/b3-fix/qa-b3/i18n-provider run 25/25 PASS; prettier --write applied to i18n.tsx + b3-fix.test.tsx
- Commit hash: (this commit; see git log)

## QA B3 re-check — BUG-B3-1, BUG-B3-2 (guide §8.2, §8.1/§6)
- BUG-B3-1 (P2): RESOLVED — targeted Docker re-check PASS; Today FAILED Retry sends `triggerProcessing(shopId, shop-local date)`, failure shows process-failed toast
- BUG-B3-2 (P2): RESOLVED — targeted Docker re-check PASS; shop default applies only when not chosen, in-session and previous-session (`vbk_lang_chosen`) picks survive login
- Docker command + result: `docker compose --profile test run --rm mobile-test npx jest src/components/ui/b3-fix.test.tsx --coverage=false` — PASS (1 suite, 5/5); full gate `docker compose --profile test run --rm mobile-test` — PASS (17 suites, 249/249, eslint + tsc exit 0; src/lib lines 90.63%)
- Report: qa/p4/report.md "P4 QA Re-check — B3 P2 fixes" section
- Commit hash: (this commit; see git log)

## DONE T7 — Parity/guard tests + release gate (guide §9.1, §9.3, §9.4, §10, §11)
- Guide section: §9.1 Docker, §9.3 parity guards 1/3/4 (2/5 already in qa-b1/operations suites), §9.4 coverage, §10 visual, §11 done
- Files: mobile/src/design/parity.test.ts (new, 5 tests), mobile/jest.config.js (coverage threshold 0->80, closes BUG-B1-4/B2-4), mobile/package.json + package-lock.json (expo-asset ~12.0.12 pin, BUG-B4-1), mobile/README.md (§11 full), docs/mobile/p4/README.md, qa/p4/test-plan.md + qa/p4/report.md (B4 sections), execution-plan.md (P4 Done — QA pending)
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (18 suites, 254/254 tests, eslint + tsc exit 0; src/lib lines 90.63% >= 80% now enforced); `docker build --target web -t galla-mobile-web ./mobile` — PASS (expo export -p web); prettier --check PASS
- Blocked (honest, not faked): §10 Android screenshots + emulator E2E — no Android SDK/emulator on host (ANDROID_HOME unset, ~/Library/Android/sdk absent); recorded in docs/mobile/p4/README.md + qa/p4/report.md B4. execution-plan P4 marked Done (QA pending), not QA passed.
- Commit hash: (this commit; see git log)

## QA B4 — Parity/guards + release gate (guide §9/§10/§11, §2.4 gate)
- Files: qa/p4/test-plan.md (B4 QA cases B4-Q1…Q6), qa/p4/report.md (B4 QA section), mobile/src/design/qa-b4.test.ts (9 tests)
- Docker command + result: `docker compose --profile test run --rm mobile-test` — PASS (19 suites, 263/263 tests, eslint + tsc exit 0; src/lib coverage 90.63% lines, threshold 80 enforced); `docker build --target web -t galla-mobile-web ./mobile` — PASS; prettier --check on QA file PASS
- Review: no raw literals outside src/design, no ₹0-for-null, no chunk delete without ack in B4 diff, no non-mobile operations, no .m4a, no Co-Authored-By in 11e011c; §10 blocked honestly (ANDROID_HOME unset, no SDK, docs/mobile/p4 has README only)
- Bugs (QA did not fix product code):
  - BUG-B4-1 (P2): RESOLVED — expo-asset SDK-58 pull broke web export; pin to 12.x verified by QA rebuild
  - No new BUG-B4-n (no P1/P2); open B2/B3 P3s unchanged; P4 stays Done (QA pending) until §10 emulator evidence exists

## DONE W1 — Real audio recorder (guide §4 W1)
- Files: mobile/src/features/recorder/expoAudioRecorder.ts, webAudioRecorder.ts (+tests), mobile/src/lib/recorder.ts
- Docker command + result: targeted PASS 3 suites 29/29; full gate PASS 29 suites 335/335
- Commit hash: e848818

## DONE W2 — Real chunk file store (guide §4 W2)
- Files: mobile/src/features/recorder/expoChunkFileStore.ts, webChunkFileStore.ts, chunkFileStore.test.ts
- Docker command + result: targeted PASS 1 suite 17/17; full gate PASS 335/335
- Commit hash: 2115b61

## DONE W4 — Upload queue fixes (guide §4 W4, BUG-B2-1/B2-2/B2-3)
- Files: mobile/src/lib/uploadQueue.ts, chunker.ts (+tests), mobile/src/lib/qa-b2.test.ts (QA stale update)
- Docker command + result: targeted PASS 3 suites 69/69; full gate PASS 335/335
- Commit hash: 6733da9

## DONE W56 — Process Now + Today card (guide §4 W5/W6, BUG-B3-3)
- Files: mobile/src/features/processing/processNow.ts, mobile/app/(shop)/_layout.tsx, index.tsx, mobile/src/lib/i18n.tsx (process.pendingUpload x3), today.test.tsx, processNow.test.ts
- Docker command + result: targeted PASS 2 suites 15/15; full gate PASS 335/335. Open P3 BUG-B5-5 visual disable needs AppShell prop.
- Commit hash: eae6369

## DONE W7 — Remaining small bugs (guide §4 W7, BUG-B1-1/B1-3/B3-5/B3-6/B3-8)
- Files: mobile/src/design/fonts.ts, mobile/app/_layout.tsx, login.tsx, (shop)/review.tsx, mobile/src/features/review/KhataLine.tsx, mobile/src/lib/storage.ts (+ w7 tests)
- Docker command + result: targeted PASS 6 suites 31/31; full gate PASS 29 suites 335/335, eslint+tsc exit 0
- Commit hash: dfcf261

## DONE W3 — Connect recorder → sequencer → queue (guide §4 W3, BUG-B3-7/BUG-B3-4)
- Files: mobile/src/features/recorder/useRecorderSession.tsx (new: RecorderSession + RecorderSessionProvider + useRecorderSession; one UploadQueue/ChunkSequencer, persist-first enqueue, AppState/login resume, 401→Login, W5 setProcessNowQueue seam), mobile/app/(shop)/record.tsx (real Start/Pause/Resume/Stop, Start disabled shop closed, switch-off stop+finish+drain, Ledger rows per R17 + Retry, fixture via same queue path), mobile/app/_layout.tsx (provider), mobile/src/features/recorder/useRecorderSession.test.ts (9), mobile/app/(shop)/record.w3.test.tsx (5)
- Docker command + result: targeted `npx jest src/features/recorder/useRecorderSession.test.ts record.w3 --coverage=false` PASS 2 suites 14/14; full gate `docker compose --profile test run --rm mobile-test` PASS 31 suites 349/349, eslint+tsc exit 0 on one clean run; intermittent 5s timeouts in pre-existing today/b3-fix/review.w7 under host load 7-9 on other runs (all pass targeted 12/12) logged BUG-B5-6 P3, base ad1ab3f verified 335/335; `docker build --target web -t galla-mobile-web ./mobile` PASS
- Commit hash: 7163fcc


## Dependency upgrade + guide verification — 6 December 2026

- **Task:** inspect every mobile dependency, upgrade the stack, verify `p4-mobile-guide.md`, and record feedback. This is an upgrade/audit, not completion of all outstanding P4 implementation tasks.
- **Verdict:** dependency upgrade and existing release checks **PASS**. **The app is not functionally complete: seven independent guide acceptance probes FAIL**, including an unacknowledged-audio overwrite defect. P4 remains **Done (QA pending)**; earlier “no P1/P2” summaries above are historical and are superseded by this entry.
- **Scope:** mobile source/config/tests, `docker-compose.yml`'s `mobile-test` command, append-only QA/dev reports and `docs/mobile/p4/` evidence. Existing edits to `.gitignore`, `expo-env.d.ts` and the `ios` npm script were preserved; the untracked guide was left unchanged. Backend, frontend, agent, deploy and the API contract were not edited.
- **Commit hash:** uncommitted working-tree changes for review; no push/PR/merge. Existing branch is `p4-mobile-app`; `git log main..HEAD --format=%B` contains no `Co-Authored-By` line.

### Dependencies and necessary migrations

Audited all **41 original direct dependencies/devDependencies** against npm on 6 December. **30 are at npm latest**, including packages already current; **11 use compatible versions**. Expo moved from SDK 54 to **58.1.1**, React Native to **0.88.1**, Jest to **30.5.2**, and React Native Testing Library to **14.1.1**. Docker now uses Node 24 because SDK 58 requires a newer runtime than Node 20.

Expo Go compatibility was the stated default after the version-choice question received no selection. Native pins follow Expo's published `bundledNativeModules.json`; ESLint 10 is outside `eslint-plugin-react`'s peer range, and TypeScript 7 is outside `@typescript-eslint/parser`'s `<6.1` range. These exceptions are intentional, not undiscovered outdated packages. A custom native build and additional upstream lint support would be needed to revisit them.

Sources: [Expo upgrade instructions](https://docs.expo.dev/workflow/upgrading-expo-sdk-walkthrough/), npm registry evidence in [dependencies-registry.json](docs/mobile/p4/dependencies-registry.json), and [SDK 58 compatibility manifest](docs/mobile/p4/expo-58-bundled-modules.json).

| Dependency | Previous declaration | npm latest | Installed | Decision |
|---|---|---|---|---|
| `@expo-google-fonts/bricolage-grotesque` | `^0.4.0` | `0.4.1` | `0.4.1` | Latest |
| `@expo-google-fonts/hind-siliguri` | `^0.4.1` | `0.4.1` | `0.4.1` | Latest |
| `@expo-google-fonts/ibm-plex-mono` | `^0.4.0` | `0.4.2` | `0.4.2` | Latest |
| `@expo-google-fonts/noto-sans-devanagari` | `^0.4.1` | `0.4.2` | `0.4.2` | Latest |
| `@expo-google-fonts/tiro-bangla` | `^0.4.0` | `0.4.1` | `0.4.1` | Latest |
| `@noble/hashes` | `^1.8.0` | `2.4.0` | `2.4.0` | Latest |
| `@react-native-async-storage/async-storage` | `2.2.0` | `3.1.1` | `2.2.0` | Expo SDK 58 bundled/native compatibility |
| `@tanstack/react-query` | `^5.108.4` | `5.108.5` | `5.108.5` | Latest |
| `expo` | `~54.0.13` | `58.1.1` | `58.1.1` | Latest |
| `expo-asset` | `12.0.14` | `58.0.21` | `58.0.21` | Latest |
| `expo-audio` | `~1.0.14` | `58.0.12` | `58.0.12` | Latest |
| `expo-constants` | `~18.0.9` | `58.0.16` | `58.0.16` | Latest |
| `expo-file-system` | `~19.0.17` | `58.0.16` | `58.0.16` | Latest |
| `expo-font` | `~14.0.9` | `58.0.12` | `58.0.12` | Latest |
| `expo-keep-awake` | `~15.0.7` | `58.0.4` | `58.0.4` | Latest |
| `expo-linking` | `~8.0.8` | `58.0.17` | `58.0.17` | Latest |
| `expo-router` | `~6.0.15` | `58.0.34` | `58.0.34` | Latest |
| `expo-secure-store` | `~15.0.7` | `58.0.3` | `58.0.3` | Latest |
| `expo-splash-screen` | `~31.0.10` | `58.0.15` | `58.0.15` | Latest |
| `expo-status-bar` | `~3.0.8` | `58.0.5` | `58.0.5` | Latest |
| `react` | `19.1.0` | `19.3.1` | `19.3.0` | Expo SDK 58 bundled/native compatibility |
| `react-dom` | `19.1.0` | `19.3.1` | `19.3.0` | Expo SDK 58 bundled/native compatibility |
| `react-native` | `0.81.5` | `0.88.1` | `0.88.1` | Latest |
| `react-native-gesture-handler` | `~2.28.0` | `3.5.1` | `3.3.0` | Expo SDK 58 bundled/native compatibility |
| `react-native-reanimated` | `~4.1.1` | `4.8.1` | `4.7.1` | Expo SDK 58 bundled/native compatibility |
| `react-native-safe-area-context` | `~5.6.0` | `5.11.1` | `5.11.1` | Latest |
| `react-native-screens` | `~4.16.0` | `4.31.0` | `4.30.1` | Expo SDK 58 bundled/native compatibility |
| `react-native-svg` | `15.12.1` | `15.16.2` | `15.16.0` | Expo SDK 58 bundled/native compatibility |
| `react-native-web` | `~0.21.0` | `0.21.4` | `0.21.4` | Latest |
| `react-native-worklets` | `0.5.1` | `0.14.1` | `0.13.0` | Expo SDK 58 bundled/native compatibility |
| `@testing-library/react-native` | `^13.3.3` | `14.1.1` | `14.1.1` | Latest |
| `@types/jest` | `^29.5.14` | `30.0.0` | `30.0.0` | Latest |
| `@types/react` | `~19.1.10` | `19.3.3` | `19.3.3` | Latest |
| `babel-preset-expo` | `~54.0.4` | `58.0.28` | `58.0.28` | Latest |
| `eslint` | `^9.39.1` | `10.16.0` | `9.39.5` | Expo lint plugins require ESLint 9 |
| `eslint-config-expo` | `~10.0.0` | `58.0.4` | `58.0.4` | Latest |
| `jest` | `^29.7.0` | `30.5.2` | `30.5.2` | Latest |
| `jest-expo` | `~54.0.13` | `58.0.16` | `58.0.16` | Latest |
| `prettier` | `^3.6.2` | `3.10.2` | `3.10.2` | Latest |
| `react-test-renderer` | `19.1.0` | `19.3.1` | `19.3.0` | Expo SDK 58 bundled/native compatibility |
| `typescript` | `~5.9.2` | `7.0.2` | `6.0.3` | @typescript-eslint/parser supports TypeScript <6.1 |
| `@react-native/jest-preset` | — | — | `0.88.1` | Required test/lint peer |
| `@typescript-eslint/parser` | — | — | `8.74.0` | Required test/lint peer |
| `test-renderer` | — | — | `1.3.2` | Required test/lint peer |

- Updated `package.json`/lockfile together; `npm ls --all` exits 0. Three explicit **development** dependencies make the new renderer, RN Jest preset and TypeScript parser resolvable. No new product feature or runtime library was added. The owner's dependency-upgrade instruction authorizes these tooling changes despite the guide's older “no new dependencies” rule.
- RNTL 14 rendering/events/rerender/unmount are awaited. Existing assertions and test cases were retained. The SDK-specific asset guard now asserts SDK 58/asset 58 instead of SDK 54/asset 12; the design/parity checks and 80% coverage requirement were not weakened.
- Updated the Noble SHA-256 import to its exported `.js` path and allowed Jest to transform that ESM package. Existing checksum fixtures still pass.
- Removed Expo's obsolete `newArchEnabled` option. Added explicit TypeScript ambient types and portable timer handle types.
- Newer React hook lint rules require avoiding ref reads during render: animation values now have stable React-owned initialization; session callbacks receive current shop/router context after commit. Existing motion values and design tokens are unchanged.
- Added `scripts/generate-route-types.cjs` and `npm run typecheck`; the Docker gate regenerates route declarations from the actual checkout. The initial baseline had **349 passing tests but a failing TypeScript gate** due to stale `.expo/types` declarations. No casts or disabled type checks were used to hide that error.
- `maxWorkers: 2` reduces the previously reported parallel-load pressure. A Jest worker-exit/timer warning remains and is not represented as fixed.

### Commands and observed results

| Check | Result and evidence |
|---|---|
| Baseline `docker compose --profile test run --rm --build mobile-test` | 31 suites / 349 tests passed, 91.68% library line coverage, lint passed; TypeScript failed on stale generated routes. |
| `docker compose --profile test build mobile-test` | PASS; fresh Node 24 image and `npm ci`. |
| `docker compose --profile test run --rm mobile-test` | **PASS, exit 0: 31 suites, 349/349 tests, 91.68% `src/lib` lines, ESLint and regenerated-route TypeScript check**. [Full output](docs/mobile/p4/dependency-upgrade-gate.txt). |
| `docker build --target web -t galla-mobile-web ./mobile` | **PASS, exit 0**, production web export. [Build output](docs/mobile/p4/dependency-upgrade-web-build.txt). |
| `docker exec galla-mobile-upgrade npx expo install --check` | PASS: dependencies up to date for SDK 58. |
| `docker exec galla-mobile-upgrade npx expo-doctor` | PASS: **20/20 checks**. [Output](docs/mobile/p4/dependency-upgrade-doctor.txt). |
| `docker exec galla-mobile-upgrade npm ls --all --json` | PASS, exit 0: resolved dependency tree has no invalid/missing peers. |
| `docker exec galla-mobile-upgrade npm audit --json` | **22 moderate, 0 high, 0 critical**, down from baseline install's 42 (36 moderate, 6 high). Remaining transitive glob/minimatch advisories affect the toolchain; upstream fixes remain required. Automatic force-fix proposes older Expo/Jest versions and was not applied. [Audit JSON](docs/mobile/p4/dependency-upgrade-audit.json). |
| Independent acceptance probes (command below) | **FAIL: 7/7**, reproducing guide violations with actual queue/store/recorder classes and injected I/O. [Source](docs/mobile/p4/guide-acceptance.audit.ts), [output](docs/mobile/p4/guide-acceptance-results.txt). |
| `git diff --check` | PASS. |

Acceptance probe command (run separately from the release gate):

```sh
docker compose --profile test run --rm \
  -v "$PWD/docs/mobile/p4/guide-acceptance.audit.ts:/app/guide-acceptance.audit.test.ts:ro" \
  mobile-test npx jest --runTestsByPath guide-acceptance.audit.test.ts --coverage=false --runInBand
```

Docker can create an empty mount-point file under the bind-mounted `mobile/` directory for that command. It was removed after the audit. An overlapping release run saw this empty suite; the final clean release run above occurred after its removal. The seven acceptance failures remain saved separately and were neither skipped nor converted into passing assertions.

### Function-by-function guide feedback

**PASS (unit)** below means the production logic passed the existing Docker tests with injected hardware/network/storage; it does not claim a real device run.

| Guide function / acceptance item | Verdict | Evidence or limitation |
|---|---|---|
| W1 `transition`, format table, `chunkFileName` | PASS (unit) | Recorder suite checks states and platform codecs. Native encoded bytes were not validated. |
| W1 native `start`/permission/options | **FAIL integration** | Installed `expo-audio` exposes `AudioModule.AudioRecorder`; adapter checks top-level `AudioRecorder`/`createRecorder`. Correct module-shape probe rejects “recorder constructor unavailable”. Existing tests inject a made-up `createRecorder` method. |
| W1 web/native pause, resume, rotation and partial Stop | PASS (unit), hardware unverified | Existing recorder tests cover recorded-time rotation, pause exclusion and partial chunks. Real flow is blocked by the integration issues below. |
| W1 keep-awake/audio-mode lifecycle | PARTIAL | Fake-module tests pass; constructor failure prevents real success. Failure/rotation cleanup and error propagation need additional work. |
| W2 move/read/remove and missing files | PASS (unit), **FAIL retention** | In-memory filesystem tests pass; the real web store overwrites yesterday's file when both use `chunk-0.webm`. Native backend explicitly deletes an existing destination. |
| W2 restart durability | PARTIAL / RISK | Persistent directories/IndexedDB are used, but IndexedDB resolves on request success rather than transaction completion; an abort after request success is not safely handled. No crash/restart durability test on hardware. |
| W3 `handleFinishedChunk`, checksum, sequence, persist-before-upload | PASS (unit) | Session tests cover sequence/checksum/enqueue order and two fixture taps. Cross-day filenames still violate retention. |
| W3 Start/shop switch/Pause/Resume/Stop | PASS (unit) | Screen/session tests cover disabled Start when closed and stop/drain when closing shop. Native Start fails at the actual adapter boundary. |
| W3 browser upload | **FAIL** | Queue passes `{uri: "galla-chunk://..."}` to the native FormData branch instead of reading IndexedDB bytes for a browser Blob. Probe sees missing `file.bytes`. |
| W3 chunk rows, counts, Retry and error text | PARTIAL | Pending/failed row UI tests pass. On ack the queue deletes its entry, so it never renders the required `uploaded`/“Stored” row. |
| W3 fixture button | PASS (unit), E2E unverified | Uses the queue and fresh sequence/id. It is behind `__DEV__`, so a production web export cannot expose the fixture button required by W8's described flow. A separate development-mode run is needed. |
| W3 bootstrap/foreground/login resume | PARTIAL | Queue wiring exists. Bootstrap errors are swallowed; same-shop re-login can leave the shop-id-dependent resume effect unchanged. |
| W4 acknowledgement-only deletion | PASS inside queue; **FAIL across file-store path** | Queue ack rules are tested; destination overwrite deletes/replaces unacknowledged content before any upload acknowledgement. |
| W4 retryable failure/backoff | **FAIL** | `drain()` waits for `clock.sleep`, then returns without scheduling the next attempt. It neither returns promptly nor retries automatically when the backend recovers. Two probes fail independently. |
| W4 sequential/oldest-first upload | PARTIAL | One drain at a time works in unit tests. Sorting by sequence before creation time uploads today's seq 0 before yesterday's seq 4. |
| W4 conflict/permanent error/401 handling | PASS (unit), auth integration incomplete | Queue retains permanent/conflicting files and pauses for 401; full-app login/session handling has the gaps described below. |
| W4 corrupt sequence recovery | PASS (unit) | Tests verify recovery from queued seq 4 to next seq 5 and a warning. |
| W5 Process Now pending gate | PARTIAL | Logical info-toast/no-mutation path passes. Header button has no pending/disabled prop; BUG-B5-5 remains open. Failed unsent chunks are also excluded by `hasPending()`. |
| W5 FAILED/DONE/info tones and invalidation | PASS (unit) | Process helper tests verify honest tone and DONE invalidation; screen flows cannot be certified end-to-end. |
| W6 Today figures/empty rule/Review link/text colour | PASS (unit + source) | Existing Today tests cover zero/nonzero combinations; source uses dashboard facts and `color.text`. No invented ledger data was added. |
| W7 nearest Indic font and splash failure fallback | PASS (unit) | Existing font/root-layout tests pass. |
| W7 null amount/zero quantity/non-numeric confidence | PASS (unit) | Review/dialog/KhataLine tests pass; null remains “amount unclear”. |
| W7 login field error/language choice/shop storage | PASS (unit), auth flow incomplete | Form/language/store tests pass; native SecureStore has no web implementation, and the root auth gate does not react to login/logout/token expiry. |
| W7 foreground `/healthz` and mock banner | PASS (unit) | Root AppState invalidation and banner mock/fake rules pass. |
| R15–R19 design/i18n/reduced-motion | PARTIAL | Token, scale, shared translations and decorative parity tests pass. Static source still has hardcoded fixture/default labels; spinner pulses under reduced motion, so the literal no-movement rule is not fully satisfied. Full visual comparison is not certified. |
| W8 Android microphone/screenshots | **BLOCKED** | SDK command-line files exist under `/opt/homebrew/share/android-commandlinetools`; emulator/system-images directories do not. `ANDROID_HOME`/`ANDROID_SDK_ROOT` are unset. No SDK/emulator/system software was installed on the host. |
| iOS microphone/native build | **NOT VERIFIED** | `xcrun simctl list devices booted` shows no booted device. No native iOS build or recording was run. |

### Open defects and next implementation work

See the appended `qa/p4/report.md` section for numbered reproduction details. Highest priority is the **P1 cross-day overwrite**. Then fix the native recorder binding, web token/storage + multipart transport, reactive authentication, retry scheduling/order, and the missing Stored state. Connect recorder asynchronous errors to session state and wait for IndexedDB transaction completion before releasing temporary blobs.

The guide's opening claim that recording modules are absent is stale: W1–W7 code exists, but passing mocked tests did not establish that the real app works. The build and dependency upgrade are ready for review; **P4 is not ready to be marked QA passed**.

## Run on Android, iOS and web — 6 December 2026

Goal: the app runs as required on Android, iOS and web against the local stack. Nothing has been committed.

### Fixed (each has a test that fails without the fix)

| Area | Problem | Fix |
|---|---|---|
| Web launch | expo-router bundled `app/**/*.test.tsx` as routes; the app crashed with "expect is not defined" | Route tests moved to `__tests__/app/`; `routes-guard.test.ts` |
| Web login | SecureStore has no web implementation | `secretStorageFor`: AsyncStorage on web, SecureStore on native |
| Auth | One-shot gate; 401/logout did not route to Login | Reactive `AuthGate` + `authEvents` |
| Backend URL | One URL for all targets | Per-platform default: 10.0.2.2 / localhost / page host |
| Native recorder | Wrong expo-audio binding; iOS `wav` instead of `lpcm`; Android had no Opus | `AudioModule.AudioRecorder`; flat options; `patches/expo-audio+58.0.12.patch` |
| Android Opus | Patch ignored: Expo links expo-audio as a prebuilt AAR | `expo.autolinking.android.buildFromSource: ["expo-audio"]`; `native-patches.test.ts` |
| Native format | Options passed to `prepareToRecordAsync` were re-flattened by expo-audio's JS shim; Android wrote 3GP/AMR | Options go to the constructor only |
| Native upload | `expo/fetch` (SDK 58 global fetch) rejects `{uri}` FormData parts ("Unsupported FormDataPart implementation") | Bytes on every platform; native part exposes `bytes()`; NETWORK errors keep their cause |
| Device id | Every install sent `mobile-1` with its own seq counter → 409 CHUNK_CONFLICT | Per-install stored id `mobile-1-<platform>-<hex>` unless `EXPO_PUBLIC_GALLA_DEVICE_ID` is set |
| Queue | No retry scheduling; seq-before-date order; overwrites; no Stored state; IDB commit not awaited; recorder errors not surfaced | `scheduleRetry`, startedAt ordering, unique file names + overwrite refusal, `onUploaded` Stored rows, `oncomplete`, `setErrorHandler` |
| Docker | Generated `android/`/`ios/` (2.7 GB) sent as build context | `.dockerignore` |

### Verified by hand

- **Web** (Chrome, localhost:8081): login, Today, real microphone recording stored as WebM; fixture stored; with the backend disk full the chunk stayed queued and uploaded on its own once space returned.
- **Android** (API 35 arm64 emulator, dev build): login, Today, mic permission prompt, recording, backend stored `chunk-110.webm` (EBML header, `OpusHead`).
- **iOS** (iPhone 17 simulator, dev build): builds, installs, Login renders. Recording not driven: this Xcode 27.2 has no Simulator window to tap in, and Metro's inspector refused a scripted debugger session.

### Gates

`docker compose --profile test run --rm mobile-test`: exit 0, 36 suites / 390 tests, src/lib lines 92%. `docker build --target web -t galla-mobile-web ./mobile`: exit 0.

### Still open

iOS recording end-to-end (WAV upload); §10 screenshot sets; Review/Dues E2E comparison; BUG-B5-5 visual disabled state; two Android emulator test chunks from before the device-id fix remain as failed CHUNK_CONFLICT rows on that emulator.
