# P16 — GKE infrastructure (Terraform, Kubernetes, Cloud Deploy): hand-off

**Status: 🟡 Built and checked (6 Dec 2026), not applied.** Branch `p16-gke-infra` (on main `38831a3`), pushed as `ce51433`.
`make -C deploy check` is green. Two items are open: **U9**, the Decisions API key, and **U10**, your review and apply of the plan.
After the apply, the remaining "Done when" checks are: KEDA Ready, a pod reaching Cloud SQL, and a message reaching its DLQ after 5 attempts.

## What was built

| Part | Files | Tests |
|---|---|---|
| VPC, subnet (pod and service ranges), Private Google Access, Cloud NAT (outbound only), Private Service Access | `terraform/modules/network` | 2 |
| Regional Autopilot `galla`, private nodes, DNS endpoint only (IP endpoints closed), node account, Secret Manager add-on, `REGULAR` channel, deletion protection | `modules/gke` | 1 run, 8 asserts |
| Cloud SQL `galla-pg`, PostgreSQL 16, private IP only, IAM auth, PITR, deletion protection (Terraform and API), databases `galla` and `galla_staging`, IAM users, `galla_migrator` password in Secret Manager | `modules/cloudsql` | 1 run, 9 asserts |
| 6 topics, 7 consumer subscriptions (DLQ after 5 attempts, backoff 10–600 s), 7 DLQ topics plus `dlq-<sub>` subscriptions, Mumbai-only storage, per-topic and per-subscription IAM, Pub/Sub agent DLQ rights; `stg-` instance for staging | `modules/pubsub` | 3 |
| `day.close` at 00:05 Asia/Kolkata, kind `scheduled`, shop `*` (prod and staging) | `modules/scheduler` | 1 |
| 10 service accounts, Workload Identity per namespace, least-privilege roles (none broad) | `modules/gke_iam` | 1 run, 12 asserts |
| `galla-gemini-decisions-api-key` (secret only; its value comes from `make decisions-key`) and `galla-internal-api-token` (generated) | `modules/gke_secrets` | 1 |
| Two global IPs and the four sslip.io hosts | `modules/ingress_ip` | 1 |
| Cloud Deploy `galla`: staging, then prod with approval, canary 25 → 50 → 100 on `api-gateway`, verify after each phase; private artifact bucket | `modules/clouddeploy` | 2 |
| Wiring behind `gke_enabled` (default false); GKE APIs; app hosts added to sign-in domains and key referrers | `envs/demo/gke.tf`, `main.tf`, tests `gke.tftest.hcl` | envs/demo 78 |
| KEDA 2.21.1 via Helm, operator as `galla-keda` (Workload Identity), reached through the DNS endpoint | `envs/demo-k8s` (own state prefix `galla/demo-k8s`) | 2 |
| 7 Deployments, Auth Proxy 2.28.2 as a native sidecar (gateway, analysis, record, dlq), Services with NEG, NetworkPolicies (default deny), PDBs, HPAs, KEDA ScaledObjects, Ingress, ManagedCertificate, FrontendConfig, BackendConfigs, migrate Job, SecretProviderClasses | `deploy/k8s/base`, `components/settings`, `overlays/{prod,staging}` | kubeconform 98/98 |
| Policy: resources, probes, non-root, read-only root, no privilege or capabilities, no hostPath or hostNetwork, no `:latest`, no Kubernetes Secrets, default deny per environment, every Deployment autoscaled, Workload Identity annotation shape | `deploy/k8s/policy/galla.rego`, `deploy/k8s/check.sh` | conftest 19/19 |
| Skaffold render, deploy and verify (HTTPS health on the environment's hosts) | `deploy/skaffold.yaml` | `skaffold diagnose` and `render`, both profiles |
| Release build: tests (unit, integration, frontend), 8 images, explicit push, `gcloud deploy releases create` | `deploy/cloudbuild-gke.yaml` | structure checked |
| Plan gate: refuses any delete or replace, and any update outside Identity Platform | `deploy/gke_plan_check.py` | good and bad plans |
| Secrets read from mounted files (`<KEY>_FILE`) | `backend/internal/config/secretfiles.go` | 3 unit tests |

Makefile targets:
- **Setup:** `gke-plan`, `gke-infra`, `decisions-key`, `gke-creds`.
- **Checks and hosts:** `k8s-check`, `k8s-hosts`.
- **Rollout:** `release`, `promote`, `gke-smoke` (`GKE_ENV=staging|prod`).
- **Retirement:** `cloudrun-retire` (plan only).

Every GKE target refuses `AUTO_APPROVE`. `gke-plan`, `gke-infra`, `release` and `cloudrun-retire` also refuse to run unless `terraform.tfvars` sets `gke_enabled = true`.

The `envs/demo` lock file now also has `darwin_arm64` and `darwin_amd64` checksums, with the same versions as before. `envs/demo-k8s` has its own lock with three platforms.

## How to apply (U9, U10)

```bash
# terraform.tfvars: gke_enabled = true   (keep it there; with false, a later apply would plan to remove the track)
export TF_VAR_agent_password=...        # as for every envs/demo apply
make -C deploy gke-plan PROJECT=build-with-gemini-516904   # prints counts by module; refuses deletes and replaces
# review the plan (U10), then:
make -C deploy gke-infra PROJECT=build-with-gemini-516904  # applies that saved plan, then asks about KEDA
make -C deploy decisions-key PROJECT=build-with-gemini-516904   # U9: Keychain -> Secret Manager
make -C deploy k8s-hosts PROJECT=build-with-gemini-516904       # real sslip.io hosts into overlays and skaffold.yaml; commit them
make -C deploy gke-creds PROJECT=build-with-gemini-516904
```

The only expected in-place updates are on Identity Platform: the two app hosts join the authorized domains and the browser key's referrers. Everything else is an add.

Still to verify after the apply (the P16 "Done when" items):
1. `kubectl -n keda get pods` shows them Ready.
2. A debug pod with the proxy sidecar, running as `record-service`, can run `SELECT 1`.
3. A message published to a subscription and nacked 5 times shows up on `dlq.<sub>` (`gcloud pubsub` commands).

## Resources and names

| Kind | Name |
|---|---|
| Cluster | `galla` (asia-south1, Autopilot); namespaces `galla`, `galla-staging`, `keda` |
| Cloud SQL | `galla-pg`; databases `galla`, `galla_staging`; connection `PROJECT:asia-south1:galla-pg` |
| Accounts | `galla-gw`, `galla-voice`, `galla-transcript`, `galla-analysis`, `galla-record`, `galla-dlq`, `galla-migrate`, `galla-keda`, `galla-deploy`, `galla-gke-node` |
| Topics | `audio.uploaded`, `transcript.ready`, `transcript.cleaned`, `day.close`, `day.ready`, `analysis.ready`, plus `dlq.<sub>`; staging adds the `stg-` prefix |
| Subscriptions | `voice`, `transcript`, `record-status`, `record-status-cleaned`, `record-day`, `analysis`, `record`; DLQ readers `dlq-<sub>` |
| Secrets | `galla-gemini-decisions-api-key`, `galla-internal-api-token`, `galla-db-migrator-password` (plus the existing `galla-jwt-secret`, `galla-agent-password`) |
| IPs and hosts | `galla-ingress-prod` → `api.<ip>.sslip.io`, `app.<ip>.sslip.io`; `galla-ingress-staging` → `api-staging.<ip2>…`, `app-staging.<ip2>…` |
| Pipeline | `galla` with targets `galla-staging`, `galla-prod`; bucket `PROJECT-galla-deploy-artifacts` |
| Schedules | `galla-day-close`, `galla-stg-day-close` |

## Costs (estimates for asia-south1; check them with the pricing calculator before the apply)

| Item | While running, about per month |
|---|---|
| Autopilot cluster fee | $73. The free tier credit ($74.40 per billing account) covers one cluster. |
| Autopilot pods at idle: prod gateway ×2, web ×2, analysis, record; staging at its floor; KEDA. About 3 vCPU and 4 GB requested. Voice, transcript and dlq scale to 0. | $110–140 |
| Cloud SQL `db-custom-1-3840`, zonal, 10 GB SSD, backups | $55–70 |
| 2 HTTPS load balancers (forwarding rules), 2 global IPs | $40–45 |
| Cloud NAT, Pub/Sub, Scheduler (3 free jobs), Secret Manager, Artifact Registry scanning | under $10 |
| **Total** | **about $215–265** (Cloud Run stays as it is until P22) |

## Pause levels (cheapest first)

1. **Workloads off:**
   - Remove the HPAs, because an HPA cannot go to 0: `kubectl -n galla delete hpa --all` (and the same for `galla-staging`).
   - Scale to 0: `kubectl -n galla scale deploy --all --replicas=0` (both namespaces).
   - Pause KEDA: `kubectl -n galla annotate scaledobject --all autoscaling.keda.sh/paused-replicas=0` (both namespaces).
   - The next release puts everything back.
   - This saves most of the pod cost. The cluster fee, SQL and the LBs keep running.
2. **Load balancers off:** `kubectl -n galla delete ingress galla` (both namespaces). The static IPs stay, so the hosts survive. This saves about $36.
3. **Cloud SQL stopped:** `gcloud sql instances patch galla-pg --activation-policy=NEVER`. Only storage and backups are billed, and `ALWAYS` brings it back.
4. **Remove parts with Terraform:**
   - The cluster and the SQL instance are deletion-protected. To remove them, first apply `deletion_protection = false` on purpose.
   - Then run `terraform destroy -target=module.<name>`, one module at a time.
   - `gke_enabled = false` plans to remove the whole track.

## Decisions taken in P16 (please review)

1. **Same root, behind a switch.** The GKE track lives in `envs/demo` behind `gke_enabled`, so the plan with the switch off is unchanged. Its APIs are enabled there too, not in bootstrap, so nothing outside the switch changes. KEDA has its own root because it needs the cluster to exist first.
2. **The Decisions key never enters Terraform.** The plan said to pass it as `TF_VAR_gemini_decisions_api_key`. Instead, Terraform creates the empty secret and `make decisions-key` adds the version straight from the Keychain with `gcloud`. So the key is never in Terraform state, and a later apply without the key cannot remove it.
3. **Secrets reach pods as files** through the GKE Secret Manager add-on (SecretProviderClass, provider `gke`). No Kubernetes Secret holds a value, and the policy refuses one. Services read `<KEY>_FILE` through `config.WithSecretFiles`.
4. **record-service keeps at least 1 replica, not 0** (the plan said 0–3). It answers synchronous `/internal/v1` calls (decisions, mask terms), so it cannot wait for a cold start.
5. **No `deploy/clouddeploy.yaml`.** The pipeline is defined once, in `modules/clouddeploy`, so there is no second definition to drift.
6. **Ingress hosts.** Until `make k8s-hosts` runs, the hosts are placeholders on the documentation range `203.0.113.x`. `k8s-hosts` writes the real ones into both `hosts.env` files and the Skaffold verify step.
7. **Egress.** "Egress to Google APIs only" is approximated as TCP 443 to non-private addresses, plus the metadata server. Restricting by name would need FQDN network policies, which are a GKE Enterprise feature.

## Notes for the next phases

- **P17:**
  - Every service, including the pure consumers, must serve `GET /health` on `PORT` (8080). The probes use it.
  - Each service's `main` calls `config.CheckSecretFiles`, then `config.LoadService(s, config.WithSecretFiles(os.Getenv, os.ReadFile))`.
  - `cmd/migrate` connects as `DB_USER=galla_migrator` with `DB_PASSWORD_FILE`, through the proxy on `127.0.0.1:5432`.
  - dlq-handler reads 7 subscriptions, `dlq-<sub>`, named in env `DLQ_*_SUBSCRIPTION`. `events.SubDLQ = "dlq"` must change to that list.
  - Consumers can take their subscription names from the `*_SUBSCRIPTION` env.
  - The scheduled `day.close` body is fixed, so it is keyed by publish time, not by `message_id`.
- **P18:** voice and transcript run with a read-only root and a 2 GiB `/tmp`. The Decisions key comes from `DECISIONS_API_KEY_FILE`.
- **P21:**
  - The web image still runs `nginx:alpine` as uid 101 with emptyDirs. Move it to an unprivileged nginx base.
  - Move the API URL to runtime config. Today it is baked in at build time, so one image cannot be promoted from staging to production.
- **First release:**
  - Not yet proven: that Cloud Deploy can reach the DNS endpoint. If it cannot, the plan's fallback is a Cloud Build private pool. **Stop and ask** before opening the endpoint.
  - `make release` fails until P17–P19 add `backend/cmd/<service>`.

## Open items

- U9 (key in the Keychain, then `make decisions-key`) and U10 (review `make gke-plan`, then `make gke-infra`), followed by the three post-apply checks above.
- The old `cloudbuild.yaml` structure check is skipped on this Mac because PyYAML is not installed. `cloudbuild-gke.yaml` was checked in a container.
- Pushed on `p16-gke-infra` (`ce51433`), not merged to main.
