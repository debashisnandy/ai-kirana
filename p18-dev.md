# P18 — voice-service and transcript-service: hand-off

**Status: ✅ Done (6 Dec 2026).** Branch `p18-voice-transcript` (branched from `p17-record-service` `acf578f`).

## Decisions API probe & operator decision

1. Verified the official Gemini Decisions API docs (`aistudio.google.com`): `POST https://generativelanguage.googleapis.com/v1beta/decisions`, header `x-goog-api-key`, model `gemini-decision-1`, `1–1,000` questions, `2–255` choice options, `262,144` total tokens, zero output tokens, AI Studio only (Vertex AI not yet released).
2. Called the live endpoint with Keychain key `galla-decisions-api-key` on a masked synthetic Hindi line (`[CUSTOMER_1] का 300 रुपये खाते में लिख दो`). Authentication succeeded, but AI Studio returned **HTTP `402 payment_required`** (separate AI Studio prepay wallet depleted).
3. **Operator decision (6 Dec 2026):** dropped the external AI Studio Decisions API and switched `transcript-service` directly to **Vertex AI `gemini-3.5-flash-lite` in `asia-south1`** (Mumbai). This removes the ADR-005 Mumbai-residency exception (100% of audio and transcript processing stays inside `asia-south1`), while preserving PII masking (`internal/mask`), structured probabilities, and the `0.80` `NOT_BUSINESS` threshold. `labeler` records `events.LabelerFallback` (`"fallback"`, matching the frozen v4 event schema); `internal/decisions` stays intact so P15 tests remain green.

## What was built

| Part | Files | Tests |
|---|---|---|
| Audio codec, ffmpeg/ffprobe (+ optional RNNoise) wrapper, pure-Go RMS VAD, speech-segment join + `TimeMap` to original chunk time, redacted WAV span cutting | `backend/internal/audio/` | unit (`-race`, 72.6%) on synthetic tones/silence/corrupt inputs |
| PII masking: three-script customer names/labels (`[CUSTOMER_n]`, including inflected Devanagari/Bengali forms), 10-digit Latin/Devanagari/Bengali phones (`[PHONE_n]`), emails (`[EMAIL_n]`); amounts and items preserved | `backend/internal/mask/` | unit (`-race`, 87.8%) |
| v4 timed STT: `stt.Gemini.TranscribeTimed` keeping P11 native-script & digit rules, adding `start_sec`/`end_sec` and sequential `L0001`… IDs | `backend/internal/stt/timed.go` | unit (`-race`, 92.2% package) |
| `voice-service`: consumes `audio.uploaded`, quarantines corrupt audio (`quarantine/<shop>/...`) + direct `dlq.voice` (`PERMANENT`/`CORRUPT`), skips Gemini on silence (`line_count: 0`), maps timestamps back to original chunk time, writes `transcripts/raw/...`, publishes `transcript.ready`, serves `/health` + `/healthz` | `backend/cmd/voice-service/` | unit (`-race`, 45.6%) |
| `transcript-service`: consumes `transcript.ready`, fetches mask terms from `record-service` (`/internal/v1/shops/{id}/mask-terms`), masks lines before calling `FlashLiteLabeler` (bounded concurrency 5, `0.80` threshold), redacts `NOT_BUSINESS` to `[personal, removed]` keeping line IDs, cuts personal audio spans into `audio/clean/...` and deletes `audio/raw/...` (ADR-013), writes `transcripts/clean/...`, publishes `transcript.cleaned`, serves `/health` + `/healthz` | `backend/cmd/transcript-service/` | unit (`-race`, 45.9%) + live 4-clip gate (`live_test.go`) |

## Tests and gates

- **`docker compose --profile test run --rm --build backend-test` (Go 1.22, `-race`, `-cover`):** all 28 packages pass (monolith `cmd/server` 82.9%, `internal/audio` 72.6%, `internal/mask` 87.8%, `internal/stt` 92.2%, `cmd/voice-service` 45.6%, `cmd/transcript-service` 45.9%, plus all P15/P17 packages and parity tests).
- **Live 4-clip gate (`-tags=live`, Vertex AI `asia-south1`, 2 consecutive runs):** **PASS (8/8 clip-runs, 36/36 lines, 0 expected-record lines labelled `NOT_BUSINESS`, 100% native Devanagari/Bengali script with digits and timestamps).** Full per-clip table recorded in [docs/accuracy.md](docs/accuracy.md).
- **Docker `service-media` builds:** `docker build --target service-media --build-arg SERVICE=<svc> backend` verified for both `voice-service` and `transcript-service` (includes `ffmpeg`).
- `go vet ./...`, `go vet -tags=live ./cmd/transcript-service`, and `gofmt` are clean.

## Notes for next phases

- **RNNoise / Silero ONNX (plan §4.1 cut order #3):** `audio.Processor` supports `RNNOISE_MODEL_PATH` (`ffmpeg -af arnndn=m=...`) and a pluggable `audio.VAD` interface, defaulting to the pure-Go RMS `EnergyVAD` (no CGO / ONNX model binary needed in the container image).
- **Fallback rate:** 100% of line labels now run directly on Mumbai Vertex AI `gemini-3.5-flash-lite` (no external AI Studio dependency or prepay wallet needed).
- **P22 cleanup option:** `DECISIONS_API_KEY_FILE` mount on `transcript-service` can stay benignly mounted (already satisfied by Secret Manager version 1) or be retired in P22 alongside `config.LoadService` if desired.
