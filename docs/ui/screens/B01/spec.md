---
type: Screen Specification
title: B01 Infrastructure cost composition on live cost pools
description: Cost-pool list and version detail on live reads, with explicit idle and unattributed cost, not-ready reasons with next steps, and four-eyes approve and withdraw.
status: draft
ticket: HYB-517
updated: 2026-12-13
tags: [HYB-492, HYB-517, B01, cost-pool, console]
sources:
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../terminology/product-glossary.md
  - resource: ../../../design-system.md
---

# B01 Infrastructure cost composition

## Purpose and roles

The infrastructure owner reviews how each period's infrastructure cost is composed before it is allocated: what it contains, who bears it, how much is idle or unattributed, and whether it is approved. Readers need the cost-pool read. Every action needs the installation administrator right. Approval follows the four-eyes rule: it is recorded by an administrator who neither opened nor changed the version.

## Routes

| Address | Lands on |
| --- | --- |
| `#/cost-pools` | Pool list |
| `#/cost-pools?pool=<id>` | Latest version of the pool |
| `#/cost-pools?pool=<id>&version=<n>` | That version |
| `view=summary`, `costs`, `products`, `approvals` | Detail tab (shell tabs); on the list the tab is ignored |

`lang`, `service`, `review` and `view` carry over on every link.

## Data sources

- `GET /api/v1/cost-pools?after=` and `GET /api/v1/cost-pools/{id}?version=n`, schema 1. The client refuses a body whose amounts appear without the ready state or only in part, whose latest version is not listed, whose calculation state disagrees with the version state, whose ID differs from the request, or whose money is not a decimal string.
- Commands through `POST /api/v1/commands/{id}`: `cost_pool.approve` (version, reference, artifact, digest of 8 to 128 lowercase hex, final retention days, kept until), `cost_pool.withdraw` (version, reason `entered_in_error` or `operator`), `cost_pool.asset_approve` (asset, fixed revision). Each uses the shared command panel: rationale, confirmation and step-up. The expected revision comes from `GET /retention`, which any session may read. It is read before the pool and stored with the detail, so a command sent from a stale page is refused with `revision_conflict`. The screen then says the pool changed since it was opened and offers "Reload the pool".

## Regions and reading order

1. **Rights line**, then on a detail page "All cost pools".
2. **List.** Columns: Pool (with "vN of M · period" under the link), State, Calculation (blank for a withdrawn pool, so it carries one withdrawn badge), Cost of the latest version (Total, Idle, Unattributed on unwrapped lines), Current approved version. A note under the table says idle is borne by the service provider and neither idle nor unattributed is billed. Below 768 px each pool is a stacked card with the same content. Unknown amounts never show as zero.
3. **Detail header** with the facts of the shown version.
4. **Actions.** Unless the version is withdrawn, the four-eyes line names its purpose, the opener and the writers. A draft tells an eligible viewer that they can record the approval (or can once nothing blocks it). Record approval and Withdraw version sit side by side; a blocked button has its reason in words below, and the opener or a writer reads it there.
5. **Status.** Ready: "Calculated", figures recorded with the approval. Draft with only the approval missing: the next step names an administrator who did not open or change it. Not ready: every reason with its next step. Withdrawn: stated plainly.
6. **Tab content.** Summary: figures (total, idle, unattributed as peers), who bears the cost, cost by type, power by grade, rounding, split remainder and the part not tied to an asset, then shares. Cost items: components, assets, registered assets with approval, covers, basis. Products: items included in another item; cost pools record no product inclusion. Approvals: approval record, version history, share uses (read-only).

## Idle and unattributed cost

Idle (the share of capacity no organization took) is borne by the service provider; unattributed is cost with no mapped organization. Both are part of the total, shown on their own in the list, as headline figures, as bearer rows and in the shares table, where provider and unattributed rows are marked "Not billed"; neither is billed to an organization. The split remainder is shown as "Split remainder <amount> assigned to <target>"; the read's `residual` (idle plus remainder borne by the provider) is not shown separately. Before approval none of the three is calculated, which the screen says is not zero.

## Not-ready reasons

Each read reason has a plain sentence and a next step, filled with values from the blockers (rounding unit, asset, component, target). A next step this screen cannot perform names the cost pool API command to use until the screen supports it. The approval-not-recorded reason alone means everything else is in place.

When the total is not a multiple of the rounding unit, the reason states the exact total of the counted items, the cost items show exact amounts, and each counted item that is not a multiple of the unit is marked in words.

## Money

Decimal strings only; display rounds half-even to the currency's digits with grouping; the exact value is the title. No floating-point arithmetic.

## Responsive rules

Full content width; neutral borders; text blocks limited to 72 characters; headline figures in three columns, one column below 768 px; the list becomes cards below 768 px; tables scroll sideways inside their wrapper.

## External references adopted

AWS Billing cost categories and split charges (shared cost shown separately from allocated cost), Azure Cost Management cost allocation rules (source pool, targets and weights) and FinOps Foundation guidance on unallocated and idle cost (shown as its own line, not hidden in totals). Adopted: pool list with state, version detail with explicit unallocated lines and weights per target.

## Verification record (HYB-517)

- `npx tsc --noEmit`, `npm test` and `npm run build` in `apps/console`; parser tests in `api.test.ts`, gate and routing tests in `model.test.ts`, render tests in `render.test.tsx`.
- Rendered EN, KO and AR at 1440, 1024 and 390 against a local API with the demo load and pools made through `cost_pool.*` commands by two administrators: an approved pool, a ready draft over an approved version, a blocked draft with a waiting asset revision, and a withdrawn pool. Checked: no page overflow, no clipped or overlapping text, no coloured border other than the filled primary button. This is not owner screen acceptance.

## Residuals

- Authoring (open, components, assets, covers, basis, measured basis) is not on this screen yet.
- The products tab has no product concept in cost pools; it lists included items only.
- The read carries no viewer rights. The list read carries no blockers or reasons per pool, so a list row cannot say "Waiting for approval" or "N blockers"; it says to open the pool.
- The detail tabs come from the shell and also show on the list; B01 does not control them.
- KO and AR copy are drafts pending native review; glossary rows for cost-pool terms are pending.
