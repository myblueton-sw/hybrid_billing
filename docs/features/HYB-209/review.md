---
title: HYB-209 review record
description: Independent review outcomes for HYB-209 steps, with the reviewed revision, scope, conditions and limitations.
status: active
sources:
  - docs/features/HYB-209/design.md
---

# HYB-209 review record

| Step | Revision | Review | Outcome |
| --- | --- | --- | --- |
| Design | aadd947c, fa732453 | Financial, tenant, public contract, DBA, security | FAIL (B1) -> PASS WITH CONDITIONS; recorded in the design, sections 12 and 12.2 |
| 1 Business-day calendar | 6242b25d | Financial, read-only, separate from the author | APPROVE WITH CONDITIONS |

## Step 1

**Scope.** `modules/fx` calendar revisions and approvals, the previous-business-day rule, business-day averaging, hold order, digest v2 and limits, against design section 7.1 and the step 1 conditions of sections 12 and 12.2.

**Findings.** No path yields a rate where the design requires a hold: a future date, a non-business local date, an unapproved or uncovered calendar, a day beyond `MaxDays`, a voided or missing value and a missing business day in an average all hold. Another workspace's calendar is not found. The author never approves; repeats and conflicts are judged. The v1 print is byte-identical without a calendar and v2 separates calendar ids and revisions. `Prepare` holds the registry lock for the whole resolution. Both deviations (`GOOS=linux GOARCH=386`; `calendar.go` in the source scan) are accepted.

**Conditions.**

- **Applied before merge.** The surviving `VoidsPassed` mutant is now killed: the previous-business-day table asserts the void count for every case.
- **Step 3 (C1).** The recheck index includes the previous business day for held entries as well as used ones, every business day of an average, and the calendar id and revision recorded in the entry.
- **Steps 5 and 7.** Decide whether approving a revision that is no longer the highest is allowed; today it has no effect because only the highest revision decides.

**Checks.** Reviewer: `go test -race -count=1 ./modules/fx/...`, both 386 builds, `gofmt`, `go vet`, 44 own mutants (42 killed, one equivalent, one closed above). Author: 45 mutants killed, property test against an independent reference (seed 2093, 400 rounds), race test of approval during `Prepare`.

**Not checked.** The full repository suite (no server file changed); upper-limit time and memory; operating systems other than macOS.
