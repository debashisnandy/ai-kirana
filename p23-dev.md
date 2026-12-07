# P23: Landing page, `/auth` and `/dashboard` — Dev Notes

## Bundle sizes (entry chunk `dist/assets/index-*.js`)

| Stage | Entry chunk | Raw bytes | Gzip | Firebase in entry? |
|---|---|---|---|---|
| Before Phase 1 (baseline) | `index--9dw55h9.js` | 462,557 B (462.56 kB) | 139.19 kB | Yes (referenced via `firebase-identity.ts`) |
| After Phase 1 (path router + lazy split) | `index-CaaJwVcw.js` | 313,890 B (313.89 kB) | 93.10 kB | No (`! grep -l "firebase"` passed) |
| After Phase 3 (full 12-lang landing UI) | `index-BfjHG97c.js` | 435,357 B (435.36 kB) | 120.75 kB | No (`! grep -l "firebase"` passed) |

## Code splitting notes (1.9)

- `LanguageProvider` lives eagerly in `frontend/src/app/index.tsx` so language selection persists seamlessly across `/`, `/auth`, `/dashboard*`, and `not-found`.
- `AppRouter` (`frontend/src/app/router.tsx`) renders `LandingRoute` and `NotFoundRoute` eagerly and lazy-loads `AppWorkspace` (`frontend/src/app/workspace.tsx`) for `/auth`, `/dashboard*`, and DEV `#/ui`.
- `AppWorkspace` mounts `AppProvider` (`QueryClientProvider`, `ToastProvider`, `IdentityContext` with `createFirebaseIdentity`, `SessionProvider`) and `DashboardRouter`, which lazy-loads `AuthRoute`, `AppShell`, `ProcessNowButton`, `UiGalleryRoute`, and all 10 dashboard pages.
- Result: neither Firebase nor `@tanstack/react-query` nor any dashboard page enters the landing entry chunk.

## Plan vs codebase differences (§0.3)

1. **Docker mount for frontend tests:** The §8.1 snippet mounts `-v "$PWD/frontend:/app"`, but existing v4 fixture tests (`src/testing/v4-example.ts`) read `../backend/internal/contract/v4/examples/*.json`. Mounting `-v "$PWD:/repo" -w /repo/frontend` (or using `docker compose --profile test run --rm frontend-test` which mounts `/contract-v4`) allows all v4 fixture tests to resolve.
2. **`architecture.ts` rule on `main.tsx`:** `main` may only import `app` and `design` (not `lib`). Added `frontend/src/app/legacy-redirect.ts` (`redirectLegacyHash()`) and invoked it from `main.tsx` before `createRoot`.
3. **Not-found `document.title` key:** §4 specifies `"Page not found · Galla AI"` from i18n, while §5.2 lists `auth.meta.title` and `common.pageTitle` without a dedicated not-found title key. Added `notFound.meta.title` alongside `auth.meta.title` across all 12 languages in `landing-copy.ts`.
4. **`@resvg/resvg-js-cli@2` npm package:** That CLI package name does not exist on npm (`ETARGET`). Used `@resvg/resvg-js@2` (the official resvg Node library) inside `node:20-alpine` in Docker with `ttf-dejavu` to render `og-image.png` (1200×630), and decoded `qr-m-galla-ai-in.svg` in Docker via `@resvg/resvg-js@2` + `jsqr@1.4.0` (`QR_DECODED: https://m.galla-ai.in`).
5. **`frontend-test` Docker Compose mount for `AppMark` parity:** `docker-compose.yml` mounts only `/contract-v4` (not `mobile/`) into `frontend-test`. `app-mark.test.tsx` reads `../mobile/src/design/AppMark.tsx` when present (full-repo Docker run) and always asserts the exact viewBox (`0 0 120 120`) and bar heights (`[14, 30, 44, 24, 36, 18]`) so Cloud Build's `frontend-test` stays green without modifying `docker-compose.yml`.

## Gate runs

- **Baseline (2026-12-07):** `docker run --rm -v "$PWD:/repo" -w /repo/frontend node:20-alpine sh -c "npm test && npm run build && npm run format:check && ls -l dist/assets/*.js"` — 60 test files, 842 tests passed; build & Prettier green; entry chunk 462,557 B.
- **Gate 1 (2026-12-07):** `docker run --rm -v "$PWD:/repo" -w /repo/frontend node:20-alpine sh -c 'npm run format && npm test && npm run build && npm run format:check && f=$(ls dist/assets/index-*.js) && ! grep -l "firebase" $f && ls -l dist/assets/*.js'` — 61 test files, 902 tests passed; build & Prettier green; entry chunk 313,890 B with no Firebase references.
- **Gate 2 (2026-12-07):** `docker run --rm -v "$PWD:/repo" -w /repo/frontend node:20-alpine sh -c 'npm run format && npm test && npm run build && npm run format:check && f=$(ls dist/assets/index-*.js) && ! grep -l "firebase" $f && ls -l dist/assets/index-*.js'` — 62 test files, 908 tests passed (including all 5 `landing-copy.test.ts` checks across 12 languages); build & Prettier green; entry chunk 409,601 B (gzip 112.95 kB) with no Firebase references. Manual transliteration check across all 11 Indic translations confirmed zero technology terms or transliterations (no Gemini/Google/Cloud/etc.).
- **Gate 3 (2026-12-07):**
  - Full-repo Docker gate: 65 test files, 950 tests passed (including `landing.test.tsx`, `not-found.test.tsx`, `app-mark.test.tsx` with live `mobile/src/design/AppMark.tsx` parity, `tokens.test.ts` 151 tests, `architecture.test.ts` 243 tests); build & Prettier green; entry chunk `index-BfjHG97c.js` 435,357 B (gzip 120.75 kB), zero Firebase references.
  - Cloud Build `frontend-test` target (`docker compose --profile test run --rm --build frontend-test`): 65 test files, 950 tests passed.
  - QR verification in Docker (`@resvg/resvg-js@2` + `jsqr@1.4.0`): `QR_DECODED: https://m.galla-ai.in`.
  - Local visual & keyboard check (§8.4) against `http://localhost:5173` in headless Chrome across 360, 768, 1280 px × `en-IN`, `hi-IN`, `bn-IN`, `ta-IN`: zero horizontal overflow on all 12 combos, full-width CTAs on 360 px, QR hidden at 360 px and visible at 768/1280 px, mobile menu dialog opens/closes on Escape restoring focus, sequential Tab order verified, `/dashboard/reports` → `/auth?next=%2Fdashboard%2Freports`, `/#/khata` → `/auth?next=%2Fdashboard%2Fkhata`, `/nope` → Not Found. Stopped stack with `docker compose down`.
- **Phase 4 (2026-12-07):**
  - Updated `deploy/skaffold.yaml` (staging & prod verify curls for `/auth` and `/dashboard`) and `deploy/k8s_hosts.py` (`smoke()` emits `/`, `/auth`, `/dashboard` for sslip and domain web/www hosts).
  - `deploy/smoke.sh` only checks HTTP 200 + `<html` on `/`; `bash -n deploy/smoke.sh` passed.
  - Python verification of `k8s_hosts.smoke` passed for staging and prod.
  - `make -C deploy k8s-check`: passed (render staging 53 objects, prod 56 objects, kubeconform 109/109 valid, conftest 22/22 passed).
- **Mobile parity check (2026-12-07):** `docker compose --profile test run --rm mobile-test` — 38 suites, 453 tests passed, eslint & typecheck green.
- **Independent QA Agent Verification (2026-12-07):** **PASS** (0 Critical, 0 Major defects). Independently verified scope/rules, 100% character-for-character English copy parity against §5.2, all 11 Indic translations (zero tech words/transliterations), full Docker frontend gate (65/65 files, 950/950 tests, build, Prettier, zero `firebase` or `QueryClient` in entry chunk `index-BfjHG97c.js`), `docker compose --profile test run --rm frontend-test`, QR decode (`https://m.galla-ai.in`), OG image (`1200×630`), `make -C deploy k8s-check`, and rendered screenshots.

## Visual check screenshots (session scratch folder)

- `/Users/debashis/.gemini/antigravity-cli/brain/b7d2c698-db64-446a-b9bf-7fa66be478b3/scratch/screenshots/landing-{en-IN,hi-IN,bn-IN,ta-IN}-{360,768,1280}px.png` (12 screenshots)
- `/Users/debashis/.gemini/antigravity-cli/brain/b7d2c698-db64-446a-b9bf-7fa66be478b3/scratch/screenshots/landing-mobile-menu-360px.png`
- `/Users/debashis/.gemini/antigravity-cli/brain/b7d2c698-db64-446a-b9bf-7fa66be478b3/scratch/screenshots/not-found-1280px.png`
