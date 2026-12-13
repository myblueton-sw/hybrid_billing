---
type: ScreenImplementation
title: Collected FOCUS consolidated cost and usage
description: Connects S04 to the same protected collected source and pinned account scope as the integrated overview.
status: draft
---

# Current implementation

HB-143 adds the default collected S04 screen at `/source-data`. The original authorized planning specification remains the product contract; the [scoped integration design](../../../features/HB-143/collected-source.md) describes this implemented subset. It follows HB-85/PR77 and the separate HB-93 source-inspection planning; it does not certify a merged standalone main checkout.

Normalized rows, mapped allowlisted source fields and native consumption/pricing quantities are connected. Unit prices retain source currency and pricing unit; no implicit denominator or calculated rate is added. Every financial numeric field uses nullable18-place coefficients. Full-scope currency totals and 25-row pages come from the protected server query. Transformation history, original-object inspection, export and global service/model/quality/attribution filters remain deferred.

The U01 source-detail link and S04 return link preserve full selection and the loaded snapshot, resetting offsets. Stale evidence fails visibly. Account mappings use complete tenant/provider/billing/subaccount identities; missing native hierarchy is not fabricated. The older `service=local` inspector remains an explicit compatibility deep link to its own separate local source.

# Source-field explanation — HB-151

[HB-151](../../../features/HB-151/plan.md) keeps the same protected query and adds the field model without changing the DTO. The source-fields tab groups columns by origin, counts missing values per row and offers a field mapping reference. The row detail lists every mapped FOCUS column with its exact value, labels Missing and Exact zero separately, and separates derived values, delivery lineage and the sample annotation. Information the row record does not carry is listed and not inferred. See the [verification record](../../../features/HB-151/verification.md).

| Item | Behavior |
| --- | --- |
| S04:reference:field-mapping | Closed-by-default reference of field, FOCUS column and handling, grouped by origin |
| S04:detail:field-origin | Row detail grouped by origin with field, FOCUS column, value and note |
| S04:state:value-missing-zero | Missing and Exact zero shown as distinct text states; missing unit stated |
| S04:state:evidence-unavailable | List of evidence not carried by the row record; no link or control |

# Cost explorer tab — HYB-507

[HYB-492](../../../features/HYB-492/design.md) step S3.3 moves the collected FOCUS cost overview from U01 to the S04 tab `overview`, labelled Cost explorer (glossary `cost-explorer`). It reads the same protected `GET /api/focus-overview` query with the same `focus-*` scope keys, so U01's Cost explorer link and S04's collected rows link carry the selection. The default S04 tab stays `rows`; `overview` is the last tab.

| Item | Behavior |
| --- | --- |
| S04:overview:scope | Charge-start month, provider and cost basis; a change applies at once and resets paging and the pinned selection |
| S04:overview:summary | Per-currency totals with row and missing-value counts; currencies are never summed |
| S04:overview:monthly-cost | Monthly cost flow chart with the exact monthly amounts table; a month without rows is not zero |
| S04:overview:provider-composition | Per-currency totals and per-provider amounts; choosing a provider narrows the scope |
| S04:overview:account-mapping | Organization and account mapping with list search and server paging; choosing a billing account narrows the scope |

The same step fixes the S04 text collisions reported by the HYB-490 review (`report.md:48`): the normalization Runs table used fixed equal columns with unbreakable identifiers, so run IDs, inputs and verdicts overlapped. Its columns now have proportional widths and identifiers wrap inside their cells.

# Verification and review

See the [verification/runbook](../../../features/HB-143/verification.md) for actual tests and independent review. Per-screen review is present and pending. No automated owner confirmation, production financial authority or cross-OS acceptance is claimed. Source/review dependencies change the candidate revision of U01 and S04; prior browser acceptance does not carry forward.
