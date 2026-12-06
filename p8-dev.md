# P8 hand-off — mobile "Continue with Google" (execution-plan v3 §6, P8)

Branch `p8-mobile-google` (from main `a2ad3df`), 6 Dec 2026. Not committed. Only `mobile/` changed.

## What changed

| Area | Change |
|---|---|
| Sign-in | `src/features/auth/identity/identity.ts`: one `IdentitySignIn` per platform (`Platform.OS`). **Web:** Firebase JS popup (`prompt: select_account`). **Android/iOS:** `@react-native-google-signin/google-signin` 17.0.0 → Google ID token → Firebase `signInWithCredential` (in-memory auth, nothing persisted). **Native + local emulator:** no Google; signs in with the emulator's fake credential for `EXPO_PUBLIC_DEV_GOOGLE_EMAIL` (default `dev-owner@example.test`, same account as `scripts/dev-signup.sh`). Firebase 13.4.0; both SDKs load on first press. |
| Errors | `IdentityError` codes CANCELLED (shown as nothing), POPUP_BLOCKED, PLAY_SERVICES (Android: Play services missing/old), NOT_CONFIGURED (also a missing web client id or a Google reply without an ID token), NETWORK, FAILED. SDK text never shown. |
| Login screen | `app/login.tsx`: the password form is gone; **Continue with Google** (`GoogleButton`, `src/design/GoogleLogo.tsx`) + "New here?" note. `NEEDS_REGISTRATION` → `RegisterShopForm` (shop name, owner prefilled, language bn/hi/en, timezone default `Asia/Kolkata`; same rules and texts as the dashboard). On success the shop is persisted (`shopStore`), the shop language applied only if the user has not chosen one, then `/(shop)` opens. Back = sign out of Google. |
| Session | `IdentityProvider` in `app/_layout.tsx` (between Language and Session); `logout` also signs out of Firebase and Google (not awaited). |
| API | `ApiClient.login` → `signInWithGoogle(idToken)` (stores the token only on `SIGNED_IN`) and `registerShop(idToken, input)`; no auth header on either. `operations.ts`: `login` removed; examples 14/15 verbatim. |
| Config | `app.config.ts` `extra.identity` from `EXPO_PUBLIC_FIREBASE_API_KEY` / `_AUTH_DOMAIN` / `_PROJECT_ID`, `EXPO_PUBLIC_IDENTITY_EMULATOR_URL`, `EXPO_PUBLIC_GOOGLE_WEB_CLIENT_ID`, `EXPO_PUBLIC_GOOGLE_IOS_URL_SCHEME`, `EXPO_PUBLIC_DEV_GOOGLE_EMAIL`. The Google Sign-In config plugin is added only when the iOS URL scheme is set (without it the plugin demands Firebase config files). `.env.example` updated. |
| i18n | 7 password-form keys removed; 15 keys copied **verbatim** from the dashboard (P7) in en/bn/hi, plus mobile-only `login.playServices`. Hindi `login.network` now the Hindi text the dashboard uses (was English). |
| Docs | `mobile/README.md`: "Sign-in with Google" (per-platform setup, emulator, status); seed login removed. |

## Tests

New: `src/features/auth/identity/identity.test.ts` (18: web → popup and never the native module;
android/ios → native → Firebase credential, Play-services check only on Android, in-memory auth;
emulator path; NOT_CONFIGURED without settings / web client id / ID token; cancel (both forms);
PLAY_SERVICES; code mapping without SDK text; sign-out of both, never throws; dev-signup subject rule).
`__tests__/app/login.w7.test.tsx` rewritten (17: only Google offered, SIGNED_IN persists the shop,
cancel shows nothing, Play-services text in Bengali, server errors + Google sign-out, double tap,
logout signs out of Google, set-up form prefill / trimmed input / persisted new shop / validation /
server errors / back). `src/lib/api.test.ts`: token stored only on SIGNED_IN, nothing on
NEEDS_REGISTRATION, reply without a token refused, registerShop sends its input.

Re-pointed (no assertion loosened): `b3-fix.test.tsx` language-default tests sign in with Google
(same assertions); `i18n.test.ts` spot check now `login.google`; `qa-b2.test.ts` exact key count
248 → 257 (−7 + 16), still an exact match.

## Gate results (6 Dec 2026)

| Gate | Result |
|---|---|
| `docker compose --profile test run --rm mobile-test` (Jest + coverage, ESLint, tsc) | 37 suites, **427 passed**; lint and typecheck clean |
| Prettier on changed files | clean |
| Parity tests against P7's `frontend/` | 56 passed (both branches merge cleanly for parity) |
| `npx expo export -p web` with the emulator URL | passed; login screen renders with Continue with Google |

## Not verified (open)

- **Native Google sign-in on a device/emulator:** needs the OAuth clients (execution-plan §5 U4 web
  client, U5 Android client with the debug SHA-1 and iOS client), a new dev build (`expo run:android` /
  `expo run:ios`), and is only meaningful against the cloud API (P10b).
- **The web popup end to end:** the popup window cannot be driven by the browser automation; the same
  flow was driven by script for the dashboard in P7.
- The emulator path on native signs in as one configured email (no account picker) — local only.

## Follow-up fixes (6 Dec 2026)

- **No default shop.** `config.shopId` / `EXPO_PUBLIC_GALLA_SHOP_ID` (default `"shop-1"`) removed
  (`app.config.ts`, `src/lib/config.ts`, `.env.example`, README). Today, Review and Dues ask for
  nothing without a signed-in shop (`enabled: shopId !== ""`); Process Now does nothing without one.
  The recorder stamps a chunk with the signed-in shop or, after a sign-out, the last one seen; with
  no shop ever signed in the chunk is refused and nothing is queued (`fallbackShopId` dep removed).
  `SessionProvider` takes an optional `initialShop` (tests).
  Tests: `useRecorderSession.test.ts` "recorder session: chunk shop" (2), `today.test.tsx` "Today
  without a signed-in shop"; `config.test.ts` now asserts there is no `shopId`. Re-pointed: Today /
  Review / b3-fix screen tests start with a signed-in `shop-1` (assertions unchanged); recorder
  test harnesses drop `fallbackShopId`.
- **Contract example 02** (`login`) now lists only `agent` as consumer (example JSON +
  `docs/api-contract.md` §11.1 row): neither the dashboard (P7) nor mobile uses password login.
  Backend contract tests and the mobile contract guard pass.

## Start-up splash (6 Dec 2026)

- Red full-screen splash with the logo (`src/design/AppMark.tsx`: ledger book with spine, bookmark
  and waveform, palette colours only), the English wordmark "Voice Book Keeper"
  (`src/components/ui/AppLogo.tsx`), the translated tagline and an animated waveform
  (`src/features/auth/Splash.tsx`). Screen readers hear "Checking your sign-in…"
  (`splash.checking`, en/bn/hi).
- `AuthGate` shows it at start while it restores the session (stored token + saved shop) and routes
  underneath: signed out → Login, signed in → shop tabs. It stays at least `motion.loopPulse`
  (1.2 s), then fades (no fade under reduced motion) and never returns, also not after logout.
  `<AuthGate />` now sits after `<Stack />` in `app/_layout.tsx` so the overlay is on top.
- Native start screen: `expo-splash-screen` plugin background set to the same red (hex in
  `app.config.ts`, kept equal to `color.binding` by a test); needs a new dev build on phones.
- Tests: `AuthGate start splash` (5) and `Splash` (4) in `src/features/auth/`; existing AuthGate
  tests pass `minSplashMs={0}` (assertions unchanged); `qa-b2` exact key count 257 → 258.
- Checked on the web export: splash, then Login. Not yet seen on Android/iOS.

## Final gates (6 Dec 2026)

`docker compose --profile test run --build --rm mobile-test`: 38 suites, **439 passed**, lint and
typecheck clean; Prettier clean on changed files; `npx expo export -p web` passes.

## Notes

- Docker ran out of disk during the gate; unused build cache (4.2 GB) was pruned. No images or volumes removed.
- The backend token check is on branch `p6-session-check`; mobile already signs out on
  `UNAUTHENTICATED` (`authEvents`), so removed accounts/shops now return to Login.
