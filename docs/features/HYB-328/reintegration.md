---
title: HYB-328 re-integration onto current main
status: stable
ticket: HYB-328
updated: 2026-11-29
---

# Why

PR 242 (branch feat/HYB-328-license-binding, last updated 2026-11-20) was never merged and had fallen 942 commits behind main. On 2026-11-29 the owner decided to build out first. The net diff of PR 242 against its merge base was therefore re-applied to current main, in one three-way pass.

# Conflict resolutions

The rule was to keep main's current structure and add only the licence parts.

| File | Resolution |
| --- | --- |
| `trusthold.go`, `trust_hold_test.go` | Main's table, plus the nine `licenses.*` rows: eight are refused while a trust change is held, and `withdraw_key_change` is allowed as a pending withdrawal. The expected lists were re-sorted, and the count went from 202 to 211. The PR's `bulk_revocation.add_matching` was not restored, because main no longer has that command. |
| `bulk.go`, `licensetrust_bulk_test.go` | Main's behaviour is kept: an impact read failure is a retryable 503 `dependency_unavailable`. The PR's new test now expects that instead of a 500. |
| `bulkimpact.go`, `inputauthorityimpact.go` | The PR's duplicate `fallibleProposalStore` (proposer list) was removed. `licenseKeyTally`, which counts pending proposers by user and fails closed, is registered in main's tally list as `license_key_changes`. |
| `server.go`, `main.go`, `admin.go`, `boundary.go`, `openapi.go` | The License setting and fields, the definitions, the three GET routes and the read paths were added to main's current structure. The PR's stale copy of `servicesReadPath` was dropped. |
| Console and glossary | The test list, the bulk impact label, the preview test, the command union and the two P07 glossary sections. |

# Review

An independent review (AI, by reading) approved with conditions.

- **B1, blocking:** `tools/verify-build.mjs` still expected exactly 7 licence assets, but the notice plugin also emits `licenses/manifest.json`. Fixed. The check failed before the fix and passes after it.
- **Checked and passing:** admission on all routes and commands (AdministerInstallation, step-up, CSRF), the hold coverage, secret-free reads, fail-closed storage, and the bulk-impact semantics.
- **N1–N5, non-blocking:** filed as HYB-452 for the review term.

# Verification

- `go test ./...` passes: 84 packages, exit 0.
- `go vet` passes for the server, the command and licensemode.
- The console passes `tsc` and 1657/0.
- `vite build` succeeds, and `tools/verify-build.mjs` verifies 440 artifact hashes.

The owner's P07 screen review is carried in HYB-451.
