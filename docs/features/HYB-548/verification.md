---
type: VerificationRecord
title: Invoice tax evidence verification
description: The step B sample integration passed focused tests. Existing server checks still fail.
status: draft
ticket: HYB-548
updated: 2026-12-29
---

# Invoice tax evidence verification

[HYB-548](https://linear.app/myblueton/issue/HYB-548) on mac_mini, 2026-12-29 KST, base 7fd8054f. The [design](design.md) covers a private synthetic server calculation. The uncommitted HYB-547 package is a local build prerequisite only. A directory comparison against its worktree found no differences. Exclude that dependency from the step B change once step A lands. No customer-facing route, production evidence authority or invoice workflow was activated.

## Independent review by Claude Fable 5.2

The reviewer inspected supplied text. Identifiers are local Git blob prefixes. The first design 81cd0784 failed on separate tax row accounting, currency and scale binding and tax point selection. Design 35205e3c passed after clarification. The added cost gate, identity check and inclusive candidate end passed bounded review at 9054059f.

The [adapter](../../../apps/api/server/invoicetax.go) at 45d53e96 failed review because it lacked an explicit monthly fee refusal and independent line sum reconciliation. The corrected adapter f0437e8e and [tests](../../../apps/api/server/invoicetax_test.go) 28dfad26 passed bounded re-review. Root strengthened the cost revocation test at bdb47f37 by requiring identity and approval access to remain valid. The [supplier checks](../../../apps/api/server/invoicetax_supplier.go) 5d89930d and [generated tests](../../../apps/api/server/invoicetax_supplier_test.go) 1659b9af remained unchanged.

## Local results

- PASS for `go test -count=1 -run '^TestInvoiceTax' ./apps/api/server`, `go vet ./apps/api/server` and `go test -race -count=1 -run '^TestInvoiceTax' ./apps/api/server`. The sample candidate exercised attribution, date selection, evidence refusal, actor checks and calculation. Each of 1,000 seeds exercised twelve supplier cost combinations. The existing TestFinancialSubjectExactCurrentEvidenceAndImmutableAuthor also passed.
- PASS for `go test -count=1 -cover ./modules/invoicetax` with 100% statement coverage of the step A calculator only.
- FAIL for `go test -count=1 -timeout 40m -failfast ./apps/api/...`. TestOneServerClock reported demo_portfolio_schedule.go, focus_schedule.go and focusoverview.go as in the prior base run. Remaining tests were not completed. FAIL for the server TestSourceRules on the unchanged demonetting.go import, reproduced on 7fd8054f without either step. PASS for the unchanged source guard run with `go test -count=1 source_test.go` in a temporary directory containing the guard and the four new server files.
- PASS for `python3 -B -m unittest discover -s tests/docs_format -v`, local document, reference and whitespace checks and `git diff --check`. The tracked suite alone excludes untracked files.
- UNVERIFIED for committed wiki checks. The [overview](../../wiki/README.md) and [module index](../../wiki/modules.md) describe the internal scope. Recover the missing authorized docs/git-policy.md and docs/artifact-layout.md before staging, integrate HYB-547 first, rerun checks and run `python3 scripts/check_wiki.py origin/main` on the committed branch. No commit, PR or merge.
