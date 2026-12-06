# Galla AI — Frontend
Vite + React + TypeScript + SCSS (BEM), 3D-looking CSS design (no WebGL, no GSAP needed — CSS depth suffices).
## Run
```bash
cp .env.example .env   # VITE_API_BASE_URL=http://localhost:8080
npm install
npm run dev    # http://localhost:5173
npm run build  # production build
```
The login page offers **Continue with Google** and **Sign in with email**. Both exchange an
Identity Platform ID token for an app session. A new Google user can use **Set up your shop**.
Email sign-in requires an account provisioned in Identity Platform and linked to a shop in the
backend. Enter the credentials directly in the form. The dashboard sends only the Identity
Platform token to its GraphQL API. Settings shows the shop ID for Gemini Enterprise agent setup.
Logout ends both sessions.

- Local: `docker compose up -d --build` builds the dashboard with
  `VITE_IDENTITY_EMULATOR_URL=http://localhost:9099`; the Firebase Auth emulator then shows a
  fake Google account picker ("Add new account"), no Google project needed.
- Cloud: build with `VITE_FIREBASE_API_KEY`, `VITE_FIREBASE_AUTH_DOMAIN`
  (`<project-id>.firebaseapp.com`) and `VITE_FIREBASE_PROJECT_ID`; the dashboard's domain must be
  an authorized domain in Identity Platform.
## Pages
`/` Dashboard, `/device` Device Simulator (MediaRecorder, 45s chunks in 30–60s range, signed upload with SHA-256 verification), `/khata`, `/customers`, `/transcripts`, `/demand`, `/feedback`, `/reports` (Daily/Weekly/Monthly + Improvement Score), `/chat`, `/settings`, `/login` (guard).
Routing is hash-free state routing in `src/App.tsx`; BEM classes in `src/styles/` + per-page markup (e.g. `.device-simulator__stage`, `.status-pill--recording`, `.app-shell__link--active`).
