# Galla AI judge demo runbook

| Surface | URL |
|---|---|
| Landing page | [galla-ai.in](https://galla-ai.in) |
| Dashboard sign-in | [galla-ai.in/auth](https://galla-ai.in/auth) (pages under `/dashboard/<page>`) |
| Mobile web | [m.galla-ai.in](https://m.galla-ai.in) |
| Gateway | [api.galla-ai.in](https://api.galla-ai.in/health) |

## Before switching judges to GKE

Run the staging signed-upload and browser checks, then score each of the four clips using the locked expectations. Confirm at least three clips pass and no expected-record line was removed. Present the exact Cloud Deploy release for U10 approval. On production, wait for the schema Job to complete and for `galla-cert-domain` and `galla-cert` to become Active. Read the saved import counts and obtain U11 before loading the production account data. [Locked accuracy expectations](../audio-sample/expected.md)

```bash
kubectl -n galla wait --for=condition=complete job/migrate --timeout=240s
kubectl -n galla logs job/migrate -c migrate
make -C deploy gke-smoke PROJECT=build-with-gemini-516904 GKE_ENV=prod
bash deploy/judge-migration.sh import-dry-run
# After U11 approval
bash deploy/judge-migration.sh import
```

Start with `GALLA_MIGRATE_IMAGE` set to the full production release `migrate@sha256:…` image reference. The current local dry-run counts are one shop, one user, one membership, and two devices. Confirm the gateway's judge session resolves to `shop-c57d64faaf61`.

## Open a judge session

From the repository root, capture the session in your shell. Keep the password and tokens out of the terminal output and shell tracing.

```bash
export GALLA_API_URL=https://api.galla-ai.in
export GALLA_JUDGE_EMAIL=judge@demo.galla.app
export GALLA_FIREBASE_API_KEY="$(terraform -chdir=deploy/terraform/envs/demo output -raw firebase_api_key)"
session="$(GALLA_JUDGE_PASSWORD="$(security find-generic-password -s galla-judge-password -w)" \
  python3 scripts/judge-session.py)"
export GALLA_TOKEN="$(jq -er .token <<<"$session")"
export GALLA_SHOP_ID="$(jq -er .shopId <<<"$session")"
unset session
```

## Load and check the demo

Run `scripts/demo-load.sh` using the judge session, then run `scripts/demo-load.sh --check`. Optionally set `GALLA_DATE` to the demo date in India and reuse it for every check. The loader adds the two Shyam customers as **owner-entered** setup. It uploads and processes the four recordings on different dates through the public gateway.

| Clip | Shop time |
|---|---|
| `hindi-sample-00.mp3` | Six days earlier at 09:10 |
| `bengali-sample-00.mp3` | Five days earlier at 18:40 |
| `hindi-sample-01.mp3` | Three days earlier at 10:30 |
| `bengali-sample-01.mp3` | One day earlier at 19:15 |

The loader uses the owner's decisions to approve exact evidence-backed matches. Expect dues for Ramesh ₹500, Gupta ji ₹300, Chaudhary babu ₹100, Montu kaku ₹50, and Rahul ₹30. Mishra ji has a ₹200 advance and Mitra babu a ₹500 advance. Three entries remain in review for the unclear Gupta amount and the two ambiguous Shyam matches. Expect unmet Pepsodent demand and negative quality feedback for methi, toothpaste, and salt. Record model omissions in the run results.

For the production accuracy run, use a separate test shop with one clip per shop date. Capture `scripts/upload-samples.sh <clip>` stdout for records and labels and stderr for observed stage timing. Compare with the locked expectations. Use the test shop for fresh uploads after the judge demo is loaded. [Accuracy results](accuracy.md)

## Reset or fall back

When the judge shop is idle and you intend to discard its current demo activity, run `scripts/demo-load.sh --reset shop-c57d64faaf61` with the production token and migrator digest. The command runs the reset Job, clears Storage objects in the judge shop's audio, transcript, analysis, and quarantine prefixes using the operator's Storage permissions, then reloads the clips. Check with `scripts/demo-load.sh --check`.

Keep the existing Cloud Run service available before the two successful GKE smoke and demo-state checks and the approved retirement. Use its URLs from Terraform's `web_url` and `api_url` outputs if rollback to the existing deployment is required. After retirement, roll back through Cloud Deploy to a verified GKE release. The original data bucket and `store.json` are the archive.
