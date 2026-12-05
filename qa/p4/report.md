# P4 QA Report — Batch B1 (Scaffold + design system)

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
