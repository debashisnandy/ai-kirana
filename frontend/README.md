# Voice Book Keeper — Frontend
Vite + React + TypeScript + SCSS (BEM), 3D-looking CSS design (no WebGL, no GSAP needed — CSS depth suffices).
## Run
```bash
cp .env.example .env   # VITE_API_BASE_URL=http://localhost:8080
npm install
npm run dev    # http://localhost:5173
npm run build  # production build
```
Demo login (standalone mock): `owner@mondal.store` / `demo1234`. With backend online, Login uses GraphQL `login` mutation; all pages try GraphQL first and fall back to deterministic mock data (Bengali/Hindi samples) so UI runs standalone.
## Pages
`/` Dashboard, `/device` Device Simulator (MediaRecorder, 45s chunks in 30–60s range, REST `POST /api/upload/chunk` + SHA-256), `/khata`, `/demand`, `/feedback`, `/reports` (Daily/Weekly/Monthly + Improvement Score), `/chat`, `/settings`, `/login` (guard).
Routing is hash-free state routing in `src/App.tsx`; BEM classes in `src/styles/` + per-page markup (e.g. `.device-simulator__stage`, `.status-pill--recording`, `.app-shell__link--active`).
