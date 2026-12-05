# P4 QA Test Plan — Batch B1 (Scaffold + design system)

Scope: guide §1 (stack), §2 (folder layout), §3 (design system), §9.1 (Docker skeleton).
Gate: execution-plan §2.4. Product code is not fixed by QA; defects are logged in
[report.md](report.md) and `p4-mobile-dev.md` as `BUG-B1-n`.
Executable tests: `mobile/src/design/qa-b1.test.ts`, `mobile/src/lib/config.test.ts`
(run in Docker via `docker compose --profile test run --rm mobile-test`).

## Default behaviour

| ID | Case | Expected result |
|---|---|---|
| B1-D1 | Token values vs web | Every semantic colour, space, radius, border, fs, tap, ledgerMargin, motion and shadow value in `tokens.ts` equals `frontend/src/design/tokens.css` (rem × 16, s → ms, 3-digit hex normalised). |
| B1-D2 | Hard shadow | `hardShadow(sm/md/lg)` = `"<3/4/8>px <n>px 0px 0px #121212"` (0 blur, ink colour); `inkBox()` = 2.5 border + md radius + md shadow. |
| B1-D3 | Fonts | `font()` returns registered families for loaded weights (body 500–800, mono 600, bangla 400, indic 400/700 by script); `FONT_MAP` keys = `FONT_FAMILIES`. |
| B1-D4 | Script detection | `scriptOf` = bengali for U+0980–09FF, devanagari for U+0900–097F, else latin. |
| B1-D5 | Decorative + icons | `DECORATIVE` equals the web file (5 keys, verbatim Bangla); `PATHS` equals the web icon set (20 names, path-for-path). |
| B1-D6 | Routes + config | Placeholder routes exist for `_layout`, `login`, `(shop)/index|record|review|dues`; `config` falls back to `10.0.2.2:8080` / `shop-1` / `mobile-1` / `30` when `extra` is absent. |
| B1-D7 | Docker gate | `docker compose --profile test run --rm mobile-test`: jest + eslint + `tsc --noEmit` exit 0. |

## Negative / limit / honesty cases

| ID | Case | Expected result |
|---|---|---|
| B1-N1 | Invalid input: `scriptOf("")`, digits, `₹`, mixed/astral text | Never throws; empty/digits/`₹` → `latin`; first Indic block in the string wins. |
| B1-N2 | Limit: script block boundaries U+0900, U+097F, U+0980, U+09FF, and one code point outside each | Boundary code points classify to their block; neighbours outside → `latin`. |
| B1-N3 | Invalid input: unsupported `font()` weights (e.g. indic 600, body 400) | Snaps to the nearest loaded weight (per `fonts.ts` contract); never returns an unregistered family or a `fontWeight`-only style. |
| B1-N4 | Failure: `EXPO_PUBLIC_CHUNK_SECONDS` = `abc` / empty / `0` / `999` in `app.config.ts` | Never `NaN` or out of the 30–60 s range by the time the chunker consumes it (clamp port, guide §7.3); in B1 the value is unused, so this is a deferred-input check. |
| B1-N5 | Contract: raw literals | No hex/`rgb(`, numeric `fontSize`/`borderRadius`/`borderWidth`/`margin*`/`padding*` literals under `mobile/app` or `mobile/src` outside `src/design` (guide §9.3 guard 2); no `elevation`/blurred shadow; no `.m4a`. |
| B1-N6 | Contract honesty | No `₹0`-for-null, sample/demo data, chunk delete without ack, or non-mobile operation in B1 code (none of these features exist yet — verified by scan, re-checked every batch). |
| B1-N7 | Failure: font load error in root `_layout` | Fonts failing to load must not leave a permanent blank screen with no visible error (honesty rule); splash holds only while loading. |
| B1-N8 | Limits: `color`/`space`/etc. completeness | All 24 semantic colours and every scale key from guide §3.1 are present (no silently missing token). |
| B1-N9 | Security/config | `EXPO_PUBLIC_*` is read in exactly one place (`app.config.ts`); no `process.env` under `mobile/src` or `mobile/app`. |

Deferred to later batches (not B1 failures): §9.3 i18n/contract guards, `src/lib`
coverage ≥ 80 % across the full data layer, emulator E2E/screenshots (§10),
remaining UI components and screen logic.
