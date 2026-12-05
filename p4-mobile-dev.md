# P4 Mobile — Dev Log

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
