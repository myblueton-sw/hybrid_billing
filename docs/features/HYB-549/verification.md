---
type: VerificationRecord
title: Discount allocation review and checks
description: Focused checks passed for the synthetic discount path. The API suite stopped at the existing server clock failure.
status: draft
ticket: HYB-549
updated: 2026-12-29
---

# Discount allocation review and checks

[HYB-549](https://linear.app/myblueton/issue/HYB-549), mac_mini, 2026-12-29 KST. Base 7fd8054f plus the [design](design.md) prerequisites. The uncommitted HYB-547 calculator and HYB-548 server files were copied into the isolated worktree to build and test. Integrate those dependencies first. Reapply only the discount files, the adapter delta from f0437e8e, the step C wiki additions and this feature folder.

## Review

Claude Fable 5.2 independently inspected the supplied design and source. Draft ffaea1be passed. Clarifications about minor units, original prices, unresolved amounts, scope and base identifiers passed review at 78a8e2d1. Negative quotes are refused. One taxable rate applies per document and each discount requires a single treatment. Zero-rated lines never share a discount with taxable lines.

Implementation review PASS for [discount.go](../../../modules/invoicetax/discount.go) 179eb11a, [adapter](../../../apps/api/server/invoicetax.go) 282031f3, tests 633c2b74 and 5360c6f4 and the wiki. Identifiers are Git blob prefixes. Root added nonblocking unknown-ID and controlled stacking refusal tests after review. Final test blobs are 2c939734 and 29ab5b5f. The normalized digest is 64 hexadecimal characters, which fits the token limit. No production code changed after review.

## Local verification

- PASS for `go test -count=1 -cover ./modules/invoicetax` (100% package statements), `go test -race -count=1 ./modules/invoicetax`, `go vet ./modules/invoicetax ./apps/api/server` and `go test -count=1 -run '^TestInvoiceTax' ./apps/api/server` with and without race detection. The [allocation tests](../../../modules/invoicetax/discount_test.go) exercise 1,500 new deterministic seeds, exact rational error bounds, ordering, group isolation, split calls and overflow. The [server test](../../../apps/api/server/invoicetax_discount_test.go) exercises sample permissions, unchanged rated totals, detached evidence and refusal of stacked discounts.
- PASS for the calculator source guard and the existing server source guard isolated with the invoice tax files via `go test -count=1 source_test.go` in a temporary directory.
- FAIL for `go test -count=1 -timeout 40m -failfast ./apps/api/...`. TestOneServerClock flagged demo_portfolio_schedule.go, focus_schedule.go and focusoverview.go. All three match 7fd8054f. The same failure previously reproduced on that base. Later tests remain unverified.
- PASS for `git diff --check`, `python3 -B -m unittest discover -s tests/docs_format -v` and separate front matter, local link and whitespace checks of new files. The tracked suite alone excludes untracked drafts.
- UNVERIFIED for the committed wiki gate. Review the [overview](../../wiki/README.md) and [module index](../../wiki/modules.md) again after dependency integration. Obtain the missing authorized docs/git-policy.md and docs/artifact-layout.md before staging and run `python3 scripts/check_wiki.py origin/main` after commit. No PR, deployment, merge or live tax change.
