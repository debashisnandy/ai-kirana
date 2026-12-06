# P11 — Live Gemini validation: hand-off

**Status: ✅ Done (6 Dec 2026).** At least 3 of 4 real clips pass in every run on the deployed release:
run 2 4/4, run 3 3/4, independent verifier run 4/4. Measurements: [docs/accuracy.md](docs/accuracy.md).

## What changed (branch `p11-live-gemini`, commit `3a9367d`, plus the uncommitted hand-off files below)

| Change | Files | Test that fails without it |
|---|---|---|
| The transcription prompt requires Devanagari for Hindi and Bengali script for Bengali, no romanization, clear amounts as digits | `backend/internal/stt/stt.go` | `TestGemini_TranscribeAsksForNativeScriptAndDigits` |
| The extraction prompt keeps brand names, for example Pepsodent | `backend/internal/llm/gemini_provider.go` | `TestGemini_ExtractKeepsBrandNames` |
| The extraction prompt names the credit cues "pending", "will pay later", and "taken for an amount" | same | `TestGemini_ExtractNamesCreditCues` |
| The cloud transcription model defaults to `gemini-3.5-flash` | `deploy/terraform/envs/demo/variables.tf`, `terraform.tfvars.example` | `api_transcribes_with_flash_by_default` (`demo.tftest.hcl`) |
| Live golden-fixture test (`-tags=live`) | `backend/internal/llm/live_test.go` | — (new live check) |
| Uploads clips, processes the day, prints the records | `scripts/upload-samples.sh` | ShellCheck; reused in P13 |
| ADR-003 amended: Flash for audio | `architecture.md` | — |

The backend's compiled default audio model stays `gemini-3.5-flash-lite`. It applies only when `GEMINI_AUDIO_MODEL` is unset.
`TestQA_P2_PIPE_N02_FailedRerunVariants` injects failures by model name and needs two distinct names. Cloud Run
always sets the variable from Terraform.

## Deployment

- Cloud Build `b06314d2-212c-4520-97dc-f9612a4bb6b6`: all tests passed. Images tagged `3a9367d7cb0f`.
  API digest `sha256:d590e3a68b530668e292973db71c33d474aa1bcabcf08ac82a6e98cbb26100da`.
  Web digest `sha256:d13ccbf9a736421a9d29abadb0e4008d0d48562cfd324fb45042237103a44be1`.
- Apply, approved under U6: 0 added, 3 changed, 0 destroyed. The changes were galla-api (image and `GEMINI_AUDIO_MODEL`), galla-web (image), and the
  recurring empty phone sign-in block. Serving revisions: `galla-api-00003-dpf` and `galla-web-00003-7cv`.
- `deploy/smoke.sh`: 8 checks passed, 1 skipped (no agent account until P12).

## Tests and gates

- Backend: `go test ./...` passes in all 11 packages. `go vet` and `gofmt` are clean.
- `deploy/check.sh`: 236 Terraform tests, fmt, TFLint, and ShellCheck all pass.
- Live: golden fixtures 4/4 (3 call Gemini; `no-speech` makes no call by design). Clips: see accuracy.md.
- An independent verification agent re-derived all of the above. It also matched the serving digests to the build, confirmed
  that the build source equals `3a9367d`, and ran its own 4/4 clip measurement with its own scorer.

## How to rerun

```bash
# live golden fixtures
cd backend && GOOGLE_CLOUD_PROJECT=build-with-gemini-516904 go test -tags=live -run Live -v ./internal/llm/
# one clip on the deployed API (owner token of the shop in GALLA_TOKEN)
GALLA_API_URL=https://galla-api-745541647796.asia-south1.run.app GALLA_SHOP_ID=shop-c57d64faaf61 \
GALLA_TOKEN=... GALLA_DATE=2026-12-02 scripts/upload-samples.sh audio-sample/hindi-sample-00.mp3
```

## Open items

- **Methi feedback is flaky** (`hindi-sample-00`). It was found in 4 of 5 runs. The feedback rule speaks of *customer*
  comments, and this line is the shopkeeper's own note. Backlog §7 item 2b.
- The demo shop holds pending P11 records for 2–5 Dec. P13 decides whether to keep or reset them.
- `api_transcribes_with_flash_by_default` checks the variable and that the env var exists, not the env value.
  The value wiring is covered by the module, which has no output of env values.
- The local `deploy/terraform/envs/demo` lock file has no `darwin_arm64` checksums. The rollout ran from a scratch
  archive of `3a9367d`, with the offline provider cache and `USER_PROJECT_OVERRIDE`, as in P10.
- Not committed: `docs/accuracy.md`, `docs/accuracy-runs/`, `p11-dev.md`, the `architecture.md` ADR-003
  amendment, the `upload-samples.sh` date check, and the plan and journey updates. The branch is not pushed.
- U7 (owner Google sign-up) is still open and blocks P12.
