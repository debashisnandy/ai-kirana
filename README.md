# Galla AI

Galla AI is a voice khata (credit book) for small shops in India.

A phone stays at the shop counter. The phone records the talk between the owner and the customers. Galla AI finds credit, payments, product requests and complaints in that talk. Galla AI then writes them into the khata. The owner checks each entry and approves it.

Galla AI supports 12 Indian languages. The owner can speak a mix of languages.

## Links

| Item | Address |
| --- | --- |
| Landing page | <https://galla-ai.in> |
| Sign in | <https://galla-ai.in/auth> |
| Owner dashboard | <https://galla-ai.in/dashboard> |
| Mobile web app | <https://m.galla-ai.in> |
| Test cases for judges | [docs/judge-test-cases.md](docs/judge-test-cases.md) |

## For judges

1. Get the judge account from the demo owner.
2. Open <https://galla-ai.in/auth> and sign in.
3. Open **Khata** to see the credits, payments and audio proof.
4. Open **Reports** to see the weekly report.
5. Open **AI Chat** and ask a question about the shop.

To record new audio, use the Android app or <https://m.galla-ai.in>. Keep the phone at the counter. The results show on the dashboard after the day is processed.

## What the product does

| Part | What it does |
| --- | --- |
| Device | Records the counter in short audio parts. The phone or the browser can be the device. |
| Khata | Shows who owes money. Each entry has the exact words and the audio of that moment. |
| Needs your check | Holds the entries that the system is not sure about. The owner approves, corrects or rejects them. |
| Customers | Shows each customer and the balance. |
| Demand | Shows the products that customers asked for. |
| Feedback | Shows what the customers said about the shop. |
| Transcripts | Shows each line of talk in the language that was spoken. |
| Reports | Shows a daily and a weekly report, busy hours and an improvement score. |
| AI Chat | Answers questions about the shop. It uses only the data of that shop. It cannot change the khata. |
| Settings | Holds the shop profile, the language and the time of the daily processing. |

**The main rule:** the AI makes a proposal, the code checks it, and the owner decides. No credit goes into the khata until the owner confirms it.

## Architecture overview

All cloud parts run in Google Cloud in Mumbai (`asia-south1`).

```mermaid
flowchart LR
    subgraph SHOP["Shop"]
        APP["Android app"]
        MWEB["Mobile web<br/>m.galla-ai.in"]
        DASH["Owner dashboard<br/>galla-ai.in"]
    end

    subgraph GCP["Google Cloud · Mumbai"]
        IDP["Identity Platform<br/>sign-in"]
        IN["HTTPS load balancer"]
        GCS[("Cloud Storage<br/>audio and transcripts")]
        subgraph GKE["GKE Autopilot cluster"]
            UI["web and mobile-web"]
            API["api-gateway<br/>GraphQL and upload API"]
            S1["1 voice-service"]
            S2["2 transcript-service"]
            S3["3 analysis-service"]
            S4["4 record-service"]
            DLQH["dlq-handler"]
        end
        PS{{"Pub/Sub topics"}}
        SCH["Cloud Scheduler"]
        SQL[("Cloud SQL<br/>PostgreSQL")]
        GEM["Gemini on Vertex AI"]
    end

    APP & MWEB & DASH --> IN
    IN --> UI & API
    API -. checks token .-> IDP
    APP & MWEB -- upload with signed URL --> GCS
    API --> PS
    SCH --> PS
    PS <--> S1 & S2 & S3 & S4
    S1 & S2 & S3 --> GEM
    S1 & S2 & S3 <--> GCS
    S4 --> SQL
    API --> SQL
    PS -. failed messages .-> DLQH
    DLQH --> SQL
```

### Parts of the system

| Part | Job |
| --- | --- |
| `web` | Serves the landing page, the sign-in page and the owner dashboard (React). |
| `mobile-web` | Serves the web version of the mobile app (Expo). |
| Android app | Records the counter and uploads the audio. It also shows the day, the review list and the khata. |
| `api-gateway` | Checks the sign-in token. Gives signed upload URLs. Serves the GraphQL API to the apps. |
| `voice-service` | Cleans the audio, finds speech and makes a transcript with speaker labels. |
| `transcript-service` | Hides names and numbers, labels each line and removes private talk. |
| `analysis-service` | Reads the full day of talk and finds credits, payments, demand and feedback. |
| `record-service` | Checks each result against rules and evidence. Writes the results to the database in one transaction. It does not use AI. |
| `dlq-handler` | Keeps the messages that failed. Sends them again when the failure was temporary. |
| Cloud SQL | Keeps the shop data. Row-level security keeps each shop's data apart. |
| Cloud Storage | Keeps the audio and the transcripts. |
| Pub/Sub | Moves the work from one step to the next step. |
| Cloud Scheduler | Starts the daily processing at the end of the shop day. |

### How audio becomes a khata entry

```mermaid
flowchart TD
    A["The phone uploads an audio part"] --> B["1 voice-service<br/>makes the transcript"]
    B --> C["2 transcript-service<br/>hides private data"]
    C --> D["End of the shop day<br/>or Process now"]
    D --> E["3 analysis-service<br/>finds credits, payments,<br/>demand and feedback"]
    E --> F["4 record-service<br/>checks and saves"]
    F --> G["Owner dashboard<br/>approve, correct or reject"]
    B & C & E & F -. "on failure" .-> H["dlq-handler<br/>keeps and retries"]
```

For the full design and the reasons for each decision, read [architecture.md](architecture.md).

## Folders

| Folder | Contents |
| --- | --- |
| `backend/` | Go services. Each service has its own folder in `backend/cmd/`. |
| `frontend/` | Landing page and owner dashboard (Vite and React). |
| `mobile/` | Android, iOS and web app (Expo). Read [mobile/README.md](mobile/README.md). |
| `agent/` | The read-only shop assistant agent (Python). |
| `deploy/` | Terraform, Kubernetes files, Cloud Build and release scripts. |
| `dev/` | Local sign-in emulator. |
| `scripts/` | Helper scripts for sign-up, sample uploads and demo data. |
| `docs/` | API contract, test cases, demo runbook and accuracy results. |
| `qa/` | Test plans and test reports. |

## Run the system on your computer

Use Docker for all build, run and test steps. Do not use `npm` or `go` directly on your computer.

You do not need a Google Cloud account for the local system. A fake Gemini service gives fixed answers.

### Before you start

1. Install Docker with Compose v2.
2. Make sure that this command works: `docker compose version`.

### Start the system

```bash
docker compose up -d --build
docker compose ps
```

Make sure that each service shows `healthy`.

| Service | Address |
| --- | --- |
| Dashboard | <http://localhost:5173> |
| Backend | <http://localhost:8080> (`GET /healthz`, `POST /graphql`) |
| Sign-in emulator | <http://localhost:9099> |
| Fake Gemini | <http://localhost:8090> |

### Make a local account

The system has no default account. Make one with this command:

```bash
scripts/dev-signup.sh you@example.com "My Shop"
```

Then sign in at <http://localhost:5173/auth> with **Continue with Google**.

### Add the cloud emulators (optional)

To run the GKE services on your computer, add PostgreSQL, the Pub/Sub emulator and a fake Cloud Storage:

```bash
docker compose --profile v4 up -d
```

### Stop the system

```bash
docker compose down        # stop and keep the data
docker compose down -v     # stop and delete the data
```

## Run the tests

```bash
docker compose --profile test run --rm backend-test         # Go unit tests
docker compose --profile test run --rm backend-integration  # Go tests with the emulators (start the v4 profile first)
docker compose --profile test run --rm frontend-test        # dashboard tests
docker compose --profile test run --rm mobile-test          # mobile tests, lint and types
docker compose --profile test run --rm agent-test           # agent tests
docker compose --profile test run --rm tf-check             # Terraform format check
```

If Docker is not available, the tests are blocked. Run the commands on a computer that has Docker.

## Deploy to Google Cloud

Cloud Build makes the images. Cloud Deploy sends a release to staging first. Production needs an approval.

1. Commit all changes. The release uses the commit as the image tag.
2. Make a release:

   ```bash
   make -C deploy release PROJECT=<project-id>
   ```

3. Check staging:

   ```bash
   make -C deploy gke-smoke PROJECT=<project-id> GKE_ENV=staging
   ```

4. Approve and promote the release to production in Cloud Deploy.
5. Check production:

   ```bash
   make -C deploy gke-smoke PROJECT=<project-id> GKE_ENV=prod
   ```

For the full steps and the history of each release, read [first-deploy.md](first-deploy.md).

## More documents

| Document | Contents |
| --- | --- |
| [architecture.md](architecture.md) | Full design and decision record |
| [execution-plan.md](execution-plan.md) | Work phases and their status |
| [first-deploy.md](first-deploy.md) | Cloud set-up and release log |
| [docs/api-contract.md](docs/api-contract.md) | API contract |
| [docs/demo-runbook.md](docs/demo-runbook.md) | Steps for a live demo |
| [docs/judge-test-cases.md](docs/judge-test-cases.md) | Test cases for judges |
