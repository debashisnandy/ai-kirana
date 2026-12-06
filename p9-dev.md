# P9 hand-off — Terraform: Identity Platform, agent account, no default login

Branch `p9-infra-identity`, 6 Dec 2026. Only `deploy/` changed. Offline work: nothing was applied
and no cloud API was called (Terraform tests use the mocked Google provider).

## What changed

| Area | Change |
|---|---|
| Bootstrap | Enables `identitytoolkit.googleapis.com` and `apikeys.googleapis.com`. |
| New module `identity_platform` | `google_identity_platform_config` (authorized domains `localhost`, `galla-web-<number>.<region>.run.app`, `<project>.firebaseapp.com`; no duplicate emails); `google_identity_platform_default_supported_idp_config` `google.com` with the OAuth web client (skipped while `google_oauth_client_id` is empty; a client id without its secret stops the plan); browser API key `galla-web-identity` restricted to `identitytoolkit.googleapis.com` and the referrers `https://<web host>/*`, `https://<project>.firebaseapp.com/*`, `http://localhost/*`. Outputs `api_key` (public), `auth_domain`, `google_sign_in_enabled`. |
| `envs/demo` | Identity Platform is part of the base infra (`make infra`), because the web build needs its key. `galla-api` gets `IDENTITY_PROJECT_ID`, and with a shop `AGENT_EMAIL`, `AGENT_SHOP_ID` and `AGENT_PASSWORD` (secret env from `galla-agent-password`; galla-api becomes accessor of that secret only then). `shop_id` empty (new default) → no agent account, no Agent Engine, no Gemini Enterprise registration. `agent_email` has no default. `agent_password` ≥ 20 characters (backend rule). New outputs `firebase_api_key`, `firebase_auth_domain`, `google_sign_in_enabled`; `agent_email` output is empty without a shop. |
| `cloudbuild.yaml` | New substitutions `_FIREBASE_API_KEY`, `_FIREBASE_AUTH_DOMAIN` (validated in the first step) → web build args `VITE_FIREBASE_API_KEY`, `VITE_FIREBASE_AUTH_DOMAIN`, `VITE_FIREBASE_PROJECT_ID=$PROJECT_ID`. |
| `Makefile` | `infra` also targets `module.identity_platform`; `images` reads the two Terraform outputs and passes them to Cloud Build. |
| `smoke.sh` | No default email or shop. Always: no token → `UNAUTHENTICATED`; `signInWithGoogle(idToken:"bad")` → `UNAUTHENTICATED`; the pre-v3 published demo login → `UNAUTHENTICATED`. With the agent's email, shop and password: read own shop, other shop `FORBIDDEN`, `triggerProcessing` (date 2000-01-01) `FORBIDDEN`. |
| `check.sh` | New step "no default login (v3)": the old demo address may appear in `deploy/` only on the smoke line tagged `legacy-login-check`; `agent_email` must have no default. |
| Docs | `terraform.tfvars.example` (`agent_email = "agent@galla.app"`, `shop_id = ""`, `google_oauth_client_id`, GE app `build-with-gemini_1796533046641` / `global` in comments), `deploy/terraform/README.md`. The old demo address is gone from Terraform files and module tests (`agent@example.test`). |

## New variables (`envs/demo`)

| Variable | Default | Notes |
|---|---|---|
| `google_oauth_client_id` | `""` | OAuth **web** client id (§5 U4). Empty: Identity Platform without the Google provider. |
| `google_oauth_client_secret` | `""` (sensitive) | `TF_VAR_google_oauth_client_secret`, from the Keychain. Required when the client id is set. |
| `agent_email` | none (required) | e.g. `agent@galla.app`. |
| `shop_id` | `""` | Owner's shop id from Settings after Google sign-up; empty = no agent yet. |
| `agent_password` | — | now ≥ 20 characters. |

## Tests

New: `modules/identity_platform/tests/identity_platform.tftest.hcl` (7: config without client, Google
provider with client id, key restricted to identitytoolkit + web hosts, client id needs secret, bad
client id, domain with scheme, wildcard referrer). `envs/demo/tests/demo.tftest.hcl`:
`identity_platform_in_base_infra`, `google_provider_with_client_id`, `api_gets_agent_account_with_shop`
(env names, `AGENT_PASSWORD` from Secret Manager, readers of the agent password = agent + api),
`no_agent_without_shop` (no engine/registration, no `AGENT_*`, api cannot read the password),
`rejects_password_under_20`. Bootstrap tests include the two new APIs (exact set kept).

Re-pointed (no assertion loosened): every `envs/demo` test file sets `agent_email` (no default) and
`shop_id`; `demo-pass-1234` → 20+ characters; `env_n04_ok_8` → 8 characters now refused, plus 19
refused / 20 accepted; `env_n07_1` (empty shop id) → now valid and skips the agent; agent module
tests use `agent@example.test`. New names-only outputs for tests: `cloud_run.env_names`,
`cloud_run.secret_env_names`, `secrets.agent_password_readers`.

## Gate (6 Dec 2026)

`deploy/check.sh` in Docker (terraform latest, tflint 0.66.0, shellcheck 0.11.0, python3 + PyYAML;
image built from `hashicorp/terraform` + `tflint`): **all checks passed** — fmt, validate ×10,
`terraform test` 231 passed (bootstrap 23, envs/demo 73, agent_engine 22, artifact_registry 11,
cloud_run 28, gemini_enterprise 26, iam 12, identity_platform 7, secrets 13, storage 16), tflint,
no default login, `bash -n`, shellcheck, cloudbuild structure.

Not verified (needs the cloud, P10): the real Identity Platform API behaviour (first enable can take
minutes; the project may need the Identity Platform terms accepted once in the console), the API
key's referrer list with the real web host, and the Google provider with the real OAuth client.

## Commands for P10

Secrets come from the Keychain (§5 U2, U4); every apply asks first (U6, no `AUTO_APPROVE`).
`deploy/terraform/envs/demo/terraform.tfvars` (git-ignored):

```hcl
project_id                 = "build-with-gemini-516904"
region                     = "asia-south1"
agent_email                = "agent@galla.app"
shop_id                    = ""                                  # set after U7, then deploy again
google_oauth_client_id     = "<U4 web client id>"
gemini_enterprise_app_id   = "build-with-gemini_1796533046641"
gemini_enterprise_location = "global"
```

```bash
export PATH="$HOME/google-cloud-sdk/bin:$PATH"
export TF_VAR_agent_password="$(security find-generic-password -s galla-agent-password -w)"
export TF_VAR_google_oauth_client_secret="$(security find-generic-password -s galla-oauth-client-secret -w)"
P=build-with-gemini-516904
make -C deploy bootstrap PROJECT=$P     # P10a: APIs (incl. identitytoolkit, apikeys) + state bucket
make -C deploy infra PROJECT=$P         # P10a: accounts, repo, buckets, secrets, Identity Platform
make -C deploy images PROJECT=$P        # P10b: Cloud Build with the sign-in key baked into galla-web
make -C deploy deploy PROJECT=$P        # P10b: galla-api, galla-web (no agent while shop_id = "")
make -C deploy smoke PROJECT=$P         # agent checks skip until shop_id is set
# after U7 (owner signs up, copies the shop id): set shop_id in terraform.tfvars, then
make -C deploy deploy smoke PROJECT=$P  # adds the agent account, Agent Engine, registration
```

## Cost and pause plan

This Terraform creates **no GKE cluster** (GKE appears only in the post-deadline backlog of the
plan). If a cluster exists in the project from somewhere else, list it first (read-only):
`gcloud container clusters list --project build-with-gemini-516904`.

What can bill once P10 is applied:

| Resource | Bills while idle? | How to stop it |
|---|---|---|
| Agent Engine (`min_instances = 1`) | **Yes**: one instance kept warm all the time | Pause level 1 or 2 |
| Cloud Run `galla-api`, `galla-web` (`min_instances = 0`) | No compute while idle (scales to zero) | Level 2 |
| Gemini Enterprise app licences | **Yes**: per seat per month, bought in the console | Console only (not Terraform) |
| Gemini API calls | Only per request | Stop using the app |
| Identity Platform | Free tier covers the demo | — |
| Buckets, images, secrets, state | Cents per month | Level 2 (data and state buckets are kept on purpose) |

Pause levels (each one is a "dangerous operation": it will be announced and needs your approval):

1. **Pause the agent only** — set `shop_id = ""` and run `make -C deploy deploy PROJECT=$P`.
   Destroys Agent Engine (the only idle compute) and removes the agent account from galla-api;
   the dashboard keeps working. The Gemini Enterprise registration must be deleted in the console.
   Resume: set `shop_id` again and `make deploy`.
2. **Stop everything, keep the data** — `make -C deploy cloud-down PROJECT=$P`. Destroys services,
   agent, secrets, service accounts, repository (images) and the API key; keeps the data bucket
   (taken out of the state), the state bucket and the APIs. Identity Platform itself stays enabled
   (it cannot be turned off; it costs nothing while unused). Owners' Google accounts
   stay in Identity Platform. Resume: first re-attach the kept bucket —
   `terraform -chdir=deploy/terraform/envs/demo import module.storage.google_storage_bucket.data build-with-gemini-516904-galla-data`
   — then `make -C deploy cloud-up PROJECT=$P`. A new JWT secret is generated, so everyone signs in
   again.
3. **Hard stop of all billing** — Console → Billing → *Account management* → unlink the project
   (or `gcloud billing projects unlink build-with-gemini-516904`). Every paid service stops at
   once. Risk: Google may delete resources of a project left without billing; re-link to resume.
   Use only if levels 1–2 are not enough.

Recommended guard (not built, needs your billing account id and decision): a budget with email
alerts at 50 / 90 / 100 % (Console → Billing → Budgets & alerts). A budget alerts; it does not stop
spending by itself.
