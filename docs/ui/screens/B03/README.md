---
type: ScreenImplementation
title: B03 Allocation
description: Current implementation of B03 on live shared cost pools, with its item IDs, retired items and links to the specification.
status: draft
ticket: HYB-526
updated: 2026-12-13
tags: [HYB-492, HYB-526, B03, shared-pool, allocation, console]
sources:
  - resource: spec.md
  - resource: ../../../features/HYB-492/design.md
---

# B03 Allocation

HYB-526 (HYB-492 step S6.3) rebuilds B03 on the live shared-pool reads and commands. The browser-local policy editor, its draft storage and the session baseline comparison are gone. The behavior is described in the [specification](spec.md).

Code: `apps/console/src/modules/pricing/pages/allocation-policies/`. Route `#/allocations`. The pool, version and run are query parameters (`pool`, `version`, `run`).

## Items

| Item | Behavior |
| --- | --- |
| B03:page:rights | One line on what this screen can and cannot do, and the installation administrator right every action needs |
| B03:list:pools | One row per pool: link, "vN of M · period", pool total |
| B03:list:approval | Version approval badge and approver |
| B03:list:runs | Runs of the latest version, each with its purpose, state and calculation |
| B03:list:chargebacks | Every published chargeback with its period and Allocated + Unallocated = Total, balanced or not |
| B03:list:more | "N shown; end of list" or "Show more pools" with `?after=` |
| B03:detail:header | Version, period, pool total, opener, the shown run and its starter, with "(you)" |
| B03:detail:chosen-run | When no run was named, which run is shown and why |
| B03:detail:conservation | Allocated, Unallocated and Total as three figures in the version's currency; "Not calculated, this is not zero" before shares are readable |
| B03:detail:unbalanced | A plain error naming every cause with exact amounts: the parts gap, the bearer sum against the total, or the server's not-balanced flag; never a zero gap |
| B03:detail:by-bearer | Organizations, service provider and unattributed amounts. Non-organization bearers are marked "Not billed" |
| B03:detail:status | Each calculation reason with its next step and, where the screen cannot act, the `shared_pool.*` command |
| B03:detail:version | Version facts: purpose, approval, denominator, capacity, residual bearer, quantum |
| B03:detail:steps | Steps with source, key and amount |
| B03:detail:versions | Version history with links and the shown version marked |
| B03:detail:runs | Runs of the version with purpose, state, calculation and the conservation equation |
| B03:detail:run-facts | Staging counts, hold, residual, publisher, supersedes and withdrawal |
| B03:detail:settlements | Settled and pending settlements with proposer and approver |
| B03:detail:shares | Shares per target with bearer and weight; the unallocated remainder is its own row |
| B03:detail:totals | Total per target recorded at publication |
| B03:detail:uses | Where shares are used, read-only |
| B03:detail:review | Reviewer and digest, or "Not reviewed yet"; the compared-with chargeback |
| B03:detail:differences | Per-target differences against the same-period published chargeback, including targets on only one side |
| B03:detail:publication | Publisher and time, or not published |
| B03:action:approve | `shared_pool.approve`; blocked for the opener |
| B03:action:review | `shared_pool.review` for a sealed chargeback; blocked for the opener, starter and settlement proposers |
| B03:action:publish | `shared_pool.publish` with the reviewed digest and the chargeback it replaces; waits for the review |
| B03:action:settle-approve | `shared_pool.settle_approve` for a pending settlement; blocked for its proposer |
| B03:action:withdraw | `shared_pool.withdraw`; blocked while a share is in use |
| B03:money:precision | Amounts round half-even to the currency's digits on the exact decimal text; the title holds the recorded value |
| B03:state:loading, B03:state:empty, B03:state:missing, B03:state:failed, B03:state:denied, B03:state:signed-out | Loading; no pool (not a zero amount); unknown pool, version or run; read failure with retry; no right; signed out |

## Retired items

These items described the browser-local policy editor and no longer exist:

- `B03:scope:whole-source`
- `B03:form:fixed-percentages`
- `B03:calculation:source-precision-review`
- `B03:table:recipient-manifest`
- `B03:comparison:session-baseline`
- `B03:action:browser-draft`
- `B03:state:source-unavailable`

## Verification

The specification has the verification record. No owner screen acceptance is claimed.
