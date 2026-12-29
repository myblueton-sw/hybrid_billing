---
type: VerificationRecord
title: Invoice tax approval and journal verification
description: Focused approval and journal checks passed. The API clock test and approvals import guard failed on existing sources.
status: draft
ticket: HYB-550
updated: 2026-12-29
---

# Invoice tax approval and journal verification

[HYB-550](https://linear.app/myblueton/issue/HYB-550), 2026-12-29 KST, mac_mini, Go 1.26.2 darwin/arm64, main 83293d8c. The [design](design.md) identifies uncommitted dependencies. The [coordinator](../../../apps/api/server/invoicetaxfreeze.go) and [journal](../../../apps/api/server/invoicetaxfreezejournal.go) run only through the sample integration. The host must supply a trusted current resolver with monotonically increasing revisions and one stable storage directory. No public route or automatic startup was added.

## Independent inspection

Claude Fable 5.2 reviewed supplied text. Revisions below are Git blob prefixes. Design a3537ae9 failed on retry identity, gross authority and use-time digest checks. Revision fa91e9f2 clarified those controls. The reviewer required an explicit single affirmative decision and a distinction between tax rules and live grants. Revision c4d9d807 passed the bounded review.

The first code review of ca24e802, 96cda860 and 2c92ecf2 flagged the discounted rounding base and missing refusal tests. The [discount engine](../../../modules/invoicetax/discount.go#L84) already places the adjusted quote in the calculation. Added exact inclusive and exclusive trace checks, holds, candidate and scale guards, receipt digest checks and invalid record recovery cases. Review passed for 39fa5791, d561a2be and 8b033243. A further bounded review passed after rejecting unexpected nested fields and adding positive replay controls. Final blobs are 39fa5791, 833320d2 and c67be174 for coordinator, [tests](../../../apps/api/server/invoicetaxfreeze_test.go) and journal respectively.

## Execution

- PASS for `go test -count=1 -run '^TestInvoiceTax' ./apps/api/server`, `go vet ./apps/api/server` and `go test -race -count=1 -run '^TestInvoiceTaxFreeze' ./apps/api/server`. Eight concurrent preparations and eight confirmations produced two entries. The ceiling fixture initially expected 16.50. Its per-line rule yields 16.51, which was refused against a 15.00 limit.
- PASS for journal reopen in the same sample server, including unresolved evidence, single-writer exclusion, write failure via closed journal, stale data and malformed replay. A full application restart, OS-level crash and real storage recovery are unverified. A prepare retry returns its original receipt. The approved read path rechecks the current digest and total authority.
- PASS for calculator and appendjournal packages with `go test -count=1`, TestPinnedSubjectDigest and the isolated server source guard on the three new files. FAIL for the full approvals suite in TestSourceRules at forms_test.go:292 on the existing democheckpoint.go import. The same failure reproduced on 7fd8054f with identical approvals sources. The remainder passed with `go test -count=1 -skip '^TestSourceRules$' ./modules/approvals`.
- FAIL for `go test -count=1 -timeout 40m -failfast ./apps/api/...`. TestOneServerClock flagged demo_collection.go, demo_portfolio_schedule.go, focus_schedule.go and focusoverview.go. Running `go test -count=1 clock_source_test.go` against the archived 83293d8c server and command sources reproduced all four. Later suite results are unverified.
- PASS for `git diff --check`, `python3 -B -m unittest discover -s tests/docs_format -v` and separate draft front matter, local link and whitespace checks. The tracked suite alone excludes new drafts.
- UNVERIFIED for the committed wiki gate. Reconcile the [overview](../../wiki/README.md) and [module index](../../wiki/modules.md) after integrating HYB-547 through HYB-549. Obtain the missing authorized docs/git-policy.md and docs/artifact-layout.md before staging. Run `python3 scripts/check_wiki.py origin/main` after commit. No PR, deployment, merge or live decision.
