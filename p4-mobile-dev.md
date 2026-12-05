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
