# P21 Galla AI clients

## Changes

- The dashboard simulator, Expo recorder and sample loader use the gateway's signed create, PUT and complete flow. Each recorder resolves its install ID through the public device API. The Expo queue retains its source bytes until the gateway acknowledges completion or an existing duplicate.
- The dashboard and mobile poll the active shop day. Both show review reasons, customer candidates with balances, clear-entry approval and bounded evidence playback. The dashboard also supports customer labels, customer creation, transcript labels and redactions, a weekly heatmap and top unmet demand.
- The P22 demo loader uses public GraphQL and signed uploads. It checks for a unique evidence-backed match before approving each requested record. Its read-only `--check` reports missing or unexpected demo state.
- Galla AI is the browser, login, mobile wordmark and Expo display name. Removed the hard-coded `হালখাতা` ornament from the dashboard and Expo headers and login screens.
- The GKE production builds and Terraform's Agent Engine environment use `https://api.galla-ai.in`. The same browser images use the staging gateway on the staging dashboard and Expo hosts. The Android release profile carries the production gateway URL. Cloud Build includes the Expo web source and mobile tests.
- The data bucket CORS change permits the configured dashboard and Expo web origins and the headers used for signed audio requests. The Terraform plan guard accepts a bucket update only when it changes CORS. [Cloud Storage CORS](https://docs.cloud.google.com/storage/docs/cross-origin)

## Verification

- Dashboard 841 Vitest tests and a production build. Mobile 453 Jest tests, lint, type check and Expo web export. Agent 439 pytest tests, with 20 integration or eval cases skipped by the suite. ShellCheck and five offline script tests passed.
- Both browser clients signed in through Firebase Auth emulator and completed signed upload, processing, customer review and bounded evidence playback through the local v4 stack. The dashboard also showed transcript redactions and a weekly report with unmet demand. The local stack used real gateway, voice, transcript, analysis and record services with PostgreSQL, Pub/Sub emulator and fake Cloud Storage. Model inference and signing used fixtures.
- The sample script uploaded a real MP3 into that local stack and polled to `DONE`. Its JSON output held one session, two khata records and one demand signal from the mocked inference. The production dashboard and Expo web exports contain the custom and staging gateway URLs.
- Added PostgreSQL regressions for two failures encountered during testing. A duplicate upload now waits for Pub/Sub publication before acknowledging a stored chunk, using the original object's metadata. A cleaned transcript arriving before its ready event now rolls back so Pub/Sub can retry after the session exists.
- The independent verification agent passed its focused dashboard, mobile, script and PostgreSQL checks and confirmed the branding, CORS and domain wiring.

## Release gate

The first P22 Cloud Build passed the dashboard, mobile, and agent suites and moved on to image builds. The approved Terraform CORS update is live. The release adds server-side `TRANSCRIBING` and `STORING` updates. P21 remains open until the dashboard and Expo web complete staging browser acceptance. [P22 release hand-off](p22-dev.md)

[Deployment journal](first-deploy.md)
