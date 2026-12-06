# Galla mobile app (P4)

Expo SDK 58.1.1, React Native 0.88.1 and TypeScript strict. Screens:
Login, Today, Record, Review and Dues. The backend contract and web
reference are unchanged.

## Setup and verification (Docker)

Node 24 is used by the Dockerfile. On a host, Expo requires Node 22.13+,
24.3+, or a supported newer release. Use the committed lockfile.

```sh
docker compose --profile test build mobile-test
docker compose --profile test run --rm mobile-test  # tests, coverage, lint, types
docker build --target web -t galla-mobile-web ./mobile
docker compose up -d --build                       # local backend + dashboard
```

`npm run typecheck` regenerates Expo's route declarations from the current
checkout before running TypeScript, so stale `.expo/types` files cannot
invalidate the check. Native dependencies follow the SDK 58 compatibility
manifest. See `../docs/mobile/p4/dependencies-registry.json` for every
published latest version, selected version and compatibility exception.

## Configuration and permissions

`app.config.ts` reads `EXPO_PUBLIC_GALLA_API_URL`,
`EXPO_PUBLIC_GALLA_SHOP_ID`, `EXPO_PUBLIC_GALLA_DEVICE_ID` and
`EXPO_PUBLIC_CHUNK_SECONDS` (clamped to 30–60); see `.env.example`.
The default backend URL, `http://10.0.2.2:8080`, is the Android emulator's
host alias. A browser/device needs a backend URL it can reach.

Recording requests microphone permission. Native configuration includes
`expo-audio`; web recording requires a secure context (HTTPS or localhost).
The native adapter intends to hold the screen awake while recording and
release the audio mode and wake lock on stop. No background recording is
supported.

## Recording and queue design

The session connects recording → per-device/shop-local-day sequence →
SHA-256 metadata → durable file storage → upload queue. Native chunks use
the document directory; web chunks use IndexedDB. Stop emits a partial
chunk; pause time is excluded from rotation. Failed rows offer Retry.
The queue's acknowledgement rule is HTTP 201 or HTTP 200 with
`duplicate: true`. Process Now logically blocks while uploads are pending.

These are implementation intentions, **not a claim that the full flow
works**. The 6 December audit found the defects below despite passing
existing unit tests.

## Known limits and open defects

- Native Start uses the wrong `expo-audio` constructor export. A native
  microphone run is not verified.
- Web login uses native SecureStore without a web implementation. The web
  queue also passes an IndexedDB URI to a transport expecting native file
  URIs or browser bytes.
- Filenames contain only the daily sequence. A new day's chunk can overwrite
  an older unacknowledged file. Do not rely on this build to retain shop audio.
- Retryable uploads wait through backoff but do not automatically retry;
  cross-day ordering uses sequence before creation time.
- Acknowledged entries disappear, so the Record screen cannot show Stored.
- Process Now lacks its visual disabled state. Auth/session refresh,
  recorder error forwarding and IndexedDB commit durability need further work.
- No Android emulator was available for this audit: command-line SDK tools
  exist at `/opt/homebrew/share/android-commandlinetools`, but emulator and
  system-image directories are absent. iOS hardware/simulator recording was
  not run.

See the appended audit in `../p4-mobile-dev.md` and `../qa/p4/report.md`
for results, reproductions, evidence and the remaining P4 acceptance work.
