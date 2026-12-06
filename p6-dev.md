# P6 hand-off — backend accounts (execution-plan v3 §6, P6)

Branch `p6-backend-accounts`, 6 Dec 2026. Not committed.

## What changed

| Area | Change |
|---|---|
| Default account | Removed. The store starts empty; no `SeedDemo` in production. A persisted pre-v3 store loses the old default login at start-up (`RemoveLegacyDefaultAccounts`, matched by hash, no password literal in code). |
| Agent account | `EnsureAgent` creates/updates/removes the read-only service account from `AGENT_EMAIL` / `AGENT_PASSWORD` (≥ 20 chars) / `AGENT_SHOP_ID`. Removed when unset (revocation), not created for a missing shop or over an owner's email. Logged as a status word only. |
| Roles | JWT `role` claim (`OWNER` / `AGENT`; missing = OWNER for old tokens). `AGENT` gets `FORBIDDEN` on every mutation and on `/api/upload/chunk`; reads only its own shop. `me.role` added. |
| Passwords | PBKDF2-HMAC-SHA256, 600,000 iterations, salted. Legacy SHA-256 hashes accepted once and re-hashed on login. Owners have no password; their login fails with the same message as a wrong password. |
| Google sign-in | `internal/identity`: verifies Identity Platform ID tokens (RS256, securetoken JWKS with cache + refetch limit; iss/aud/exp/iat/auth_time/sub/email_verified/`google.com`; 5 min skew). Emulator mode (unsigned tokens) only with `IDENTITY_EMULATOR_HOST`, refused on Cloud Run (`K_SERVICE`). |
| Resolvers | `signInWithGoogle(idToken)` → `SIGNED_IN` + session, or `NEEDS_REGISTRATION` (creates nothing; lookup by Google uid, never by email). `registerShop(idToken, input)` → new `shop-…` + OWNER + "Counter" device; idempotent per uid; input validated before anything is stored; refuses an email already used. |
| Nightly job | Runs for every shop in its own timezone (`NightlyDue`), once per shop-day; a shop first seen mid-day is not run for a day the service did not see end. |
| Contract | 02-login is now the agent login; new 14-sign-in-with-google, 15-register-shop; SDL (`Role`, `GoogleSignInStatus`, `GoogleSignInResult`, `RegisterShopInput`); docs §11.1 rows + §11.2 rule 10. |
| Local stack | `identity-emulator` service (Firebase Auth emulator, `dev/identity-emulator/`, firebase-tools 15.38.1 pinned, port 9099). Backend gets `IDENTITY_PROJECT_ID=demo-galla`, `IDENTITY_EMULATOR_HOST=identity-emulator:9099`, and optional `backend/.env` (git-ignored) for `AGENT_*`. |
| Dev sign-up | `scripts/dev-signup.sh <email> "<shop name>" [owner] [lang]` → prints the shop id; same email → same shop; refuses non-local URLs. |
| Agent | `.env.example` placeholders; `deploy_agent_engine.py --email` / `--shop-id` now required (no default account); integration tests read accounts from `GALLA_IT_*` env (`agent/tests/it_env.py`), owner setup via emulator sign-in. |
| Docs | Old login removed from `README.md`, `backend/README.md`, `start.js`. |

## New environment variables

Backend: `IDENTITY_PROJECT_ID` (defaults to `GOOGLE_CLOUD_PROJECT`), `IDENTITY_EMULATOR_HOST` (local only),
`AGENT_EMAIL`, `AGENT_PASSWORD`, `AGENT_SHOP_ID` (all three or none), `K_SERVICE` (set by Cloud Run).
Agent integration tests: `GALLA_IT_URL`, `GALLA_IT_EMULATOR`, `GALLA_IT_OWNER_EMAIL`, `GALLA_IT_SHOP_ID`,
`GALLA_IT_AGENT_EMAIL`, `GALLA_IT_AGENT_PASSWORD`.

## Tests

New: `backend/cmd/server/accounts_test.go` (`TestV3_*`: legacy account removed, empty store, EnsureAgent,
agent read-only incl. upload, login rules + rehash, signInWithGoogle, registerShop, NightlyDue,
ParseRegisterInput), `internal/auth/auth_v3_test.go`, `internal/identity/identity_test.go`,
`internal/config/config_v3_test.go`, `agent/tests/test_deploy.py::test_email_and_shop_have_no_default`,
`agent/tests/test_integration.py::test_backend_refuses_agent_writes_even_past_the_client_guard`.

Re-pointed (no assertion loosened): `contract_test.go` and `api_p2_qa_test.go` runners pre-run example 14
for the owner token (`prepareContractRun`); `contract_qa_test.go`, `contract_p2_qa_test.go`,
`contract_parity_qa_test.go` know examples 14/15; `config_qa_test.go` exact key list extended;
agent integration tests use env accounts instead of the old literal login; deploy tests pass the now-required flags.
Test-only seed: `backend/cmd/server/testseed_test.go` (`SeedDemo`, test identity signer).

Mutation check: removing the agent mutation guard or the upload guard in `main.go` makes
`TestV3_AgentIsReadOnly` fail (restored afterwards).

## Gate results (6 Dec 2026)

- `docker compose --profile test run --rm backend-test` (`-race -cover`): all packages ok.
  Coverage: identity 92.8 %, auth 94.9 %, config 100 %, cmd/server 83.8 %.
- `agent-test` (unit): 439 passed, 20 skipped (integration, need the live stack).
- Compose smoke (isolated project `galla-p6-smoke`, removed afterwards): old login → UNAUTHENTICATED;
  dev-signup creates a shop, repeat returns the same shop; agent account `created`, password not in
  logs; agent integration tests against the live stack: 15 passed.
- `grep -rn demo1234 backend agent start.js README.md`: only in `_test.go` files.

## Deviations from the plan

1. **PBKDF2 instead of bcrypt** — keeps the backend stdlib-only (the Dockerfile copies only `go.mod`, no `go.sum`/downloads). 600k iterations, OWASP 2023 level.
2. **Owner token in contract runs** — owners have no password, so the runners pre-run example 14; 02-login became the agent login rather than renumbering examples.
3. **02-login consumers unchanged** (dashboard, mobile, agent) until P7/P8 switch the clients to Google sign-in; mobile parity test stays green.
4. **Login for a user whose shop is missing** now returns `UNAUTHENTICATED` (was a broken session).
5. `deploy_agent_engine.py` `--email` / `--shop-id` became required (they defaulted to the removed account).

## Notes for the next phases

- P7/P8 (dashboard, mobile): replace password login with "Continue with Google" → `signInWithGoogle`, and on `NEEDS_REGISTRATION` show the register-shop form → `registerShop`. Locally use the emulator (`http://localhost:9099`, project `demo-galla`).
- Cloud: set `AGENT_*` on Cloud Run from Secret Manager (`galla-agent-password`), `IDENTITY_PROJECT_ID=build-with-gemini-516904`; never set `IDENTITY_EMULATOR_HOST` there (start-up refuses it).

## Follow-up: sessions end with the account (branch `p6-session-check`, 6 Dec 2026)

Found during P7: the backend checked a token's signature and expiry only, so a token for a removed
agent account or a deleted user/shop kept working for up to 7 days (an old `shop-1` token still
opened the dashboard). Now `App.auth` also requires the token's user to exist, to belong to the
token's shop with the token's role, and that shop to exist (`accountLive`, under the store's read
lock). Contract §11.2 rule 11 documents it.

- New test `TestV3_TokenNeedsLiveAccount`: agent removed, agent moved, owner deleted, shop deleted,
  role changed → GraphQL `UNAUTHENTICATED` and upload 401; signing in again with a stale token
  attached still works. All five revocation cases fail without the fix.
- Re-pointed fixtures (they signed tokens for users that never existed): `isolation_test.go` (adds
  shop-2's owner, tokens for `user-1`/`user-2`), `shopdata_test.go` (`u1` → `user-1`).
  Two expectations became stricter: a token for a shop that does not exist now gets
  `UNAUTHENTICATED` instead of `NOT_FOUND` (`TestTriggerProcessing_Validation`,
  `TestQA_P2_GQL_N03_ShopChecks` (b)); still no job or session is created.
- Gate: `docker compose --profile test run --build --rm backend-test` all packages pass; `gofmt -l`
  empty; `go vet` clean.
- Not covered: changing the agent password (`AGENT_PASSWORD`) does not end the agent's existing
  sessions (same user id). Remove the agent account (unset `AGENT_*`, restart) to revoke at once.
