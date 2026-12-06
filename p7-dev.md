# P7 hand-off — dashboard "Continue with Google" (execution-plan v3 §6, P7)

Branch `p7-dashboard-google` (from main `a2ad3df`), 6 Dec 2026. Not committed.

## What changed

| Area | Change |
|---|---|
| Login | Email/password form and its operation removed. The login page has one **Continue with Google** button (Firebase JS SDK 13.4.0, popup, `prompt: select_account`), loaded lazily on first press. `features/auth/api/login.ts` deleted. |
| Set up your shop | `signInWithGoogle` → `NEEDS_REGISTRATION` shows `RegisterShopForm`: shop name, owner name (prefilled from Google), language (bn-IN / hi-IN / en-IN), timezone (default `Asia/Kolkata`). Required, ≤ 80 characters (code points), zone checked with `Intl`; first wrong field focused. `registerShop` → session stored, UI language set to the shop's, new shop opens. "Use another Google account" goes back and signs out of Google. |
| Errors | Closed popup → nothing shown. Popup blocked, not configured, network, refused token, other failures each have their own translated text. Firebase's own text is never shown (it can name the project). A server refusal also ends the Google session. |
| Logout | Also signs out of Firebase/Google (`session-provider.tsx`, never blocks logout). |
| Refused session | Any query or mutation answered `UNAUTHENTICATED` (or HTTP 401) while signed in signs the owner out (and out of Google) and shows sign-in, instead of an error on every page (`endsSession` in `session-provider.tsx`). Needed for the backend follow-up below: removed accounts and shops now end sessions at once. |
| Settings | Read-only **Shop ID** with a Copy button (clipboard + toast; failure text tells the owner to copy by hand), for setting up the Galla agent (`AGENT_SHOP_ID`). |
| Operations | `login` removed; `signInWithGoogle` and `registerShop` added with the exact text of contract examples 14 and 15. |
| i18n | Old login keys removed from all 12 dictionaries; `login.google` in all 12; the sign-in, set-up and shop-ID keys in en/bn/hi (the shipped set). Hindi `login.network` added. |
| Config | `VITE_FIREBASE_API_KEY`, `VITE_FIREBASE_AUTH_DOMAIN`, `VITE_FIREBASE_PROJECT_ID`, `VITE_IDENTITY_EMULATOR_URL` (build args in `Dockerfile` and `docker-compose.yml`; `.env.example`; `vite-env.d.ts`). With only the emulator URL set, local placeholders and project `demo-galla` are used. |
| Docs | `frontend/README.md`: sign-in section; demo login removed. `index.html` title "Voice Book Keeper". |

New files: `src/lib/identity/{identity,firebase-identity,identity-context}.ts`,
`src/features/auth/api/google-sign-in.ts`, `src/features/auth/components/{sign-in-panel,register-shop-form}.tsx`
(+ scss), `src/components/google-button/` (+ `public/google-g.svg`), `src/lib/timezone.ts` (moved
`checkedZone` out of settings), `src/testing/fake-identity.ts`.

## Tests

New: `src/lib/identity/identity.test.ts` (config, error mapping, Firebase identity against a fake SDK:
app reuse, emulator connection, retry after a failed load, sign-out never rejects). Rewritten
`login.test.tsx` (Google flow, cancel, every error text, double press, registration: prefill,
validation, trimmed input, server errors, back). `app.test.tsx`: after registration pages use the
new shop id; logout signs out of Google. `settings.test.tsx`: shop id shown, copy success and
failure. `operations.test.ts`: new variable names, no password login. `i18n.test.ts`: `login.google`
spot check, no password text left, full bn/hi coverage of the new keys.

Refused session: `session.test.tsx` "refused session" (query UNAUTHENTICATED and mutation 401 sign
out; FORBIDDEN / NETWORK / NOT_FOUND / BAD_USER_INPUT keep the session; a refused sign-in while
signed out changes nothing) and `app.test.tsx` "a refused session returns to sign-in". All three
sign-out cases fail without the change.

Re-pointed (no assertion loosened): every test that signed in through the password form now presses
"Continue with Google" with a fake identity (`testing/fake-identity.ts`, reset after each test);
`mock-gql.ts` can return GraphQL error codes.

## Gate results (6 Dec 2026)

| Gate | Result |
|---|---|
| `docker compose --profile test run --build --rm frontend-test` | 59 files, **790 passed** |
| `npm run build` (`tsc -b` + vite) | passed |
| `npm run format:check` | passed |
| Mobile parity tests (`parity`, `qa-b2`, `i18n`) run against this branch's `frontend/` with P8's `mobile/` | 56 passed (the two branches merge without breaking parity) |
| Local stack (`docker compose -p vbk-p7 up`: backend, identity emulator, fake Gemini, frontend) | Login page shows only Continue with Google; a shop registered through the emulator (`scripts/dev-signup.sh`) opens empty Today; Settings shows its Shop ID; logout clears token + shop and returns to the Google button |

## Deviations from the plan

- `docker-compose.yml` (repo root) was edited: the frontend service needs the four `VITE_*` build args.
  Nothing else outside `frontend/` changed.
- The Google popup was **not driven end to end by automation**: it opens a separate window that the
  browser automation cannot control. The steps after it (signInWithGoogle / registerShop / session)
  were driven against the local stack by script, and the popup path is covered by unit tests.
- No new design tokens: the Google button uses the existing `--color-surface-raised`, `--color-text`
  and `--color-text-muted`. Adding tokens would break the mobile parity tests (18 hex / 24 semantic).

## Findings (fixed, 6 Dec 2026)

1. **Backend: tokens outlived their account.** A token for a deleted shop/user or a removed agent
   account kept working for up to 7 days. Fixed on branch `p6-session-check` (see `p6-dev.md`,
   "Follow-up"); the dashboard side (sign out on a refused session) is on this branch.
2. **Contract example 02** listed the dashboard and mobile as consumers of password login. Now
   `agent` only (example JSON + `docs/api-contract.md` §11.1), on branch `p8-mobile-google`.
