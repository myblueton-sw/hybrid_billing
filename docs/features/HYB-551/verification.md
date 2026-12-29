---
type: VerificationRecord
title: Approved tax and self-issuance verification
description: Sample self invoices preserve the approved gross and separate verified net detail. Two baseline checks remain red.
status: draft
ticket: HYB-551
updated: 2026-12-29
---

# Approved tax and self-issuance verification

[HYB-551](https://linear.app/myblueton/issue/HYB-551) on mac_mini, 2026-12-29 KST, Go 1.26.2 darwin/arm64. Local branch feat/HYB-551-tax-issuance starts at 83293d8c with the uncommitted A–D stack described in the [design](design.md). The results apply only to that combination.

## Independent review

Claude Fable 5.2 inspected supplied text. Root ran the tests. Design blob 96d61b14 failed on fallback, locking and revision selection, gross binding, discounts, row identity and dependency scope. Revised e2a037ab passed. Final wording clarifies the latch, positive net, stable IDs and workspace lookup.

Implementation passed for [adapter](../../../apps/api/server/invoicetaxissue.go) 986be290, [net artifact](../../../modules/issuance/netdetail.go) 09b9f87e, [freeze](../../../apps/api/server/invoicetaxfreeze.go) 8e6c24fb, [journal](../../../apps/api/server/invoicetaxfreezejournal.go) a58fd4f7 and associated server changes. A bounded review passed for [draft conversion](../../../apps/api/server/financialdocument.go) 35cffeff, [issue journeys](../../../apps/api/server/selfissuance_test.go) 4954dd33, shared fixture 72db59ed and [adapter tests](../../../apps/api/server/invoicetaxissue_test.go) 8107a206.

The [command dispatcher](../../../apps/api/server/commands.go) holds the domain lock around submission, reviewed approval and issue. The detail provider assumes that lock. The [profile](../../../apps/api/server/financialissuanceprofile.go) and registry limit languages to English, Korean and Arabic. Tax labels reuse the [portal wording](../../../apps/console/src/modules/customer-portal/pages/workspace/CustomerInvoices.tsx#L274). The mixed test checks tax flags and amounts, the discount test alters OriginalMinor, and the existing evidence test rejects monthly policy. No browser acceptance was performed.

## Checks

- Mixed inclusive and exclusive quotes of 110 each produced 210 net, 21 tax and 231 gross. The [registry test](../../../modules/issuance/netdetail_test.go) refused 220 detail and a foreign digest. Verified deterministic bytes and positive canonical amounts.
- Sample journeys covered legacy 15, inclusive 13.64 plus 1.36, and discounted 12.27 plus 1.23. Checked context, approval, missing issue permission, stale revision refusal before effects, issued snapshot and retry. Also exercised a failed open, closed book, pending replacement, denied reads, workspace isolation and internal bypass.
- The invoice tax package passed. The issuance package passed with TestSourceRules excluded. Its import rule fails on democheckpoint.go. Server TestOneServerClock fails on demo_collection.go, demo_portfolio_schedule.go, focus_schedule.go and focusoverview.go. Both failures reproduced with standalone guard tests against archived 83293d8c. Isolated source guards passed on the changed files.
- Passed the server selection matching TestInvoiceTax, TestSelfInvoice, TestFinancialDraft, TestIssuanceJourney, TestIssuanceDraft, TestPinnedSubject and TestSourceRules prefixes before the follow-up. After the label and discount changes the focused tax and self journeys and TestNetDetail passed under the race detector. Go vet passed on apps/api/server, modules/issuance and modules/invoicetax. Full API suite unverified.
- Checked whitespace, draft metadata and changed local links, and ran the 14 documentation format tests. Updated the [overview](../../wiki/README.md) and [index](../../wiki/modules.md). The committed wiki gate requires a commit.

## Handoff

Reconcile the local prerequisites and rerun checks on their reviewed base. Obtain the authorized docs/git-policy.md and docs/artifact-layout.md before staging and run the committed wiki gate before PR acceptance. No staging, PR, deployment, merge, live issuance or persistent restart verification. The host must use a stable journal directory and trusted resolver. Only volatile sample servers can opt in.
