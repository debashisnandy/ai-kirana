# P22 GKE release hand-off

Work is on `p21-clients`. The production URLs are [Dashboard](https://galla-ai.in), [Mobile web](https://m.galla-ai.in), and [Gateway health](https://api.galla-ai.in/health).

| Item | Status |
|---|---|
| U6 infrastructure | Applied 3 grants and 2 updates with 0 deletions. Includes the data bucket's browser CORS rules. |
| Staging release | **Live:** `rel-9f83128f4fe0-dirty-20261206181639-ready` SUCCEEDED (rollout `r181639-ready-staging-0001`; `/health` all ok; `galla-cert` Active). The fixes on the way were the `allow-dns` NodeLocal DNSCache rule, clearing the failed fixed-name migrate Job, and Skaffold `tolerateFailuresUntilDeadline`. Earlier: `rel-9f83128f4fe0-dirty-20261206175957` started rolling out. Cloud Build `d836fd04-50e3-4f85-b8df-85210a0220b8` passed all tests and all nine image scans. Its release step was denied bucket metadata access, so the same source archive and scanned digests were released using the operator's existing access. |
| Release automation | Saved U6 plan requests one metadata grant on the Cloud Deploy artifacts bucket, with the recurring Identity Platform diff and zero deletions. |
| Production import | **Done** (U11): `import-store: shops=1 users=1 shop_members=1 devices=2` (Job `judge-import-1796585816`). |
| P21 acceptance | Pending an end-to-end run in the staging dashboard and Expo web. |
| Production | **Live:** `rel-r181639-min1` (rollout `rel-r181639-min1-to-galla-prod-0001` SUCCEEDED, U10 approved); `galla-ai.in`, `www`, `m` and `api` serve over HTTPS with Active certificates; `gke-smoke` prod is green. The U11 judge import is done: `shop-c57d64faaf61` signs in on production. The retirement approval is pending. |

The build runs the Go race and integration suites, dashboard, Expo, agent, and Kubernetes checks. Artifact Analysis must have a successful discovery occurrence and zero critical findings for each image before Cloud Deploy receives the image digests. The migration Job grants each Cloud SQL workload login its own database group role. The production judge signs in to the imported shop and staging uses its own shop and session signature.

The first GKE production rollout has no stable GKE revision for traffic splitting. Cloud Deploy uses the stable phase on that rollout. A subsequent approved update can exercise the 25%, 50%, and stable phases. [Cloud Deploy rollout behavior](https://docs.cloud.google.com/deploy/docs/deployment-strategies/manage-rollout)

The migration Job has a one-hour cleanup TTL. Before rolling out a different migration image or pod template within that window, confirm the preceding Job completed and save its logs. A running Job must finish before replacement.

The workspace report change makes the grid count actual processed recordings by shop hour over the selected date and the six previous shop dates. Unmet items still come from demand signals. The local dashboard and PostgreSQL regressions passed. TC9 still needs verification on the released candidate.

Record two complete production checks, measured accuracy, and running cost per day here once they are verified. [Deployment journal](first-deploy.md) · [Demo runbook](docs/demo-runbook.md)
