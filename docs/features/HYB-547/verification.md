---
type: VerificationRecord
title: Offline invoice tax checks
description: The calculator checks passed. Two server failures reproduced on the base and the full suite timed out.
status: draft
ticket: HYB-547
updated: 2026-12-29
---

# Offline invoice tax checks

[HYB-547](https://linear.app/myblueton/issue/HYB-547) on mac_mini, 2026-12-29 KST, base 7fd8054f, Go 1.26.2 darwin/arm64. Identifiers below are local blob prefixes from git hash-object. Scope is the [design](design.md), [offline package](../../../modules/invoicetax/) and [wiki](../../wiki/modules.md).

## Independent review

Claude Fable 5.2 reviewed the supplied sources by inspection. Design 9997eacf failed on rounding boundaries and intermediate width. The explicit HYB-546 per-basis partition and arbitrary precision products resolved those concerns. In 2abe44ea the exclusive test product still fit int64. The corrected exclusive and inclusive boundary vectors passed bounded re-review at 227f6e63 before coding.

Change review PASS for tax.go 4b300bfc, source_test.go cb1d7f95, tax_test.go 753503c8 and wiki changes. Fable also passed the added allocation priority oracle and non-ASCII ID case at df0b43bd. Root added separate basis totals to catch compensating errors and a non-ASCII reason refusal at 4ecf3bba. That last test-only delta was checked locally. Production source stayed unchanged.

## Results

- PASS on final package with `go test -count=1 -cover ./modules/invoicetax` (100% statements), `go vet ./modules/invoicetax` and `go test -count=1 -race ./modules/invoicetax`. Includes 1,500 seeded rational comparisons, permutations, hold behavior, validation, overflow, credit magnitude and source guards.
- FAIL for `go test -count=1 -timeout 40m ./apps/api/...`. Server failed after 2400.746 seconds. At least TestOneServerClock and TestClosingCatalogueRightsReasonsAndHoldRows failed. Both reproduced with `go test -count=1 -run '^(TestOneServerClock|TestClosingCatalogueRightsReasonsAndHoldRows)$' ./apps/api/server` on 7fd8054f in a separate worktree with only untracked HYB-546 planning documents. The timeout cause and remaining server results are unverified. The package is absent from `go list -deps -test ./apps/api/...`.
- PASS for the repository document suite with `python3 -B -m unittest discover -s tests/docs_format -v`, local draft format and link checks and `git diff --check`. The tracked suite alone excludes untracked files.
- UNVERIFIED for the committed wiki gate. The [overview](../../wiki/README.md) and module index describe the isolated calculator. Local docs/git-policy.md and docs/artifact-layout.md are missing. Obtain the authorized inputs before staging and run `python3 scripts/check_wiki.py origin/main` after commit. No PR, merge, release, live tax policy or issuance is implied.
