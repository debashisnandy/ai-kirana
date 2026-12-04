# P1 Foundations — QA report (QA gate step 3, final run after D-2 fix)

> Written by the QA agent; saved by the main agent (the QA agent's file writes were blocked). Main agent independently re-ran G1 and G2 on 4 Dec 2026: all green.

| Item | Value |
|---|---|
| Plan | `qa/p1/test-plan.md` v2 (review changes applied); scope = the 69 gate cases of `qa/p1/review.md` §3 |
| Code under test | Working tree of `galla-gemini-prototype`, 4 Dec 2026, incl. D-2 fix (`App.procMu`; all store access in `Process` under `S.Mu`; Gemini calls outside the lock) |
| Product code changed by QA | None (new files only) |
| **Result** | **69 PASS · 0 FAIL · 0 BLOCKED** (+1 extra check PASS) |
| **Gate verdict** | **PASSED** |

## 1. Runs (all in Docker)

| Group | Command (repo root) | Result |
|---|---|---|
| G1 | `docker compose --profile test build backend-test && docker compose --profile test run --rm backend-test go test ./... -count=1 -timeout 600s` | All 10 packages `ok` (~18 s). `-run TestQA_ -v`: 55 PASS, 3 SKIP (G3 parity tests skip here by design), 0 FAIL |
| G2 | `docker run --rm -v "$PWD/backend":/src -w /src golang:1.22 go test -race -run 'TestQA_.*Concurrent\|TestQA_Pipeline_APIResponsiveDuringProcess' ./cmd/server ./internal/fakegemini -count=1 -v` | PASS; also `-count=5`; whole QA suite under `-race`: no races |
| G3 | `docker run --rm -v "$PWD":/repo -w /repo/backend -e QA_REPO_ROOT=/repo golang:1.22-alpine go test ./internal/contract ./internal/config -run 'TestQA_.*Parity' -count=1 -v` | 3 PASS |
| G4+G5 | `bash qa/p1/harness_test.sh` | 17/17 PASS; leaves no stack running |

**Tests can fail (mutation check):** with one product check disabled at a time in a throw-away copy, the matching QA test failed each time — GraphQL shop check → `TestQA_Contract_ShopIsolation`; `CHUNK_CONFLICT` → `TestQA_Upload_SeqReuseWithOtherBytesIsConflict`; `ValidateExtraction` → `TestQA_Pipeline_InvalidExtractionWritesNothing`; every khata pending → `TestQA_Contract_HindiEndToEnd`.

## 2. Results per case (all PASS)

| Area | Cases → tests |
|---|---|
| Config | CFG-D01, N01, N06, N12 → `internal/config/config_qa_test.go`; CFG-N14 (G3) → `config_parity_qa_test.go` |
| Gemini client | GEM-D01, N03, N13 ⏱ → `internal/gemini/gemini_qa_test.go` |
| Fake Gemini | FG-D01, N03, N06, N08, N13 ⏱, N14, N19, N21, N23 → `internal/fakegemini/fakegemini_qa_test.go` |
| Fixtures | FX-N01, N04, N08, N09 → `internal/fixtures/fixtures_qa_test.go` |
| Contract | CT-D01, D07 (G3) → `internal/contract/contract_parity_qa_test.go`; CT-D02 → `contract_qa_test.go`; CT-D04, D05, D06, N01, N02 (shop isolation), N03, N05, N06, N08 → `cmd/server/contract_qa_test.go` |
| Upload | UP-D01, D02, D03, N01–N07, N10 → `cmd/server/upload_qa_test.go` |
| Pipeline | PIPE-D02, D10, N01 ⏱, N02, N04, N07, N14, N23 → `cmd/server/pipeline_qa_test.go`; PIPE-N11 → `internal/llm/llm_qa_test.go`; **PIPE-N22** (G2, race) → `pipeline_concurrent_qa_test.go` |
| Healthz | HZ-D01, D02, N01 → `cmd/server/healthz_qa_test.go` |
| Harness | HAR-D02, D03, D04, D06, D08, N01, N06 → `qa/p1/harness_test.sh`; HAR-N03 → `qa/p1/stack_test.sh` |
| Stack | STK-D01, D02, N01 ⏱, N02 → `qa/p1/stack_test.sh` |

**Extra check:** `TestQA_Pipeline_APIResponsiveDuringProcess` — with extraction delayed 3000 ms, a `needsReview` query and an upload each answer in < 500 ms during the run; the run then finishes `DONE`. PASS (also under `-race`).

## 3. Defects

| ID | Severity | Status |
|---|---|---|
| D-1 shop isolation | P0 | Fixed, verified |
| D-2 data race in `Process` | P0 | Fixed, verified (PIPE-N22 under `-race`, 5 runs) |
| D-6 seq reuse with other bytes acknowledged | P0 | Fixed, verified (409 `CHUNK_CONFLICT`) |
| D-7 blank `deviceId` / bad `chunkSeq` | P1 | Fixed, verified |
| D-8 API key in URL / error text | P1 | Fixed, verified |
| D-13 endpoint path/query/credentials | P1 | Fixed, verified (`#fragment` row → P2) |
| Others from plan v1 | — | P2 backlog (`review.md` §4) |

**Open P2 observation:** for a date with no chunks, `Process` reports `processedChunks:1, totalChunks:1` (sessions counted as chunks when `job.Total == 0`). Should be 0/0. Tracked with D-19.

**Note:** `gofmt -l` flags `backend/internal/store/store.go` (pre-existing product code).

## 4. Files added by QA

`backend/internal/config/{config_qa_test.go,config_parity_qa_test.go}`, `backend/internal/gemini/gemini_qa_test.go`, `backend/internal/fakegemini/fakegemini_qa_test.go`, `backend/internal/fixtures/fixtures_qa_test.go`, `backend/internal/contract/{contract_qa_test.go,contract_parity_qa_test.go}`, `backend/internal/llm/llm_qa_test.go`, `backend/cmd/server/{helpers_qa_test.go,contract_qa_test.go,upload_qa_test.go,pipeline_qa_test.go,pipeline_concurrent_qa_test.go,healthz_qa_test.go}`, `qa/p1/stack_test.sh`, `qa/p1/harness_test.sh`, `qa/p1/test-plan.md` (v2).

## 5. Re-run

```bash
docker compose --profile test build backend-test && docker compose --profile test run --rm backend-test go test ./... -count=1 -timeout 600s
docker run --rm -v "$PWD/backend":/src -w /src golang:1.22 go test -race -run 'TestQA_.*Concurrent|TestQA_Pipeline_APIResponsiveDuringProcess' ./cmd/server ./internal/fakegemini -count=1 -v
docker run --rm -v "$PWD":/repo -w /repo/backend -e QA_REPO_ROOT=/repo golang:1.22-alpine go test ./internal/contract ./internal/config -run 'TestQA_.*Parity' -count=1 -v
bash qa/p1/harness_test.sh
```
