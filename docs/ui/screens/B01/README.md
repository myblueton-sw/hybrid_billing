---
type: ScreenImplementation
title: B01 Infrastructure cost composition
description: Current implementation of B01 on live cost pools, with its item IDs, retired items and links to the specification.
status: draft
ticket: HYB-517
updated: 2026-12-13
tags: [HYB-492, HYB-517, B01, cost-pool, console]
sources:
  - resource: spec.md
  - resource: ../../../features/HYB-492/design.md
---

# B01 Infrastructure cost composition

HYB-517 (HYB-492 step S6.2) rebuilds B01 on the live cost-pool reads and commands. The browser-local declaration form, its storage and the collected-source scope are gone. The behavior is in the [specification](spec.md).

Code: `apps/console/src/modules/pricing/pages/infrastructure-cost/`. Route `#/cost-pools`; the pool and version are query parameters (`pool`, `version`), because the shell passes no object ID to B01.

## Items

| Item | Behavior |
| --- | --- |
| B01:page:rights | One line on what this screen can and cannot do, and the installation administrator right every action needs |
| B01:list:pools | One row per pool: pool link, latest version "vN of M", period, version state, superseded note |
| B01:list:calculation | Calculation badge; a pool that is not calculated says to open it to see what blocks it |
| B01:list:amounts | Total, idle (service provider) and unattributed of the latest version, each on its own labelled line; "Not calculated" or "Withdrawn; no amounts are used" otherwise |
| B01:list:current-approved | When the latest version is a draft over an approved one, the approved version, its period and its three amounts; otherwise "The latest version" or "No approved version" |
| B01:list:more | "N shown; end of list" or "Show more pools" with `?after=` |
| B01:detail:header | Version, period, currency, owner, rounding unit, standing, opened and changed by (with "(you)"), times, replaces and replaced by (linked), withdrawn by and reason |
| B01:detail:status | Calculated, withdrawn or every not-ready reason in plain words, each with its next step and the values from the blockers |
| B01:detail:figures | Total, idle and unattributed as three peer figures with what each means |
| B01:detail:idle-unattributed | Idle and unattributed are shown as their own figures and bearer rows, never only inside the total, and never billed |
| B01:detail:by-bearer | Organizations, service provider and unattributed amounts; the provider amount states that it includes idle |
| B01:detail:by-kind | Amount per cost type, power cost per grade, rounding, split remainder and its target, and the part not tied to an asset |
| B01:detail:shares | Target, bearer, weight, idle, amount and direct cost per basis target |
| B01:detail:components | Cost items with type, amount, asset, evidence and detail (included-in, schedule entry, power grade, PUE and source, direct target) |
| B01:detail:assets | Assets in the version with kind, method, acquisition cost (schedule cap) and amount in the version |
| B01:detail:registered-assets | Registered assets with the approved and the waiting revision; the author sees approval blocked |
| B01:detail:covers | Hosts and sources the pool covers |
| B01:detail:basis | Measure, capacity and targets with bearer, weight and idle flag |
| B01:detail:inclusions | Cost items included in another item, which are not counted again |
| B01:detail:approval | Approver, reference, document, fingerprint, retention and attestation |
| B01:detail:versions | Version history with state, calculation and standing; other versions link |
| B01:detail:uses | Where shares are used, read-only |
| B01:action:approve | `cost_pool.approve` under the four-eyes rule; blocked for the opener and writers, and while anything blocks the calculation |
| B01:action:withdraw | `cost_pool.withdraw` with reason entered in error or operator; blocked while a share is in use |
| B01:action:approve-asset | `cost_pool.asset_approve` for a waiting revision; blocked for its author |
| B01:money:precision | Amounts round half-even to the currency's digits on the exact decimal text; the title holds the recorded value |
| B01:state:loading, B01:state:empty, B01:state:missing, B01:state:failed, B01:state:denied, B01:state:signed-out | Load, no pool (not a zero cost), unknown pool or version, read failure with retry, no right, signed out |

## Retired items

These items described the browser-local declaration screen and no longer exist: `B01:scope:collected-source`, `B01:form:review-draft`, `B01:table:cost-components`, `B01:calculation:declared-inclusion`, `B01:action:browser-save`, `B01:state:approval-unconnected`, `B01:state:source-unavailable`, `B01:table:row-identity`, `B01:state:value-missing-zero`.

## Verification

See the specification's verification record. No owner screen acceptance is claimed.
