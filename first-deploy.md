# Galla first deployment

## Scope and starting state

- Project `build-with-gemini-516904`, region `asia-south1`. Follow the P10 sequence in [execution-plan.md](execution-plan.md). Review each Terraform apply under U6.
- The judge experience keeps Google sign-in and adds email/password to the dashboard and mobile. The password path uses a pre-provisioned Identity Platform account and a dedicated shop. Google keeps its existing shop setup. The judge password stays out of the repository, Terraform, and the API.
- P9 landed in `234cc1c`. Its handoff records offline Terraform checks and no cloud apply. The live project check found billing enabled and the Cloud Run Admin API disabled.
- The current Cloud ADC account passed all ten checked rollout permissions, including enabling APIs, creating the state bucket, and provisioning Identity Platform users.
- Parallel work covers the dashboard, mobile, and Terraform. The API verifies the password-provider ID token, checks the configured judge UID and email, and issues a session for the persisted demo shop.

## Deployment log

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
