# Galla mobile app (P4)

Expo SDK 54 + React Native + TypeScript strict. Native client of the same
backend as the web dashboard; design is an exact port (guide §3). Screens:
Login, Today, Record, Review, Dues (guide §8; chat/reports/settings/demand/
feedback stay web-only for P4).

## Setup (Docker only — host npm does not count)

```sh
docker compose --profile test run --rm mobile-test   # jest+coverage, eslint, tsc
docker build --target web -t galla-mobile-web ./mobile  # expo export -p web
docker compose up -d --build                          # local stack for E2E
```

## Env vars

Only `EXPO_PUBLIC_*` are exposed (see `.env.example`, read once in
`app.config.ts`): `EXPO_PUBLIC_GALLA_API_URL` (Android emulator host alias
`10.0.2.2:8080`), `EXPO_PUBLIC_GALLA_SHOP_ID`, `EXPO_PUBLIC_GALLA_DEVICE_ID`,
`EXPO_PUBLIC_CHUNK_SECONDS` (clamped 30–60).

## Emulator microphone (guide §10.5)

Install the Android SDK + an emulator with host-mic passthrough, start the
local stack, then record → chunk shows **Stored** → Process now → pending
khata in **Review** (and Needs Review on web) → Confirm → Dues on both.
A dev-only "Upload fixture" button (`__DEV__`) sends
`FIXTURE:hi-credit-suresh` bytes for the fake-model path.

## Known limits

- No background recording (guide §7.5); recording needs the app foregrounded.
- iOS untested — no iOS device/simulator was available in P4.
- No Android emulator was available in P4 (no SDK/emulator on the host), so
  §10 screenshots and the emulator E2E are blocked, not faked; the web export
  is the verified build evidence. See `qa/p4/report.md` (B4) and
  `docs/mobile/p4/`.
- Open P3 defects from B2/B3 (bounded `drain()`, `discard()` gating, Record
  queue wiring) are listed in `qa/p4/report.md`; no P1/P2 remain open.
