# Galla AI deployment (Lane B, execution-plan P5)

Terraform owns the infrastructure and the deployments; `deploy/Makefile` runs the steps in order.

```text
deploy/
├── Makefile            cloud-up · cloud-down · smoke · check
├── cloudbuild.yaml     tests → galla-api, galla-web images tagged with the commit
├── smoke.sh            read-only post-deploy checks (cloud or local stack)
├── check.sh            offline checks: fmt, validate, terraform test, tflint, scripts
└── terraform/
    ├── bootstrap/      APIs + state bucket (local state, once per project)
    ├── envs/demo/      the demo environment (GCS state)
    └── modules/        iam · artifact_registry · storage · secrets · identity_platform · cloud_run · agent_engine · gemini_enterprise
```

## What gets created (envs/demo)

| Module | Resources | Used by |
|---|---|---|
| `iam` | service accounts `galla-api`, `galla-web`, `galla-agent`, `galla-build`; Vertex AI User for api/agent; log writer for build; no project-wide storage role | everything below |
| `artifact_registry` | Docker repository `galla` in `asia-south1`; push only for `galla-build`; private bucket `<project>-galla-build` for uploaded sources, readable only by `galla-build` | Cloud Build, Cloud Run |
| `storage` | data bucket `<project>-galla-data`, private; `audio/` deleted after 30 days; object read/write for `galla-api` | galla-api (`DATA_DIR`) |
| `secrets` | `galla-jwt-secret` (generated), `galla-agent-password` (`TF_VAR_agent_password`); replicated only in `asia-south1` | galla-api, Agent Engine |
| `identity_platform` | Identity Platform config with Google OAuth and optional email/password. Client keys are restricted to Firebase Auth APIs. The browser key also restricts allowed referrers to `localhost`, the `galla-web` host and `<project>.firebaseapp.com`. | Google and judge sign-in (dashboard, mobile) |
| `cloud_run` ×2 | `galla-api` (max 1 instance, bucket mounted at `/app/data`, real Gemini in `asia-south1`), `galla-web` (static) | owner, mobile app, agent |
| `agent_engine` | reasoning engine running `galla_agent.agent:root_agent` from source; password from Secret Manager | Gemini Enterprise |
| `gemini_enterprise` | registration of the engine in an existing app (wraps `agent/deploy/register_gemini_enterprise.py`) | owner in Gemini Enterprise |

Services, the agent and the registration exist only when `image_tag` is set (step 4), so a plan
without a tag never deploys a missing image. The agent (Agent Engine, registration, and the
agent account in galla-api: `AGENT_EMAIL`, `AGENT_SHOP_ID`, `AGENT_PASSWORD`) also needs
`shop_id`: it stays off until the owner has signed up with Google and copied the shop id from
Settings (v3: there is no default account or shop).

## Run it (Stage 2)

Prerequisites: `terraform >= 1.9` (with `sh` and `find`: the plan checks that no packed agent file is a symlink, QA D-116), `gcloud` logged in (`gcloud auth login` and
`gcloud auth application-default login`), `python3`, `curl`, a project with billing.

```bash
cp deploy/terraform/envs/demo/terraform.tfvars.example deploy/terraform/envs/demo/terraform.tfvars  # edit
export TF_VAR_agent_password="$(security find-generic-password -s galla-agent-password -w)"   # ≥ 20 chars
export TF_VAR_google_oauth_client_secret="$(security find-generic-password -s galla-oauth-client-secret -w)"
make -C deploy cloud-up PROJECT=<project-id> # asks before each apply; AUTO_APPROVE=1 to skip
```

`agent_email` has no default (e.g. `agent@galla.app`): galla-api creates that read-only account
itself from `AGENT_EMAIL` / `AGENT_PASSWORD` / `AGENT_SHOP_ID` once `shop_id` is set. Leave
`shop_id = ""` for the first deploy, sign up with Google on the dashboard, then set `shop_id` and
run `make -C deploy deploy` again to add the agent.

### Judge sign-in

Create the judge user in Identity Platform using its admin console or Admin SDK. Set
`judge_identity_uid` and `judge_identity_email` to that account's UID and email. Keep the
generated password out of Terraform, Cloud Build, and app configuration. If the console
requires the provider to be enabled first, choose the UID in advance and use the Admin SDK
to create the account with that UID after `make -C deploy infra`.

The API gives the configured account its own persisted demo shop at startup. The dashboard
uses the existing `firebase_api_key` output. The Expo native build uses
`EXPO_PUBLIC_FIREBASE_NATIVE_API_KEY` from the `firebase_native_api_key` output. Leave both
judge variables empty to disable judge sign-in. Existing Google owner onboarding continues
alongside the configured judge sign-in.

To register in Gemini Enterprise, create the app in the console (it needs licences), set
`gemini_enterprise_app_id` in `terraform.tfvars`, and run `make -C deploy deploy PROJECT=...`.

Remove: `make -C deploy cloud-down PROJECT=...`. The data bucket is kept unless
`allow_data_loss = true`, the bootstrap (state bucket, APIs) is always kept, and the Gemini
Enterprise registration is removed in the console.

## Regions (ADR-002)

- `region` and `gemini_location` should be `asia-south1` (Mumbai). Another region is accepted,
  but every plan prints a warning (`Check block assertion failed … ADR-002`).
- `agent_engine_region` is empty (same as `region`) or a regional id; `global` is refused. A
  region outside Mumbai prints the same warning. The final choice is made in P9, when Agent
  Engine availability in `asia-south1` is confirmed, and recorded as an ADR-002 exception.
- The Gemini Enterprise app location is `global`, `us` or `eu` only: there is no Indian
  location, so registration metadata and the owner's chat leave India. This is a documented
  ADR-002 exception (Q-3); shop data stays in the Mumbai bucket.

## Rollouts

`galla-api` uses a file store with one writer. Its instance limit of 1 is set on the service
(all revisions together) as well as on each revision, so a new revision does not start a
second writer while the old one still serves. Requests already running on the old revision
finish during the rollout.

## Offline checks (Stage 1)

```bash
make -C deploy check        # needs terraform and tflint on PATH
```

The `terraform test` cases (mine and QA's) run with a mocked Google provider (no credentials). `smoke.sh` runs
against the local stack:

```bash
API_URL=http://localhost:8080 WEB_URL=http://localhost:5173 EXPECT_GEMINI=fake \
bash deploy/smoke.sh
```

## To verify when the cloud is ready (P7/P9)

- Agent Engine in `asia-south1` (else set `agent_engine_region`), and the source deployment of
  an ADK agent with `requirements.txt` only (google-adk, httpx, tzdata).
- The registration API (Discovery Engine v1alpha agents) and its request body.
- `gemini-3.5-flash` / `-lite` availability in `asia-south1`.
- The backend file store on Cloud Storage FUSE (rename of `store.json`) under real load.

## Known limits (prototype)

- The agent uses its own read-only service account (v3 P6); mutations are refused by the API.
- The Terraform state holds the secrets: the state bucket is private and versioned; keep it so.
- Org policies that block `allUsers` do not matter: the services disable the invoker IAM check instead.
