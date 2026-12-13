---
type: Screen Specification
title: B03 Allocation on live shared cost pools
description: Shared-pool list and detail on live reads, with conservation shown as allocated plus unallocated equals total, runs, review differences, settlements, and four-eyes approve, review, publish, settlement approval and withdraw.
status: draft
ticket: HYB-526
updated: 2026-12-13
tags: [HYB-492, HYB-526, B03, shared-pool, allocation, console]
sources:
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../terminology/product-glossary.md
  - resource: ../../../design-system.md
---

# B03 Allocation

## Purpose and roles

The finance or platform owner reviews how a shared cost pool is divided across organizations for a period, checks that nothing is lost, and releases the result. Readers need the shared-pool read. Every action needs the installation administrator right. The four-eyes rule applies:

- A version's approval is recorded by an administrator other than its opener.
- A chargeback's review and publication are done by an administrator who did not open the version, start the run, stage a weight chunk or propose a settlement.
- A settlement is approved by an administrator other than its proposer.

The read does not name the stagers. The screen says so, and the server refuses a stager.

## Routes

| Address | Lands on |
| --- | --- |
| `#/allocations` | Pool list |
| `#/allocations?pool=<id>` | Latest version of the pool. With no run named, the server's run, or the run most in need of attention (sealed, held, staging, published, withdrawn, latest first). The screen says which run it chose. |
| `#/allocations?pool=<id>&version=<n>` | That version |
| `#/allocations?pool=<id>&version=<n>&run=<id>` | That run. `run` requires `version`. |
| `view=policies`, `pools`, `simulation`, `comparison` | Detail tab (shell tabs). On the list, a tab other than the policy asks the reader to choose a pool. |

`lang`, `service`, `review` and `view` carry over on every link. A malformed link lands on the list with a notice.

## Data sources

**Reads.** `GET /api/v1/shared-pools?after=` and `GET /api/v1/shared-pools/{id}?version=n&run=id`, schema 1. The client refuses a body when:

- the calculation state disagrees with the run state;
- conservation appears where shares are not readable, or is missing on a chargeback;
- conservation's currency or total differs from the version's;
- shares appear without conservation, or conservation without shares;
- the run is not listed in its version;
- the ID differs from the request;
- money is not a decimal string.

**Commands.** All go through `POST /api/v1/commands/shared_pool.<kind>`, with the pool as target:

| Command | Fields |
| --- | --- |
| `approve` | version |
| `review` | version, run |
| `publish` | version, run; for a chargeback also the reviewed digest, and `supersedes_version` and `supersedes_run` when a chargeback is already published for the period |
| `settle_approve` | version, run, memo |
| `withdraw` | version, run, reason `entered_in_error`, `operator` or `superseded` |

Each command uses the shared command panel: rationale, confirmation and step-up. The expected revision is read from `GET /retention` before the pool and stored with the detail. A stale page is therefore refused with `revision_conflict`, and the screen offers "Reload the pool".

## Regions and reading order

1. **Rights line.** On a detail page, followed by "All shared cost pools".
2. **List.** Columns:
   - Pool: link, "vN of M · period", pool total.
   - Version approval: badge and approver.
   - Runs of the latest version: link, purpose, state and calculation badges.
   - Published chargebacks: link "vN · run", period, and the conservation equation.

   Below 768 px each pool is a stacked card with the same content.
3. **Header.** Version, period, pool total, opener and the shown run with its starter. "(you)" marks the viewer.
4. **Conservation.** Allocated, Unallocated and Total, then balance, then who bears the amount.
5. **Actions.**
   - Version group: approval four-eyes line and the Record approval button.
   - Run group: four-eyes line, eligibility line, and Review chargeback, Publish run, Approve settlement and Withdraw run.

   A blocked button gives its reason in words below it.
6. **Status.** Calculated, published, withdrawn, or each reason with its next step. A step this screen cannot perform names the `shared_pool.*` API command.
7. **Tab content.**
   - Allocation policy: version facts, steps and basis, and version history.
   - Allocation basis: shares per target, total per target, and where shares are used (read-only).
   - Allocation preview: runs of the version, run facts and settlements.
   - Result comparison: review (reviewer, digest, compared-with chargeback, differences per target) and publication.

## Conservation

Allocated + Unallocated = Total is shown as three peer figures in the version's currency, with the operators as labels:

- **Allocated** covers shares to staged targets, including targets whose bearer is unattributed.
- **Unallocated** covers the residual shares (unused capacity, rounding, common cost or a recorded settlement), borne by the residual bearer and never billed to an organization. It is always shown, including as its own "Unallocated remainder" row in shares, totals and differences.

**Balanced** requires all three of these:

- the server's `balanced` flag;
- an exact decimal check that allocated plus unallocated equals the total;
- an exact check that the bearer amounts add up to the total.

**Unbalanced.** Otherwise the screen shows a plain error (`role="alert"`) that tells the reader not to use the shares and names every cause that applies, with exact amounts:

- the gap between allocated plus unallocated and the total;
- the bearer sum against the total;
- a server flag of not balanced, worded as "the amounts add up, but the server marked this run as not balanced" when no amount cause applies.

A zero gap is never shown. When the server's flag says balanced but the amounts disagree, the screen says so.

**Recorded unallocated.** A published run's recorded residual is shown as "Unallocated recorded at publication" and checked against conservation's unallocated; a difference is an error.

**Not readable yet.** When shares are not readable yet, Allocated and Unallocated read "Not calculated". The total is still shown, and the screen says this is not zero.

## Money

Decimal strings only. Display rounds half-even to the currency's digits with grouping, and the exact value is the title. Differences and sums use exact decimal arithmetic. No floating point is used.

## Responsive rules

- Full content width and neutral borders. Text blocks are limited to 72 characters.
- Conservation figures sit in three columns, one column below 768 px.
- The list folds version approval into the Pool cell below 1280 px, so the conservation equation fits, and becomes cards below 768 px.
- Runs: State and Calculation come before Purpose. Settlements: Reference, Approved by, Bearer, Proposed by, Differs, Step; stacked cards below 768 px.
- Differences below 768 px: Target, Difference, This run, Published.
- Header badges are scoped: "Version: …" and "Run: … · …"; a published run shows no calculation badge.
- Tables scroll sideways inside their wrapper.
- RTL for Arabic. Identifiers and amounts are isolated as LTR.

## External references adopted

- AWS Billing split charges, and AWS Cost Categories with their unallocated value.
- Azure Cost Management cost allocation rules: a source pool, targets and weights, and a preview before applying.
- FinOps Foundation guidance on showback and chargeback, and on unallocated shared cost shown on its own line.

Adopted: purpose per run (showback, simulation, chargeback), the explicit unallocated figure, a preview and comparison before publication, and a published result that is fixed.

## Verification record (HYB-526)

**Logic tests** (`npx tsc --noEmit`, `npm test` and `npm run build` in `apps/console`):

- `api.test.ts`: parsers;
- `model.test.ts`: decimals, balance, four-eyes gates, publish fields and routing;
- `render.test.tsx`: list, detail tabs, unbalanced error, gates per viewer, and all locales.

**Rendered check.** EN, KO and AR were rendered at 1440, 1024 and 390 against a local API with the demo load. Pools were made through `shared_pool.*` commands by three administrators:

- a published chargeback and a sealed replacement waiting for review;
- a sealed chargeback with no current one;
- a held showback with a pending settlement;
- an unapproved version with a staging and a withdrawn simulation.

Checked: no page overflow, and no coloured border other than the filled primary button. This is not owner screen acceptance.

## Residuals

- Authoring commands (`open`, `run_start`, `stage`, `seal`, `settle_propose`) are not on this screen. The status names them as API commands.
- The read does not name the weight-chunk stagers, so the screen cannot pre-block a stager. The server refuses one.
- The detail tabs come from the shell and also show on the list. B03 does not control them.
- KO and AR copy are drafts pending native review. Glossary rows for shared-pool terms are pending.
