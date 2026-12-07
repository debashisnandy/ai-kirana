# Galla AI

## For judges

Keep the phone at the counter and record; results appear on the dashboard. Sign in with the judge account provided by the demo owner, then open Khata for the recorded credits, payments, and evidence audio. See the test cases for the report, transcript, and recording walkthroughs. [Landing page](https://galla-ai.in) · [Sign in](https://galla-ai.in/auth) · [Mobile web](https://m.galla-ai.in) · [Judge test cases](docs/judge-test-cases.md)

Digital voice khata assistant for local shops — Device Simulator, chunk upload, transcript, khata/demand/feedback, reports + Improvement Score, AI chat, settings. Full MVP per [plan.md](plan.md) and [docs/api-contract.md](docs/api-contract.md). Mock Sarvam by default; real Sarvam only when `SARVAM_API_KEY` is set.

Sign-in: **Continue with Google** (Identity Platform; locally the Firebase Auth emulator). There is
no default account: sign up a local owner with `scripts/dev-signup.sh <email> "<shop name>"`
(see [execution-plan.md](execution-plan.md) §3).

## Docker-only run (required)

All build, run, and test execution goes through Docker. Host is only for editing files — do not claim `npm` / `go` / dev-server host runs as passes.

Prerequisite: Docker with Compose v2 (`docker compose version`).

```bash
# Optional: real Sarvam (omit for deterministic Mock)
export SARVAM_API_KEY=your-key
export JWT_SECRET=change-me

docker compose build
docker compose up -d
docker compose ps          # both services should show (healthy)
docker compose logs -f     # tail logs; Ctrl-C to stop following
```

- Frontend: http://localhost:5173 (nginx serving the Vite build)
- Backend: http://localhost:8080 — `GET /healthz` and `POST /graphql`. The P21 recorder uses the v4 gateway for signed uploads.
- The browser calls the backend at `VITE_API_BASE_URL` (build arg, default `http://localhost:8080`); override in compose env if the backend is published elsewhere.

Stop / reset:

```bash
docker compose down            # stop, keep audio data volume
docker compose down -v         # stop and delete backend-data volume
```

## Tests (Docker only)

```bash
# Backend unit tests + vet (build stage also runs go vet)
docker run --rm -v "$PWD/backend:/src" -w /src golang:1.27.4-alpine go test ./...

# Frontend unit tests
docker run --rm -v "$PWD/frontend:/app" -w /app node:20-alpine sh -c "npm ci && npm test"

# Smoke checks against the running stack
docker compose exec -T backend wget -qO- http://127.0.0.1:8080/healthz
docker compose exec -T frontend wget -qO- http://127.0.0.1:5173/healthz
docker compose ps
docker compose logs --tail=50
```

## Layout

- [backend/Dockerfile](backend/Dockerfile) — Go 1.27.4 build with Alpine, distroless, or Debian runtimes
- [frontend/Dockerfile](frontend/Dockerfile) — Node 20 `npm run build` → nginx, `:5173`, SPA fallback in [frontend/nginx.conf](frontend/nginx.conf)
- [docker-compose.yml](docker-compose.yml) — `frontend` + `backend`, `SARVAM_API_KEY`/`JWT_SECRET` passthrough, `backend-data` volume for `backend/data/audio/`

If the Docker binary is unavailable, this workflow is BLOCKED: run the exact commands above on a Docker host; do not substitute host `npm`/`go` runs.
