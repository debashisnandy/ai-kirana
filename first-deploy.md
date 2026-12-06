# Galla first deployment

## Scope and starting state

- Project `build-with-gemini-516904`, region `asia-south1`. Follow the P10 sequence in [execution-plan.md](execution-plan.md). Review each Terraform apply under U6.
- The judge experience keeps Google sign-in and adds email/password to the dashboard and mobile. The password path uses a pre-provisioned Identity Platform account and a dedicated shop. Google keeps its existing shop setup. The judge password stays out of the repository, Terraform, and the API.
- P9 landed in `234cc1c`. Its handoff records offline Terraform checks and no cloud apply. The live project check found billing enabled and the Cloud Run Admin API disabled.
- The current Cloud ADC account passed all ten checked rollout permissions, including enabling APIs, creating the state bucket, and provisioning Identity Platform users.
- Parallel work covers the dashboard, mobile, and Terraform. The API verifies the password-provider ID token, checks the configured judge UID and email, and issues a session for the persisted demo shop.

## Initial deployment status

| Phase | Status | Evidence |
| --- | --- | --- |
| P10a bootstrap | Awaiting U6 approval | Saved Terraform plan with 13 additions, zero changes, and zero deletions. It enables or adopts 12 service APIs and creates a private, versioned state bucket in Mumbai. |
| P10a base infrastructure | Pending | Identity Platform, API keys, IAM, Artifact Registry, and storage. |
| P10b images and services | Pending | Cloud Build, Cloud Run, and smoke tests. |
| Judge account and validation | Pending | Provision the Identity Platform user. Verify the shop, sign-in, and isolation. |

## Local checks

- The Go race-enabled suite passed, including the API contract, password-provider verification, shop isolation, and provisioning across restarts.
- The dashboard passed 801 tests and a production build. The mobile app passed 447 tests, type checking and lint, and exported Expo bundles for web, Android, and iOS.
- The mobile Jest suite needed `--forceExit` after all assertions finished. The clean base commit reproduced the same open-handle warning.
- Chrome exercised the dashboard and mobile web against the same local Identity Platform emulator and Go API. Both showed Google and email/password, rejected an incorrect password, opened the dedicated shop on a correct password, and opened the existing Google owner's shop after Google sign-in.
- An Android debug build with the embedded emulator settings opened the Today screen after judge email sign-in. iOS verification reached the production bundle export stage. Live native sign-in is pending.
- Terraform passed 235 mocked tests, formatting, validation, TFLint, ShellCheck, and Cloud Build configuration checks. The deploy Makefile was adjusted for macOS and Terraform's interactive approval.
- Bootstrap needed the provider's Apple Silicon checksum in its lock file. Terraform could then read the saved 13-addition plan on the deployment machine.

## Live inputs

- The Google OAuth web client ID is needed under U4. The existing client secret is available under `galla-oauth-client-secret` in Keychain. The OAuth web client needs the callback `https://build-with-gemini-516904.firebaseapp.com/__/auth/handler` as an authorized redirect URI. [Google callback setup](https://docs.cloud.google.com/iap/docs/authenticate-users-external-identities)
- The existing agent password is available under `galla-agent-password` in Keychain. P10 deploys the API and dashboard. The agent stays disabled until P12 supplies a shop ID.
- The judge account will be created in Identity Platform through the administrator API. Only its UID and email are used as Terraform inputs. The password is generated for the live rollout and may be held in the operator's Keychain for handoff. [Identity Platform account creation](https://docs.cloud.google.com/identity-platform/docs/reference/rest/v1/projects/accounts)

## 6 Dec 2026 — P10a bootstrap paused

- Reconciled P9 against its handoff. Its offline acceptance checks were complete. Live API enablement, Identity Platform configuration, and sign-in verification carry into P10.
- Before the apply, the live project listed Cloud Storage, Vertex AI, and Discovery Engine as enabled. Cloud Run, Identity Platform, and API Keys were absent. Reviewed the saved bootstrap plan for `build-with-gemini-516904` in `asia-south1`. It showed 13 additions, zero changes, and zero deletions.
- Started the approved bootstrap apply and interrupted it gracefully when the user requested a pause. Terraform reported three completed service resources for Cloud Storage, Vertex AI, and Discovery Engine. Other enablement requests were interrupted, so their live status needs a fresh check. Terraform did not report creating the state bucket.
- On resume, reconcile the local bootstrap state with the live enabled APIs and bucket status, then generate a fresh plan for U6 approval. Base infrastructure, image builds, Cloud Run deployment, smoke tests, and independent verification remain pending.

## 6 Dec 2026 — P10a bootstrap completed

- Rechecked live API enablement and Terraform state. The three completed service resources were present in both, and the bucket was absent. Compared the fresh plan with the approved bootstrap plan and confirmed that it contained only the remaining nine API enablements and the state bucket. Applied that subset with zero changes and zero deletions.
- Verified all 12 required APIs live and confirmed that `build-with-gemini-516904-galla-tfstate` is in `asia-south1` with versioning, uniform bucket-level access, and public access prevention enforced. Bootstrap state lists all 13 resources.
- Re-ran `make -C deploy check` on main at `6227fb0a1029`. All 235 mocked tests passed along with formatting, validation, TFLint, ShellCheck, and Cloud Build configuration checks.
- Prepared the ignored demo configuration with an empty agent shop ID and the proposed judge identity `galla-demo-judge` / `judge@demo.galla.app`. Google sign-in still needs the U4 web client ID. The OAuth redirect URI and approved test user must be set on that client. [Cloud Run and Identity Platform setup](https://docs.cloud.google.com/run/docs/tutorials/identity-platform)
- Initialized the demo backend against the new state bucket. The base plan proposed 23 additions, zero changes, and zero deletions. It covers IAM, Artifact Registry, private build and data buckets, Secret Manager, Identity Platform email/password, and the web and native Auth keys. This plan leaves the Google provider pending U4 and awaits U6 approval.
- Prepared a clean Cloud Build source snapshot from `6227fb0a1029`. The upload manifest contained 550 files and excluded local credentials, Terraform state, and dependencies. Build submission follows the base apply.

## 6 Dec 2026 — P10a base apply and OAuth preflight

- The independent verifier confirmed the bootstrap state, all 12 live APIs, the bucket's privacy and retention controls, and a byte-for-byte match between the build snapshot and `6227fb0a1029`.
- The operator supplied the OAuth web client ID and confirmed the callback and test account. A preflight with that client and callback reached the Google sign-in page. The Google provider is planned for the Cloud Run apply, outside the approved 23-resource base plan.
- The initial base apply created 20 resources. Identity Platform and the two Auth keys returned `SERVICE_DISABLED` for the ADC credential's consumer project. The retry plan was limited to the three unfinished resources and explicitly used `USER_PROJECT_OVERRIDE=true` and `GOOGLE_BILLING_PROJECT=build-with-gemini-516904`. These settings are local to the Terraform invocation. [Google provider quota settings](https://github.com/hashicorp/terraform-provider-google/blob/main/website/docs/guides/provider_reference.html.markdown#quota-management-configuration)
- The retry created the three remaining resources. All 23 approved base resources are in Terraform state. The live Identity Platform judge account was created with UID `galla-demo-judge`. Its password is stored in Keychain under `galla-judge-password`. A live password sign-in passed using the browser key and the expected Cloud Run dashboard referrer.
- Submitted Cloud Build `c750e117-e757-4ef9-8364-4e06c05f9f9f` in `asia-south1` for image tag `6227fb0a1029`. The targeted base apply omitted the `firebase_auth_domain` output, so the build used the same repository Cloud Build configuration and supplied `build-with-gemini-516904.firebaseapp.com` directly.
- Reviewed the first service deployment plan. It adds `galla-api`, `galla-web`, and the Google provider. The one in-place change removes an empty, disabled phone sign-in block returned by Identity Platform. The plan deletes zero resources and keeps the agent disabled while the shop ID is empty.
- Cloud Build `c750e117-e757-4ef9-8364-4e06c05f9f9f` stopped before publishing images when `TestQA_P2_GEM_N14_OversizedBody` hit its five-second watchdog. The same race-enabled test passed three local runs in 2.81–3.68 seconds. Submitted retry `99d5429e-d297-4c27-ac6a-dc757de03400` on an `e2-highcpu-8` worker with the same source, tag, and tests.
- The retry passed the dashboard and agent tests. The backend hit the same oversized-body watchdog, so Cloud Build again published neither image. The fixture produces its 64 MiB payload with a byte-by-byte loop under the race detector. A fixture-only fix to generate the same payload in chunks is awaiting agreement under P10's source-change rule.

## 6 Dec 2026 — P10b build with the approved fixture fix

- After approval, committed the fixture fix as `d1b0ac7b03f5` on local branch `fix/p10-cloud-build-fixture`. The test still supplies the same oversized JSON response. The five-second watchdog, assertions, and production code are unchanged. Three race-enabled candidate runs took 1.99–2.07 seconds. The full backend race-and-coverage suite passed on the committed fixture.
- Submitted Cloud Build `47fe04a2-5216-4594-a589-697ffb7b38bf` from a clean archive of the new commit. The service deployment plan still has three additions, one in-place change, and zero deletions. Its two image references now use `d1b0ac7b03f5`.
- Cloud Build passed the backend, dashboard, and agent suites and published both images. API digest `sha256:1520c44f3ffa8a3b95563749318676b075463417a213f90baef878e1761236fa`. Dashboard digest `sha256:b407e9ba3320a72dcb37bd179c905332aa3cf7d6a6cde1e6131b005ca0584d3b`. [Successful Cloud Build run](https://console.cloud.google.com/cloud-build/builds;region=asia-south1/47fe04a2-5216-4594-a589-697ffb7b38bf?project=745541647796)
- The approved service apply created `galla-api` and the Google Identity Platform provider. Cloud Run rejected `galla-web` because 256 MiB is invalid with always-allocated CPU. The base module already defaults to 512 MiB. Requested approval for the Terraform-only correction. The built dashboard image is ready to reuse.

## 6 Dec 2026 — Cloud Run services and public health fix

- Committed the approved memory fix as `76903f1`. The validated retry plan used 512 MiB for the dashboard and reused the `d1b0ac7b03f5` image. All 75 mocked demo tests passed from a clean source archive. The approved retry created `galla-web`. Both services and the Google provider are live.
- Cloud Run accepted its internal `/healthz` startup probe. Public `/healthz` returned a Google Frontend 404 on both API hostnames, while `/graphql` reached the service. The approved fix `0fe08f50d9be` adds `/health` to both containers, switches the smoke script to the public route, and retains `/healthz` for existing callers and startup probes. The backend route tests, shell syntax, and ShellCheck passed. [Cloud Run reserved paths](https://docs.cloud.google.com/run/docs/known-issues#reserved-url-paths)
- Submitted Cloud Build `78782072-0dcd-4d82-a0d5-8f1b454b9971` for `0fe08f50d9be`. The next Terraform plan has three in-place changes and zero additions or deletions. It rolls both services to the new images and reconciles the empty, disabled phone sign-in block.
- The judge's first live app exchange failed because its Identity Platform token had `email_verified=false`. Set the verified flag for the pre-provisioned synthetic judge account through the Identity Platform admin API. Browser checks now accept the correct password and refuse a wrong one on the deployed dashboard and on an Expo web build pointed at the deployed API. Both open `shop-c57d64faaf61`. The dashboard's Google popup reached the Google account sign-in screen.
- Build `78782072-0dcd-4d82-a0d5-8f1b454b9971` hit the oversized-body watchdog after the initial image build had passed it. Retry `78958aba-2bf8-4606-93cd-7a97a44f92c6` uses the same release archive, test commands, and timeout with serial Go package execution and `GOGC=300` in the backend test container. The scheduling change applies only to this Cloud Build invocation.

## 6 Dec 2026 — P10 release verification

- Build `78958aba-2bf8-4606-93cd-7a97a44f92c6` passed every test and published the `0fe08f50d9be` images. API digest `sha256:fd5b0c0a0ee11e6def170aabe0eb81d9dfb5ec8a94e338865259bc374309ba20`. Dashboard digest `sha256:047320eca27e17339b906122c5d28a73c4c35b6ee4286451cac2795b2821e181`. [Successful Cloud Build run](https://console.cloud.google.com/cloud-build/builds;region=asia-south1/78958aba-2bf8-4606-93cd-7a97a44f92c6?project=745541647796)
- The approved rollout made three in-place changes and created serving revisions `galla-api-00002-g75` and `galla-web-00002-pgs` in Mumbai. [API health](https://galla-api-745541647796.asia-south1.run.app/health) · [Dashboard](https://galla-web-745541647796.asia-south1.run.app/)
- `deploy/smoke.sh` passed against both public Cloud Run URLs. API `/health` reported `status:ok`, `mock:false`, and `gemini:google`. Unauthorized GraphQL, invalid Identity Platform tokens, and the retired demo login were rejected. Agent checks skipped as planned while Terraform's agent shop ID is empty.
- Browser checks on the new release accepted the judge password, rejected a wrong password, and opened `shop-c57d64faaf61` on both the dashboard and the Expo web build. The judge session read its own shop and received `FORBIDDEN` for a different shop ID. The dashboard reached Google's account sign-in page.
- The judge shop survived the rollout from `galla-api-00001-fbz` to `galla-api-00002-g75`. The Cloud Storage record kept shop ID `shop-c57d64faaf61` and creation timestamp `2026-12-06T10:09:40.419679791Z`, and judge sign-in reopened that shop on the new revision.
- U7 owner onboarding was requested in the dashboard. The operator's Google sign-up and owner shop ID are the remaining P10 acceptance items.
- An independent verification agent reran all eight public smoke checks, matched the two serving image digests to the successful Cloud Build, and verified the persisted judge shop and timestamp. It found zero Google owner shops in Cloud Storage. The three rollout fixes are local commits on `fix/p10-cloud-build-fixture`.

## 6 Dec 2026 — P9 and P10 closed, P11 live Gemini started

- Rechecked the live state before closing P9 and P10. Public API `/health` returned `status:ok`, `mock:false`, and `gemini:google`. The dashboard returned 200. Cloud Run served `galla-api-00002-g75` and `galla-web-00002-pgs`. The three rollout fixes are on main (`4aa9b19`, `1401fd5`, `17f4a95`). Marked P9 and P10 done in the execution plan. U7 stays open because Cloud Storage still holds only the judge shop. P12 needs the owner's shop ID.
- Cloud Run uses `gemini-3.5-flash-lite` for audio and `gemini-3.5-flash` for text in `asia-south1`, so no region change was needed.
- The plan's `go test -tags=live` suite did not exist. Added `backend/internal/llm/live_test.go`. It runs every golden fixture transcript through the real extraction call and logs extra demand or feedback as observations. The first run passed three of four fixtures. `hi-credit-suresh` failed because the model normalized Maggi to "instant noodles".
- Added `scripts/upload-samples.sh`. It uploads clips as one shop day, runs `triggerProcessing`, and prints that day's transcript and records. The server resolves one GraphQL root field per request, so the script reads transcripts, ledger, demand, and feedback with separate queries. The token goes to curl through a private header file.
- Signed in as the judge (Identity Platform password, then `signInWithPassword`) and uploaded each `audio-sample/` clip to `shop-c57d64faaf61`. Each clip went to its own past day (2–5 Dec), so it formed its own session and the demo's Today view stayed empty. All four uploads returned 201. Re-uploads returned `duplicate:true`.
- **Run 1 on the deployed build: two of four clips passed.** Every transcript was romanized, for example "Gupta ji ka pachaas paisa pending hai", instead of Devanagari or Bengali script. `hindi-sample-00` lost Gupta ji's and Chaudhary babu's credits and the methi feedback. `bengali-sample-00` recorded Pepsodent as "toothpaste". `hindi-sample-01` and `bengali-sample-01` passed.
- Diagnosis with direct live calls: the shop's `en-IN` language hint was not the cause. `flash-lite` romanized with an `en-IN`, native, or unknown hint. With an explicit native-script prompt, `flash-lite` still wrote `bengali-sample-01` in Devanagari and dropped records between runs (2 of 8 clip-runs passed). `gemini-3.5-flash` wrote native script.
- P11 prompt tuning, which the plan allows when a clip fails: the transcription prompt now requires Devanagari for Hindi and Bengali script for Bengali, with no romanization and clear amounts as digits. The extraction prompt keeps brand names and names the credit cues "pending", "will pay later", and "taken for an amount". The Terraform default audio model is now `gemini-3.5-flash`. The backend's compiled default stays `-lite` because an existing QA test injects failures by model name.
- **Pre-deploy live check with the tuned prompts and `gemini-3.5-flash` audio: 8 of 8 clip-runs passed** (each clip twice), and four of four golden fixtures passed. Each change has a unit test that fails without it. The backend suite passed. `deploy/check.sh` passed 236 Terraform tests, fmt, TFLint, and ShellCheck. The tools came from `/private/tmp/galla-first-deploy-tools/bin` and ran on a scratch copy so the live backend init stayed untouched.
- Next: commit, build, and roll out to `galla-api` under U6, then rerun the four clips on the deployed API and write `docs/accuracy.md`.

## 6 Dec 2026 — P11 rollout and live validation

- With the operator's approval, committed the P11 changes locally as `3a9367d` on `p11-live-gemini` (not pushed). Built from a clean `git archive` of that commit so untracked files could not be uploaded. The build used the same one-line serial backend test step (`GOFLAGS=-p=1 GOGC=300`) as the successful P10 build. A first submission carried a mistyped image tag and was cancelled before publishing anything. Cloud Build `b06314d2-212c-4520-97dc-f9612a4bb6b6` then passed every test and published `3a9367d7cb0f`. API digest `sha256:d590e3a68b530668e292973db71c33d474aa1bcabcf08ac82a6e98cbb26100da`. Dashboard digest `sha256:d13ccbf9a736421a9d29abadb0e4008d0d48562cfd324fb45042237103a44be1`.
- The repository's `envs/demo` lock file has no `darwin_arm64` checksums, so the local `.terraform` could not read state. Ran Terraform from the release archive instead, against the same GCS state (`galla/demo`). The lock was regenerated there from the offline provider cache, using exactly the locked versions. The repository's lock and `.terraform` stayed untouched. The plan refresh hit the known quota-project 403 for Identity Platform and API Keys, so the plan used `USER_PROJECT_OVERRIDE=true` and `GOOGLE_BILLING_PROJECT` as in P10.
- The saved plan had 0 additions, 3 in-place changes, and 0 deletions. The changes were the `galla-api` image plus `GEMINI_AUDIO_MODEL` (`flash-lite` → `flash`), the `galla-web` image, and the recurring empty phone sign-in block. The operator approved it under U6 and it applied cleanly. `galla-api-00003-dpf` and `galla-web-00003-7cv` now serve 100% of traffic. `deploy/smoke.sh` passed 8 checks and skipped the agent check.
- Reran the four clips on the deployed API. **Run 2 passed four of four clips and run 3 passed three of four.** Run 3 missed only the shopkeeper-spoken methi feedback in `hindi-sample-00`. All transcripts are in Devanagari or Bengali script, with English loanwords in Latin. Results, excerpts, and raw JSON are in [docs/accuracy.md](docs/accuracy.md) and `docs/accuracy-runs/`.
- An independent verification agent reviewed the diff and found no loosened tests and no secrets. `audio-sample/expected.md` was unchanged. It confirmed that the three new prompt tests and the new Terraform test fail without their changes. It reran the backend suite and the 236 Terraform tests and matched the serving digests to the build. It also confirmed that the build source is byte-identical to `3a9367d` and that the Terraform state matches the live services. **Its own clip run, with its own scorer, passed four of four clips.** Its documentation findings were fixed: mixed run tables, unsaved pre-deploy evidence, ADR-003 wording, the script's date check, and the missing hand-off. P11 is marked done. U7 remains open for P12.

## 6 Dec 2026 — P15 started: contract v4, SQL schema and shared packages

- Committed and pushed plan v4 to `main` as `04a4dca`. Started P15 on branch `p15-contract-v4`.
- Checked the Gemini Decisions API before writing its client. Google announced `gemini-decision-1` on 11 Nov 2026. The reference at aistudio.google.com/api-reference/decisions gives the following shape:
  - Call `POST https://generativelanguage.googleapis.com/v1beta/decisions` with the header `x-goog-api-key`.
  - The body has `model`, a shared `input` (a string or content blocks) and `questions`, which is keyed by caller IDs. Question types are `choice` (2–255 `criteria`), `noul` (yes or no) and `score`.
  - Answers are keyed by question ID and carry `choice`, `probabilities` and `confidence`. A set `prompt_feedback.block_reason` means nothing was evaluated.
  - The page states no input-size limit and no language list, so P18 must still measure both on Hindi and Bengali. [Launch post](https://blog.google/innovation-and-ai/technology/developers-tools/gemini-decisions-api/)
- Added the `pgx` PostgreSQL driver, pinned to v5.7.4. v5.7.5 and later need Go 1.23, but the build images use Go 1.22. `go.mod` still says `go 1.22`.
- Added three shared packages, all with offline tests that pass:
  - `internal/events`: the six event types. They carry IDs and object paths only, unknown fields are refused, and object paths must sit under the message's shop.
  - `internal/pubsub`: a REST client (it also talks to the emulator) and a fake. The fake redelivers on a nack and dead-letters after the 5th attempt.
  - `internal/gcs`: a JSON API client, a fake, and V4 signed URLs signed through IAM `signBlob`.
- The signed-URL code reproduces 18 of Google's V4 conformance vectors exactly: the path-style `https` cases from googleapis/conformance-tests. The vectors are stored without the conformance private key. Each case's published signature is replayed through a fake signer, so the full URL is compared.
- Added `internal/decisions`: a client in the documented shape, with limits and error classes (blocked, incomplete answers, temporary). The API key travels only in the `x-goog-api-key` header. `fake-gemini` now answers `POST /v1beta/decisions` with fixed, labelled answers and supports the same failure injection as the other endpoints.
- Added the Cloud SQL schema (`internal/db/migrations/0001_init.sql`) and `internal/db`.
  - The schema has every table from architecture.md §4, plus `processing_runs` and `upload_intents`. Money is stored in paise.
  - Row-level security is forced on every shop table. `WithShop` sets `app.shop_id` with `SET LOCAL`.
  - Each service has a group role. Only `galla_record` writes records, `galla_analysis` is read-only, and `audit_log` is append-only.
  - Cross-shop reads are possible only through two policies tied to a role: the record-service day close and the dead-letter handler.
- The integration tests pass on a local `postgres:16-alpine` container. They cover:
  - migrations apply once;
  - a query without a shop filter sees only its own shop;
  - a cross-shop insert is refused and a cross-shop update matches nothing;
  - only record-service can write records, and the audit log cannot be updated;
  - an approved entry needs a customer and an amount;
  - the all-shops opt-in works only for its two roles;
  - a failed transaction leaves no rows.
- Added `config.LoadService`, one configuration per GKE service. It refuses:
  - the Decisions API key outside transcript-service;
  - database settings for services without a database;
  - database passwords, emulators and fake endpoints in staging and production;
  - Gemini outside `asia-south1`;
  - an internal token shorter than 32 characters.
- Froze the v4 contract in `internal/contract/v4`: 18 JSON Schemas and 40 examples (7 events, 9 REST upload outcomes, 12 internal calls, 12 GraphQL operations). `schema.graphqls` gained the v4 types and operations.
  - The validator uses only the standard library and refuses any JSON Schema keyword it does not check.
  - Every event example passes both the JSON Schema and the Go validator.
  - Breaking two examples on purpose made the tests fail, as they should.
- Added the local GKE stack to `docker-compose.yml`, in the `v4` and `test` profiles: `postgres:16-alpine`, the Pub/Sub emulator and `fake-gcs-server`. `docker compose --profile test run --rm backend-integration` passes against all three:
  - Pub/Sub: publish, pull, nack, redelivery and ack;
  - Cloud Storage: put, stat, open, delete, and a second delete;
  - every database test.
- The first Pub/Sub run took 90 s because the final empty pull long-polls. The test now ends that pull after 3 s.
- `backend/Dockerfile` now downloads modules from `go.sum`. It has two new targets, `service-static` (distroless, non-root) and `service-media` (Debian with FFmpeg), built with `--build-arg SERVICE=<cmd>`. A service's target fails until its `cmd/` exists; P17–P20 add them. ONNX Runtime and the pinned model files are added in P18.
- Added a v4 section to `docs/api-contract.md` (§12) and aligned plan §3.8 with two decisions: `KhataEntry.customer` becomes nullable while a "Which customer?" question is open, and object paths must sit under the message's shop.
- **P15 checks.**
  - `go vet` passes with and without the integration tag, and `gofmt` is clean.
  - The standard Docker harness (`backend-test`: race detector, Go 1.22, repo-mounted parity tests) passes in all 19 backend packages.
  - The integration suite passes against Postgres 16, the Pub/Sub emulator and fake-gcs-server.
  - The Cloud Run API image and the `fake-gemini` image still build.
  - Building a GKE service target fails with a clear message until that service's `cmd/` exists.
- **P15 is marked done** in the plan, with one open item: the user's review of the v4 contract, which freezes it. Hand-off: [p15-dev.md](p15-dev.md). Nothing is committed or pushed. The test containers were stopped.

## 6 Dec 2026 — P16 started: GKE infrastructure as code

- Pushed P15 as `0ad2e19` on `p15-contract-v4`. Started P16 on branch `p16-gke-infra`, from P15.
- Design choice: the GKE resources go into the existing `envs/demo` root behind a `gke_enabled` switch, as new modules. The Cloud Run modules are not touched, so the first GKE plan should only add resources. KEDA needs Kubernetes access, which exists only after the cluster does, so it gets its own small root, `envs/demo-k8s`.
- New modules so far, each validated and covered by offline tests with the Google provider mocked:
  - `network`: VPC, subnet with pod and service ranges, Private Google Access, Cloud NAT for outbound traffic only, and Private Service Access for Cloud SQL.
  - `gke`: regional Autopilot with private nodes. The IP endpoints are closed; the control plane is reached only through the IAM-checked DNS endpoint. Nodes run as a dedicated account, deletion protection is on, and the release channel is REGULAR.
  - `cloudsql`: PostgreSQL 16 with a private IP only and IAM database authentication. It has backups with point-in-time recovery, deletion protection in both Terraform and the API, the databases `galla` and `galla_staging`, and IAM users. One built-in `galla_migrator` user has a generated password in Secret Manager, readable only by the migrate account.
  - `pubsub`: 6 topics and 7 consumer subscriptions. Each subscription dead-letters to `dlq.<subscription>` after 5 attempts, with a retry backoff of 10–600 s. Messages are stored only in Mumbai, and publish and subscribe rights are granted per topic and per subscription. The Pub/Sub service agent can move messages to the DLQ. Staging uses the `stg-` prefix.
  - `scheduler`: 00:05 Asia/Kolkata, publishing a scheduled `day.close` for every shop. The body is fixed, so P17's record-service must key a scheduled close by the Pub/Sub publish time, not by `message_id`.
  - `ingress_ip`: two global static IPs and the four sslip.io hostnames.
- More modules:
  - `gke_iam`: 10 service accounts with Workload Identity bindings per namespace (`galla`, `galla-staging`). Only the model callers get Vertex AI, and only the 5 database users get Cloud SQL. The gateway signs URLs as itself, and no broad role is granted anywhere.
  - `gke_secrets`: the Decisions API key gets a secret version only when the non-secret flag `gemini_decisions_api_key_set` is true, so a plan works before U9. A generated internal token is added too.
  - `clouddeploy`: staging, then production with approval. Production rolls out as a canary on `api-gateway` at 25 %, then 50 %, then 100 %, with a verify step after each phase.
- Wired into `envs/demo/gke.tf` behind `gke_enabled` (default false). The GKE APIs are enabled there too, rather than in bootstrap, so nothing outside the switch changes. The two sslip.io dashboard hosts are added to the sign-in authorized domains only when the switch is on.
- Test detour 1: `terraform test` in envs/demo picked up my local `terraform.tfvars`, which sets an OAuth client ID with no secret, so every run failed on a precondition. A clean checkout has no tfvars, so I now test from a repo-shaped copy (`deploy/terraform` plus `agent/`) without tfvars.
- Test detour 2: the mocked VPC ID was random text, which Cloud SQL's `private_network` regex refuses. I added a mock VPC ID to the test.
- Result: **envs/demo 79/79 tests pass**, the 75 existing ones plus 4 new ones. Off by default, nothing new is planned.
- `envs/demo-k8s`: a new root that installs KEDA through Helm, with the chart pinned to 2.21.1 (looked up on 6 Dec). The operator runs as `galla-keda` through Workload Identity and reaches the cluster through the DNS endpoint with a Google token. Its lock file covers linux_amd64, darwin_arm64 and darwin_amd64, avoiding the checksum problem envs/demo has. Validate and tests pass (2/2).
- Kubernetes manifests (`deploy/k8s`):
  - The base holds 7 Deployments, with the Cloud SQL Auth Proxy 2.28.2 as a native sidecar on the 4 database users. It also has network policies (default deny), PDBs, HPAs, KEDA ScaledObjects, the Ingress with a managed certificate, FrontendConfig and BackendConfigs, and a migrate Job.
  - A `settings` component fills the per-environment values into the places a pod cannot read at runtime: project, Ingress hosts and IP name. The overlays are `prod` and `staging`.
- Secrets reach pods as files through GKE's Secret Manager add-on (now on in the `gke` module). No Kubernetes Secret ever holds a value. The new `config.WithSecretFiles` reads `INTERNAL_TOKEN_FILE`, `DECISIONS_API_KEY_FILE`, `JWT_SECRET_FILE` and `AGENT_PASSWORD_FILE`, with tests.
- `k8s-check` so far: kubeconform 0.8.0 with CRD schemas, 98/98 valid. A conftest policy (`deploy/k8s/policy/galla.rego`) passes 19/19 and caught every fault I planted.
- Detour: the policy first passed vacuously. `conftest --combine` gives one entry per YAML document, not a list, so the rules matched nothing. Only the default-deny rule failed, which gave it away. Fixed, and it now checks each rendered file on its own.
- **Disk full.** Pulling the official Skaffold image (`gcr.io/k8s-skaffold/skaffold`, which bundles the gcloud SDK) filled the Mac's disk and stopped OrbStack; even Claude Code's own commands could not run. The user cleared React Native, build and Docker caches, which left 8.8 GB free. Lesson: check `skaffold.yaml` with the standalone Skaffold binary, not that image.
- Skaffold checked with the standalone 2.25.0 binary (122 MB, in the scratchpad, instead of the image that filled the disk). `diagnose` and `render` pass for both profiles, and all 8 images are replaced.
- Design change: the Decisions API key no longer passes through Terraform. Terraform creates the empty secret, and `make decisions-key` pipes the Keychain item straight into `gcloud secrets versions add`. So the key is never in state, and a later `make deploy` without the key cannot delete its version.
- Added `deploy/cloudbuild-gke.yaml`, the release build. It runs unit, integration (P15 open item) and frontend tests, builds and pushes the 8 images, then creates the release. Pushes are explicit steps, because `images:` would push only after the release step. The release source is staged in the pipeline's own bucket, since the build account cannot create buckets.
- Added `deploy/gke_plan_check.py`, which `make gke-plan` runs on the saved plan. It refuses any delete or replace, and any update outside Identity Platform. Tested on a good and a bad plan.
- New Makefile targets: `gke-plan`, `gke-infra`, `decisions-key`, `gke-creds`, `k8s-check`, `k8s-hosts`, `release`, `promote`, `gke-smoke` and `cloudrun-retire`. All of them refuse `AUTO_APPROVE`; `gke-plan`, `gke-infra`, `release` and `cloudrun-retire` also require `gke_enabled = true` in `terraform.tfvars`, because passing it with `-var` would let a later apply plan to remove the track. Saved plans (`*.tfplan`) are now git-ignored, since they hold generated passwords.
- Added `darwin_arm64` and `darwin_amd64` checksums to the `envs/demo` lock, with the same versions. A fresh copy now inits on this Mac with the lock kept, and 78/78 tests pass.
- **Small test: `make -C deploy check` is green.**
  - fmt; validate and tests for bootstrap (23), envs/demo (78), envs/demo-k8s (2) and every module, old and new;
  - tflint and shellcheck;
  - k8s-check: kubeconform 98/98, conftest 19/19, Skaffold diagnose for both profiles.
  - Skipped: the old `cloudbuild.yaml` structure check (no PyYAML on the Mac).
- **P16 marked 🟡 Built and checked, not applied.** Open: U9 and U10, then KEDA Ready, the SQL reach and the DLQ test. Hand-off: `p16-dev.md`.

## 6 Dec 2026 — P16 applied and verified live

- Created branch `p16-gke-apply` from `main` (`3e4f250`) to finish P16 (U9, U10, host wiring, and post-apply verification).
- Checked live Cloud Run services before planning: both `galla-api` and `galla-web` were running P11's image tag `3a9367d7cb0f`, while `deploy/terraform/envs/demo/terraform.tfvars` omitted `image_tag`. Pinned `image_tag = "3a9367d7cb0f"` and `gke_enabled = true` in the git-ignored `terraform.tfvars` so `gke-plan` left Cloud Run untouched.
- Ran `make -C deploy gke-plan PROJECT=build-with-gemini-516904` with `USER_PROJECT_OVERRIDE=true`, `GOOGLE_BILLING_PROJECT=build-with-gemini-516904`, and Keychain secrets (`galla-agent-password`, `galla-oauth-client-secret`). `gke_plan_check.py` passed: **270 to add, 2 Identity Platform updates** (adding the GKE `app*.sslip.io` hosts to authorized domains and web key referrers, plus the recurring empty phone sign-in block), **0 to destroy**.
- U9 (Decisions API key): the operator generated a Gemini API key in Google AI Studio for `build-with-gemini-516904`, restricted it to `generativelanguage.googleapis.com` (Console display title: **`Gemini API`**), and stored it in macOS Keychain under `galla-decisions-api-key`.
- After U10 approval, applied the saved `envs/demo/gke.tfplan`:
  - First pass created 255 of 270 resources cleanly: all 11 GKE APIs, VPC/subnet/NAT/PSA peering, regional Autopilot cluster `galla` (5m2s), Cloud SQL `galla-pg` + `galla` and `galla_staging` databases + IAM users + `galla_migrator` secret (5m50s), 162 Pub/Sub resources (prod + `stg-`), 2 Cloud Scheduler jobs, Cloud Deploy pipeline `galla` (`galla-staging`, `galla-prod`), 2 static IPs, and `galla-gemini-decisions-api-key` + `galla-internal-api-token` secrets.
  - Detour: the 15 `module.gke_iam` Workload Identity bindings returned `Identity Pool does not exist (build-with-gemini-516904.svc.id.goog)` because Terraform attempted them in parallel before the first GKE cluster created the project's Workload Identity Pool. Re-ran `make -C deploy gke-plan` (verified only those 15 approved bindings + 1 Identity Platform no-op remained) and applied cleanly (`15 added, 1 changed, 0 destroyed`).
- Installed KEDA 2.21.1 via `envs/demo-k8s` (`galla/demo-k8s` state prefix): planned `1 to add, 0 to change, 0 to destroy` and applied cleanly in 2m30s (`keda_status = "deployed"`).
- Ran U9 & host/credential wiring:
  - `make -C deploy decisions-key PROJECT=build-with-gemini-516904` created Secret Manager version `projects/745541647796/secrets/galla-gemini-decisions-api-key/versions/1` directly from Keychain.
  - `make -C deploy k8s-hosts PROJECT=build-with-gemini-516904` wrote the live static-IP `sslip.io` hosts into `deploy/k8s/overlays/{prod,staging}/hosts.env` and `deploy/skaffold.yaml`: `api.136.81.130.241.sslip.io`, `app.136.81.130.241.sslip.io`, `api-staging.136.68.87.10.sslip.io`, `app-staging.136.68.87.10.sslip.io`.
  - `make -C deploy gke-creds PROJECT=build-with-gemini-516904` generated the DNS-endpoint kubeconfig entry for `galla` (`gke-f40dc6022e1e41a3b093d98c51bb82672ea9-745541647796.asia-south1.gke.goog`). Because `gke-gcloud-auth-plugin` is not installed locally, `kubectl` verified cluster state directly against the publicly trusted DNS endpoint with `gcloud auth print-access-token`.
- **P16 post-apply verification checks (all passed):**
  1. **KEDA Ready:** `kubectl -n keda get pods` showed `keda-operator`, `keda-operator-metrics-apiserver`, and `keda-admission-webhooks` all `1/1 Running` and all 3 Deployments `Available`.
  2. **Cloud SQL IAM auth from GKE:** created namespace `galla-staging`, ServiceAccount `record-service` (annotated for `galla-record@build-with-gemini-516904.iam.gserviceaccount.com`), and a temporary debug pod `p16-sql-check` with native sidecar `gcr.io/cloud-sql-connectors/cloud-sql-proxy:2.28.2` (`--auto-iam-authn --private-ip`). `psql` executed `SELECT 1 AS ok, current_user, current_database()` against `galla_staging` and returned `1 | galla-record@build-with-gemini-516904.iam | galla_staging`, then the debug pod was deleted. (Minor note: Auth Proxy 2.28.2 logged a benign permission warning for built-in Cloud Monitoring metrics export because `galla-record` intentionally lacks `roles/monitoring.metricWriter`; `--enable-builtin-metrics=false` would silence it.)
  3. **Pub/Sub DLQ after 5 attempts:** published synthetic test message `p16-dlq-check-e5d13e66` (`messageId=23718651099090267`) to `stg-audio.uploaded`, pulled and nacked (`ackDeadlineSeconds=0`) 5 times on `stg-voice` (`deliveryAttempt` 1 → 5), then received and acknowledged it on `stg-dlq-voice` (`messageId=22724621481649738`, `CloudPubSubDeadLetterSourceDeliveryCount=5`, `CloudPubSubDeadLetterSourceSubscription=stg-voice`).
  4. **Cloud Run untouched:** `galla-api` `/health` still returned `{"gemini":"google","mock":false,"status":"ok"}` and `galla-web` returned `200`.
  5. **Manifest & Terraform checks after `k8s-hosts`:** `make -C deploy k8s-check` passed (render staging 48 objects, prod 50 objects, no placeholders left, kubeconform 98/98, conftest 19/19) and `deploy/check.sh` on a clean scratch copy passed all checks.
- **P16 marked ✅ Done** in [execution-plan.md](execution-plan.md) and [p16-dev.md](p16-dev.md). Changes committed locally on `p16-gke-apply`.

## 6 Dec 2026 — P17 started: shared evidence/matching, migrate CLI, record-service & dlq-handler

- Created branch `p17-record-service` from `p16-gke-apply` (`19dc0b3`).
- Extracted `backend/internal/evidence` (v3 monolith helpers + v4 line-ID/redaction/confirming-line checks, Indian-script `AmountInText`, `RupeesToPaise`, content-based `RecordID`) and `backend/internal/match` (honorific trimming in Latin/Devanagari/Bengali, label matching, and ADR-019 same-name candidate ranking). Rewired `internal/llm` and `cmd/server/pipeline.go` to delegate to `internal/evidence` without changing monolith behaviour.
- Implemented `backend/cmd/migrate` (`up`, idempotent `import-store` with `--dry-run` under forced RLS, and shop-scoped `demo-reset` with `--confirm` + GCS prefix cleanup) with unit and Postgres integration tests.
- Unit tests green with `-race` for `internal/evidence`, `internal/match`, and `cmd/migrate`.
- Noted a pre-existing typo in `deploy/k8s/overlays/{prod,staging}/settings.env` (`CLOUDSQL_CONNECTION_NAME` path expansion; kept out of P17 scope and flagged for `p17-dev.md`).
- Next: implement `cmd/record-service`, `cmd/dlq-handler`, run the full Docker `backend-test` + `backend-integration` suites and the `migrate import-store --dry-run` against a scratch copy of live `store.json`.
- Implemented `backend/cmd/record-service` (`types.go`, `service.go`, `http.go`, `main.go`):
  - Consumes `transcript.ready`, `transcript.cleaned`, `day.close` (scheduled keyed by Pub/Sub publish time; owner waits up to 30 min then marks missing chunks `FAILED_WAITING` and publishes cleaned objects to `day.ready`), and `analysis.ready`.
  - Validates every proposal in code (`internal/evidence`) and matches customers in code (`internal/match`), persisting records, `demand_heatmap` (`Asia/Kolkata`, `all` + ISO week), `daily_summaries`, `reports` (`DAY`/`WEEK`/`MONTH`, `estimated=true`, Improvement Score), and `processing_runs` in one shop-scoped SQL transaction under `galla_record` forced RLS.
  - Serves `/health`, `/healthz`, `POST /internal/v1/decisions/{approve|reject|approve-all-clear|select-customer|update-khata|mark-paid|set-demand-status|add-customer|add-customer-label}` (writing `audit_log`), and `GET /internal/v1/shops/{id}/mask-terms` behind `X-Internal-Token`.
- Implemented `backend/cmd/dlq-handler` (`handler.go`, `main.go`): consumes all 7 `DLQ_*_SUBSCRIPTION` subscriptions, records ID/code/fingerprint-only rows in `failed_messages`, updates `audio_chunks`/`sessions` status to `FAILED_WAITING` or `CORRUPT`, auto-redrives `TEMPORARY` failures up to 3 times, provides operator CLI `dlq-handler redrive --id|--fingerprint`, and serves `/health` + `/healthz`.
- **P17 verification (all green):**
  - `docker compose --profile test run --rm --build backend-test` (Go 1.22, `-race`, `-cover`): all 24 packages pass, including monolith `cmd/server` (82.9%), `internal/evidence` (77.9%), `internal/match` (90.2%), `cmd/migrate`, `cmd/record-service`, and `cmd/dlq-handler`.
  - `docker compose --profile test run --rm backend-integration` (Postgres 16, Pub/Sub emulator, `fake-gcs-server`): `cmd/record-service`, `cmd/migrate`, `cmd/dlq-handler`, `internal/db`, `internal/gcs`, and `internal/pubsub` all pass — including all 10 P15 internal API contract examples (`i01`–`i10`) validated against the frozen v4 JSON Schemas under `galla_record` RLS, rollback-on-error, idempotency, acted-on preservation, 30-min day-close timeout, and DLQ auto/manual redrive.
  - Live scratch dry-run: copied `gs://build-with-gemini-516904-galla-data/store.json` into a temporary `/tmp` dir (removed on exit, never committed) and ran `migrate import-store --dry-run` → `dry-run: shops=1 users=1 shop_members=1 devices=2`.
  - Verified `docker build --target service-static` succeeds for `record-service`, `dlq-handler`, and `migrate`, and `go vet` / `gofmt` are clean.
- **P17 marked ✅ Done** in [execution-plan.md](execution-plan.md) and [p17-dev.md](p17-dev.md).

## 6 Dec 2026 — P18 started: Decisions API live probe blocked on AI Studio prepay credits

- Created branch `p18-voice-transcript` from `p17-record-service` (`acf578f`).
- Verified the current official Gemini Decisions API reference (`aistudio.google.com`):
  - `POST https://generativelanguage.googleapis.com/v1beta/decisions` with header `x-goog-api-key` and model `gemini-decision-1` (matches `backend/internal/decisions` and ADR-005).
  - Limits: `1–1,000` questions, `2–255` choice options, `262,144` total context tokens, question keys `1–64` ASCII `[A-Za-z0-9_-]+`, zero output tokens (input-token billing only). Multilingual text supported natively; Vertex AI endpoint not yet released.
- Tested the real endpoint with the U9 Keychain key (`galla-decisions-api-key`) on a masked synthetic Hindi line (`[CUSTOMER_1] का 300 रुपये खाते में लिख दो`). The key authenticated cleanly against the project, but the API returned **HTTP `402 payment_required`**: `"Your prepayment credits are depleted. Please go to AI Studio at https://ai.studio/projects to manage your project and billing."` (Google AI Studio requires an active Prepay balance separate from standard GCP billing).
- Stopped and asked the operator per P18's mandatory first-step gate before proceeding.
- **Operator decision:** dropped the external AI Studio Decisions API (`gemini-decision-1`) and switched line classification directly to Vertex AI **`gemini-3.5-flash-lite`** in `asia-south1` (keeping 100% of data inside Mumbai while still masking names/phones/emails before labelling and enforcing the `0.80` `NOT_BUSINESS` probability threshold).
- Built and race-tested `backend/internal/audio` (16 kHz mono WAV codec, ffmpeg/ffprobe + optional RNNoise wrapper, pure-Go RMS VAD, speech-segment join + `TimeMap` back to original chunk time, and redacted span cutter), `backend/internal/mask` (three-script names/labels, 10-digit Latin/Devanagari/Bengali phones, emails; amounts kept), `backend/internal/stt/timed.go` (P11 native-script + digit rules with line IDs `L0001`.. and `start_sec`/`end_sec`), and `backend/cmd/voice-service` (silence skips Gemini, corrupt audio quarantined + straight to `dlq.voice`).
- Next: build `cmd/transcript-service`, run full Docker unit/build tests, and run the live 4-clip gate twice in a row on Vertex AI `asia-south1`.
- Implemented `backend/cmd/transcript-service` (`labeler.go`, `service.go`, `main.go`, `transcript_test.go`, `live_test.go`): fetches shop mask terms from `record-service`, masks names/labels/phones/emails before calling `FlashLiteLabeler` (`gemini-3.5-flash-lite` in `asia-south1`, bounded concurrency 5), enforces the `0.80` `NOT_BUSINESS` threshold (downgrading lower scores to `NOT_SURE`), redacts personal lines to `[personal, removed]` preserving line IDs, cuts personal audio spans into `audio/clean/...` and deletes `audio/raw/...` (ADR-013), writes `transcripts/clean/...`, and publishes `transcript.cleaned`.
- **P18 verification (all green):**
  - `docker compose --profile test run --rm --build backend-test` (Go 1.22, `-race`, `-cover`): all 28 packages pass (`internal/audio` 72.6%, `internal/mask` 87.8%, `internal/stt` 92.2%, `cmd/voice-service` 45.6%, `cmd/transcript-service` 45.9%, monolith `cmd/server` 82.9%).
  - Live 4-clip gate (`GOOGLE_CLOUD_PROJECT=build-with-gemini-516904 go test -tags=live -run TestLive_P18 -v -count=1 ./cmd/transcript-service`): **passed twice in a row (8/8 clip-runs, 36/36 lines)** — 100% native Devanagari/Bengali script with digits and timestamps, every expected record line labelled `BUSINESS` (`p_nb = 0.00`), 0 false redactions; `bengali-sample-01` greeting safely kept as `NOT_SURE` (`p_nb = 0.85`). Measured table added to [docs/accuracy.md](docs/accuracy.md).
  - Verified `docker build --target service-media` builds cleanly for both `voice-service` and `transcript-service`, and `go vet` / `gofmt` are clean.
- **P18 marked ✅ Done** in [execution-plan.md](execution-plan.md) and [p18-dev.md](p18-dev.md).

## 6 Dec 2026 — P15 re-tested; P19 started: analysis-service

- **P15 small test.** On `main` (`3f40f86`), ran `go test -count=1` on the 9 P15 packages (`internal/contract`, `contract/v4`, `events`, `pubsub`, `gcs`, `db`, `decisions`, `config`, `fakegemini`): **9/9 pass**. Detour: the first run inside the network sandbox failed in `gcs`, `decisions` and `fakegemini` with `connect: operation not permitted`. Those tests open loopback `httptest` servers, so the failures came from the sandbox, not the code. P15 stays **✅ Done**, with the re-test recorded in [execution-plan.md](execution-plan.md) and [p15-dev.md](p15-dev.md). The one open item is still the user's review of the v4 contract.
- Created branch `p19-analysis-service` from `main` (`3f40f86`). Writing to `.git` needed to run outside the sandbox.
- Read the inputs P19 has to fit into:
  - `day.ready` carries `clean_objects` in recording order. Each object is an `evidence.CleanTranscript`: lines with `id`, `role`, `text`, `start_sec`, `end_sec`, `label`, `redacted`.
  - record-service already defines the analysis object it reads (`cmd/record-service/types.go` `AnalysisDocument`): `khata`, `demand` and `feedback` with `line_ids`, `words` and `confirming_line_id`, plus `summary_text`, `summary_language` and `models`. `ValidateAnalysis` fails the **whole** message when one proposal has no `line_ids`, so analysis-service must drop bad proposals before it writes the object.
  - The internal contract has `i11-chat` (`/internal/v1/chat`, with `sources` of kind KHATA/DEMAND/FEEDBACK/HEATMAP/SUMMARY) and `i12-report-text` (`/internal/v1/report-text`).
  - `config.LoadService(AnalysisService)` already wants a database, the internal token and Gemini in `asia-south1`. The database role `galla_analysis` is read-only.
- **Mid-way progress on P19:**
  - Updated `internal/evidence.BuildLineIndex` with `QualifiedLineID("<chunk>:<line>")` so multi-chunk days (where `voice-service` resets `L0001` per chunk) never collide on plain IDs, and ambiguous plain IDs are rejected rather than matched to the wrong chunk.
  - Added `internal/llm/day.go`: `BuildDay` (excludes redacted lines, formats `[L0001/speaker/role] text`, assigns day-local aliases mapped back to real/qualified line IDs), `ExtractDay` + `CheckDay` (requires `lineIds`, clears non-shopkeeper `confirmingLineId` so `record-service` flags `MISSING_CONFIRMING_LINE`, preserves P11 rules for brands/credit cues/native script/no guessing, marks customer & frequent-item hints as spelling-only), `NumbersGrounded` + `SummaryFacts` + `DailySummary` + `ReportText` (ADR-025: code computes numbers, model text with any invented number is refused), and `ChatFacts` (ADR-026: filters returned `sources` to only records actually provided).
  - Implemented `backend/cmd/analysis-service` (`service.go`, `http.go`, `main.go`): consumes `day.ready`, loads clean transcripts in order, reads shop language and hints via `galla_analysis` read-only RLS scope, writes `analysis/<shop>/<date>/<run>.json` with model versions and publishes `analysis.ready`; serves `/health`, `/healthz`, `POST /internal/v1/chat` (with language detection and no-LLM refusal when the shop has no data), and `POST /internal/v1/report-text` behind `X-Internal-Token`. `go vet` is clean across `evidence`, `llm`, `analysis-service`, and `record-service`.
  - Next: write unit tests (evidence multi-chunk, `llm` v4 day extraction/schema/prompts/numbers/chat, `analysis-service` consumer + HTTP + contract schema validation), Postgres `galla_analysis` read-only integration tests, and run the live 4/4 golden fixtures check (`-tags=live`) plus Docker `backend-test`, `backend-integration`, and `service-static` image build.
- **P19 verification (all green):**
  - `docker compose --profile test run --rm --build backend-test` (Go 1.22, `-race`, `-cover`): all **29/29 packages pass** (`internal/evidence` 79.4%, `internal/llm` 84.8%, `cmd/analysis-service` 32.1%, monolith `cmd/server` 82.9%).
  - `docker compose --profile test run --rm --build backend-integration` (Postgres 16, Pub/Sub emulator, `fake-gcs-server`): `cmd/analysis-service` passes alongside all existing integration packages — verified `galla_analysis` is strictly read-only (writes refused on 5 tables), forced RLS prevents cross-shop leaks in hints and chat facts, `i11-chat` and `i12-report-text` pass the frozen P15 v4 JSON Schemas, empty shop returns localized no-data refusal with `sources: []` and zero LLM calls, and `HandleDayReady` publishes schema-valid `analysis.ready`. Stopped test containers cleanly afterward.
  - `docker build --target service-static --build-arg SERVICE=analysis-service backend`: distroless non-root image builds cleanly.
  - Live golden fixtures (`GOOGLE_CLOUD_PROJECT=build-with-gemini-516904 go test -tags=live -run Live -v -count=1 ./internal/llm/`, Vertex AI `gemini-3.5-flash` in `asia-south1`): **4/4 PASS** for v3 `Extract` and **4/4 PASS** for v4 `ExtractDay` (every record passed `evidence.CheckLines` with valid `line_ids` and exact shopkeeper `confirming_line_id`; `no-speech` made 0 calls). Detour: `gcloud` was at `/Users/debashis/google-cloud-sdk/bin`, which needed to be added to `PATH` for the live OAuth token helper.
  - `go vet ./...`, `go vet -tags=integration ./cmd/analysis-service/...`, `go vet -tags=live ./internal/llm/...`, and `gofmt` are clean.
- **P19 marked ✅ Done** in [execution-plan.md](execution-plan.md) and [p19-dev.md](p19-dev.md).

## 6 Dec 2026 — P20 started: api-gateway (GraphQL + REST on GKE)

- Committed P19 locally on `p19-analysis-service` as `b54fde3` and created branch `p20-api-gateway` from it so all four v4 backend services (`voice`, `transcript`, `analysis`, `record`) are available on the branch for end-to-end testing.
- Key design notes before writing code:
  - `api-gateway` runs in the `service-static` distroless image (no shell, no `ffprobe` binary), so `POST /v1/uploads/{id}/complete` uses a pure-Go audio header validator covering all 7 accepted codecs (`audio/mpeg`, `audio/mp4`, `audio/aac`, `audio/wav`, `audio/webm`, `audio/ogg`, `audio/flac`), plus optional `ffprobe` when present on PATH.
  - `galla_gateway` has `SELECT, INSERT, UPDATE` (no `DELETE`) on `shops`, `users`, `shop_members`, `devices`, `upload_intents`, `chat_messages`, `INSERT` on `audio_chunks` & `processing_runs`, and `SELECT` on all business tables and `audit_log`. Revoking the agent account sets `pass_hash = NULL` so `accountLive` immediately invalidates existing agent tokens without needing `DELETE`. After `addCustomer` via `record-service`, the gateway reads `audit_log.record_id` for the returned `auditId` to fetch the exact new customer row cleanly.
  - Unsigned emulator tokens (`IDENTITY_EMULATOR_HOST`) are refused whenever `GALLA_ENV` is `staging`/`prod` or `KUBERNETES_SERVICE_HOST` is set.
- **Mid-way progress on P20:**
  - Extended `internal/config/services.go` with `GatewayAuth` + `LoadGatewayAuth` and added the `KUBERNETES_SERVICE_HOST` / deployed-env refusal for `IDENTITY_EMULATOR_HOST` so unsigned emulator tokens can never be accepted on GKE.
  - Implemented `backend/cmd/api-gateway` (`service.go`, `auth.go`, `uploads.go`, `graphql_parse.go`, `graphql.go`, `main.go`):
    - Cloud SQL accounts (`EnsureJudge`, `EnsureAgent`, `signInWithGoogle`, `registerShop`, `signInWithPassword`, `login`) with per-request `accountLive` checks under `galla_gateway` RLS.
    - Signed REST uploads (`POST /v1/uploads`, `POST /v1/uploads/{id}/complete` with SHA-256 verification, audio header probing, quarantine on 415 `BAD_AUDIO`, 409 `CHECKSUM_MISMATCH`, 410 `EXPIRED`, 413 `PAYLOAD_TOO_LARGE`, 415 `UNSUPPORTED_CODEC`, 200 duplicate) plus legacy `POST /api/upload/chunk`.
    - Full v3 + v4 GraphQL dispatch: async `triggerProcessing` (`processing_runs` + `day.close`), `processingStatus` with `stageCounts`, `needsReview` / `khataLedger` with nullable `customer`, `candidates`, and 10-minute signed `evidence.audioUrl` (own shop + `BUSINESS`/`NOT_SURE` spans only), `transcripts` with per-line labels, `customers`, `heatmap`, `dailySummaries`, `approveAllClear`, `selectCustomer`, `addCustomer`, `addCustomerLabel`, `sendChatMessage` (via `analysis-service` + `chat_messages`), and strict `FORBIDDEN` on every mutation/upload for the read-only agent role.
    - Public `/health` + `/healthz` reporting `{status, mock, gemini, decisions, db, pubsub}`. `go vet` and `gofmt` clean.
  - Next: write config tests, offline unit tests, and full Postgres 16 + Pub/Sub + GCS integration tests (including ported auth/judge/agent/session/isolation tests, all v4 REST `r01`–`r09` & GraphQL `g01`–`g12` & v3 contract examples, RLS second-barrier test, and full local v4 pipeline test across `api-gateway` + `voice` + `transcript` + `analysis` + `record`), then deploy an independent test subagent before hand-off.
- **Independent QA & Security Verification (separate subagent):**
  - First pass built and ran all 5 real v4 binaries (`api-gateway`, `record-service`, `analysis-service`, `voice-service`, `transcript-service`) under non-superuser Postgres 16 roles (`galla_gateway`, `galla_record`, `galla_analysis`) with Pub/Sub emulator and `fake-gcs-server`. It confirmed auth/RLS/write-barriers/5-service interoperability and caught 2 Critical + 6 Major issues:
    1. *(Critical)* `hydrateSession`/`querySessions` fell back to `raw_transcript_path` when `clean_transcript_path` was null — fixed to serve `clean_transcript_path` exclusively and never fabricate `"BUSINESS"`.
    2. *(Critical)* Changing `AGENT_SHOP_ID` left old-shop agent JWTs live and logged new logins into the old shop — fixed in `accountLive` and `handleLogin` to bind `user-agent` strictly to `s.Agent.Enabled() && s.Agent.ShopID`.
    3. *(Major)* `processingStatus.stageCounts` dropped `record-service` chunk-status keys (`RECEIVED`/`TRANSCRIBED`/`CLEANED`) — fixed to derive `stageCounts` from live `audio_chunks` mapped to `ProcessingStage` with fallback key mapping.
    4. *(Major)* `createUploadSession(deviceId)` did not verify shop ownership / `ACTIVE` status — fixed to reject wrong-shop or revoked devices with `FORBIDDEN`.
    5. *(Major)* `demandBoard`/`feedbackBoard` ignored `period`/`date` — fixed to filter by `periodWindow(period, date)` while `dashboard` keeps shop-wide top 5.
    6. *(Major)* `signEvidenceAudio` allowed empty `Label` and raw-audio fallback on chunks with redacted lines — fixed to require strict `BUSINESS`/`NOT_SURE` and refuse `audio/raw/` fallback whenever any chunk line is redacted.
    7. *(Major)* `handleCompleteUpload` buffered 50 MiB in RAM and set `completed_at` before Pub/Sub publish; legacy upload accepted `REVOKED` devices — fixed to stream SHA-256 + 64 KiB header, publish before marking `completed_at` (and re-publish `RECEIVED` legacy duplicates), and reject `REVOKED`/malformed devices.
    8. *(Major)* Added explicit `WHERE shop_id = $...` to all SQL queries (first barrier before RLS second barrier) plus v3 contract operation parity tests and minor fixes (`chatHistory` latest-N ordering, `updateKhataEntry` clearing `dueHint`, `heatmap` `from > to` validation & ISO-week query, `PubSub == nil` guards).
- **P20 final verification (all green):**
  - `docker compose --profile test run --rm --build backend-test` (Go 1.22, `-race`, `-cover`): **30/30 packages pass**.
  - `docker compose --profile test run --rm --build backend-integration`: **all integration suites pass** (including all P20 regression tests and v3 parity checks).
  - Independent verifier re-verified all fixes in code and live against compiled binaries: **Verdict: PASS (10/10 adversarial scenarios passed, 0 Critical/Major remaining)**.
  - `docker build --target service-static --build-arg SERVICE=api-gateway backend`: distroless non-root image builds cleanly; test containers stopped.
- **P20 marked ✅ Done** in [execution-plan.md](execution-plan.md) and [p20-dev.md](p20-dev.md).

## 6 Dec 2026 — Custom domain `galla-ai.in` for the judges (on `p20-api-gateway`, not applied)

- **Goal:** judges get real URLs instead of `*.sslip.io`. The dashboard is on `https://galla-ai.in` and `https://www.galla-ai.in`, mobile web is on `https://m.galla-ai.in`, and the API is on `https://api.galla-ai.in`. Everything is served by the existing GKE prod Ingress. The sslip.io hosts stay as the fallback.
- **DNS (operator, Hostinger hPanel):** nameservers stay at Hostinger (`*.dns-parking.com`). Before the change, `@` pointed at the Hostinger parking IP `2.57.91.91`, `www` was a CNAME to `@`, there was no AAAA or CAA record, and mail was off (null MX, `v=spf1 -all`), so repointing `@` was safe. The operator changed `@` to `136.81.130.241` (the prod static IP `galla-ingress-prod`) and added A records `m` and `api` with the same IP. Checked with `dig` locally and against `8.8.8.8`: all four names return `136.81.130.241`. No CAA record means Google may issue the managed certificate.
- **Terraform** (`gke_enabled` track only; no Cloud Run change):
  - `modules/ingress_ip` gets optional `domain` (validated host name), mobile sslip hosts `m.<prod ip>` and `m-staging.<staging ip>`, and output `domain_hosts` (`api`, `web` apex, `www`, `mobile`).
  - `envs/demo` gets `custom_domain` (set to `galla-ai.in` in the git-ignored `terraform.tfvars`, with an example line in `terraform.tfvars.example`) and output `gke_domain_hosts`. `local.gke_web_hosts` now holds the app and mobile sslip hosts for both environments, plus `galla-ai.in`, `www.galla-ai.in` and `m.galla-ai.in`. They feed the Identity Platform authorized domains and the browser key's `https://<host>/*` referrers. The API host runs no sign-in, so it isn't listed.
  - Plan: after the operator installed Terraform (1.17.3, `/opt/homebrew/bin`), I ran `make -C deploy gke-plan PROJECT=build-with-gemini-516904` with `USER_PROJECT_OVERRIDE=true`, `GOOGLE_BILLING_PROJECT=build-with-gemini-516904` and the Keychain secrets (`galla-agent-password`, `galla-oauth-client-secret`) as environment variables only. Result: **0 to add, 2 to change, 0 to destroy**, and `gke_plan_check.py` ok. `google_apikeys_key.web` gains 5 referrers and `google_identity_platform_config.this` gains 5 authorized domains: `m.136.81.130.241.sslip.io`, `m-staging.136.68.87.10.sslip.io`, `galla-ai.in`, `www.galla-ai.in` and `m.galla-ai.in`. It also shows the recurring empty phone sign-in block, as in P16. **U10 approved by the operator; applied** the saved plan with `terraform apply gke.tfplan` (no interactive KEDA apply; `make gke-infra` would run one). Result: 0 added, 2 changed, 0 destroyed. The used `gke.tfplan` was removed.
  - **Live check:** the Identity Toolkit admin API now lists 10 authorized domains, including `galla-ai.in`, `www.galla-ai.in`, `m.galla-ai.in`, `m.136.81.130.241.sslip.io` and `m-staging.136.68.87.10.sslip.io`. The browser key's referrers include the same 5 as `https://<host>/*`. `terraform output gke_domain_hosts` returns `api.galla-ai.in`, `galla-ai.in`, `www.galla-ai.in` and `m.galla-ai.in`.
  - **Read-only follow-up plans:** `envs/demo-k8s` (KEDA) shows **No changes**. `envs/demo` shows only the recurring empty phone sign-in block (1 in-place, the same no-op as in P16), with nothing else pending.
- **Kubernetes:**
  - New `mobile-web` Deployment (Expo web export behind nginx, port 5173, non-root UID 101, read-only root), Service (NEG, shares the `web-health` BackendConfig), ServiceAccount (no Workload Identity), HPA 2–4, PDB, and load-balancer NetworkPolicy access.
  - The base Ingress and `galla-cert` get `MOBILE_HOST`.
  - The prod-only `components/custom-domain` patches the Ingress with 4 rules (apex and www → `web`, `m` → `mobile-web`, `api` → `api-gateway`) and adds a separate `galla-cert-domain` ManagedCertificate (`networking.gke.io/managed-certificates: galla-cert,galla-cert-domain`). A domain whose DNS is wrong can then only hold back its own certificate.
  - `hosts.env` gets `MOBILE_HOST` (both environments) and `DOMAIN_{WEB,WWW,MOBILE,API}_HOST` (prod). `k8s/check.sh` also fails on any of these placeholders left in the render.
- **Build and release:**
  - `mobile/Dockerfile` gets a `serve` target: `EXPO_PUBLIC_GALLA_API_URL` and the Firebase public settings are baked at export, then served by nginx with `mobile/nginx.conf` (SPA fallback, and a 404 for a missing `_expo/` bundle).
  - `mobile/.dockerignore` now drops `.env*` so a local emulator URL can never reach an image.
  - `cloudbuild-gke.yaml` builds, pushes and releases `mobile-web`, and its substitution check accepts `https://api.<domain>` as well as `https://api.<ip>.sslip.io`.
  - `skaffold.yaml` adds the `mobile-web` artifact and the `m.` sslip host to verify. The domain is left to `gke-smoke`, because its certificate can take 15–60 min on the first rollout.
  - The new `deploy/k8s_hosts.py` (reads `gke_hosts` and `gke_domain_hosts`) replaces the inline Python of `make k8s-hosts`. `make release` uses it to bake `https://api.galla-ai.in`, and `make gke-smoke GKE_ENV=prod` uses it to check the sslip and domain hosts.
- **Verification (offline):**
  - Terraform 1.14 in Docker, on a scratch copy so the real `.terraform` stays untouched: `fmt -check` clean, `envs/demo` `validate` ok, `tflint --recursive` clean, `modules/ingress_ip` tests **3/3**, `envs/demo/tests/gke.tftest.hcl` **3/3** (new: mobile host may sign in; `custom_domain` puts the apex, www and m in the authorized domains, but not api).
  - The full `envs/demo` suite gives 14 passed and 2 failed. The same 2 (`full_deploy_without_app_id`, `env_d02_plan_unknowns`) fail on a `git archive HEAD` copy, because they need `agent/` outside the Terraform tree.
  - `deploy/k8s/check.sh`: staging 52 and prod 56 objects, no placeholders, kubeconform **108/108**, conftest **19/19**. The rendered prod Ingress has 7 rules, and `galla-cert-domain` lists `galla-ai.in`, `www.galla-ai.in`, `m.galla-ai.in` and `api.galla-ai.in`.
  - `docker build --target serve mobile` succeeded. The container was run as UID 101 with a read-only root and writable `emptyDir`-like mounts: `/healthz`, `/` and `/today` return 200 `text/html`, a missing `_expo` bundle returns 404, and `https://api.galla-ai.in` is in the entry bundle. In plain Docker, the default `--tmpfs` mode refused nginx's cache directory; Kubernetes `emptyDir` is world-writable, so this does not apply on GKE.
  - `k8s_hosts.py` with a stubbed `terraform`: `write` reproduces the committed `hosts.env` and `skaffold.yaml` (also from `203.0.113.x` placeholders). `api-url` gives `https://api.galla-ai.in`, or the sslip host without a domain. `smoke prod` lists 7 URLs. It refuses a missing or malformed `gke_domain_hosts`.
- **Fixed (P16 bug), with the operator's approval:** `CLOUDSQL_CONNECTION_NAME` in both `overlays/{prod,staging}/settings.env` was `/Users/debashis/myfolder/test_repos/voice-book-keeper/deploy/k8s/build-with-gemini-516904sia-south1:galla-pg`. That is zsh's `:a` (absolute path) modifier applied to `$PROJECT:asia-south1` in a one-off shell command; no repository code writes it. Both now hold `build-with-gemini-516904:asia-south1:galla-pg`, which matches `terraform output -raw cloudsql_connection_name`. `deploy/k8s/check.sh` gets a guard: each overlay's value must be `<project>:<region>:<instance>`, and the old value is rejected. The rerun is green (connection names ok, kubeconform 108/108, conftest 19/19). Without this fix, the Cloud SQL Auth Proxy sidecars of the 5 database workloads could not have connected.
- **Next, in order:**
  1. ~~U10 → apply the Identity Platform domains and referrers~~ ✅ done.
  2. P21 clients and the P22 release.
  3. Wait for `kubectl -n galla describe managedcertificate galla-cert-domain` to show `Active`.
  4. `make -C deploy gke-smoke GKE_ENV=prod`.
  5. Judge email/password sign-in on `galla-ai.in` and `m.galla-ai.in`, and the Google popup on `galla-ai.in`.
  6. Release APK at `m.galla-ai.in`.
  7. README "For judges".
  - The OAuth web client needs no change: the Firebase popup uses the `build-with-gemini-516904.firebaseapp.com/__/auth/handler` redirect that is already registered.
