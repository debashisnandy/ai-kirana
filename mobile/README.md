# Galla mobile app (P4)

Expo SDK (latest stable) + React Native + TypeScript strict. Native client of
the same backend as the web dashboard; design is an exact port (guide §3).

## Setup (Docker only — host npm does not count)

```sh
docker compose --profile test run --rm mobile-test   # jest + lint + tsc
docker build --target web -t galla-mobile-web ./mobile  # expo export -p web
```

## Env vars

Only `EXPO_PUBLIC_*` are exposed (see `.env.example`, read once in
`app.config.ts`): `EXPO_PUBLIC_GALLA_API_URL` (Android emulator host alias
`10.0.2.2`), `EXPO_PUBLIC_GALLA_SHOP_ID`, `EXPO_PUBLIC_GALLA_DEVICE_ID`,
`EXPO_PUBLIC_CHUNK_SECONDS` (30–60).

## Known limits

- No background recording (guide §7.5).
- iOS untested until a device/simulator is available.
- Screens beyond the B1 placeholders land in later batches.
