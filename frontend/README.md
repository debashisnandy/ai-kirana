# Voice Book Keeper — Frontend
Vite + React + TypeScript + SCSS (BEM), 3D-looking CSS design (no WebGL, no GSAP needed — CSS depth suffices).
## Run
```bash
cp .env.example .env   # VITE_API_BASE_URL=http://localhost:8080
npm install
npm run dev    # http://localhost:5173
npm run build  # production build
```
Sign-in (execution-plan v3 §3.5): the login page has one **Continue with Google** button (no
password form, no demo account). It gets an Identity Platform ID token from Firebase Auth
(`src/lib/identity`) and calls `signInWithGoogle`; a Google account without a shop fills
**Set up your shop** → `registerShop` and lands in its new shop. Settings shows the shop id
(copy button) for the Gemini Enterprise agent set-up. Logout ends both sessions.

- Local: `docker compose up -d --build` builds the dashboard with
  `VITE_IDENTITY_EMULATOR_URL=http://localhost:9099`; the Firebase Auth emulator then shows a
  fake Google account picker ("Add new account"), no Google project needed.
- Cloud: build with `VITE_FIREBASE_API_KEY`, `VITE_FIREBASE_AUTH_DOMAIN`
  (`<project-id>.firebaseapp.com`) and `VITE_FIREBASE_PROJECT_ID`; the dashboard's domain must be
  an authorized domain in Identity Platform.
## Pages
`/` Dashboard, `/device` Device Simulator (MediaRecorder, 45s chunks in 30–60s range, REST `POST /api/upload/chunk` + SHA-256), `/khata`, `/demand`, `/feedback`, `/reports` (Daily/Weekly/Monthly + Improvement Score), `/chat`, `/settings`, `/login` (guard).
Routing is hash-free state routing in `src/App.tsx`; BEM classes in `src/styles/` + per-page markup (e.g. `.device-simulator__stage`, `.status-pill--recording`, `.app-shell__link--active`).
