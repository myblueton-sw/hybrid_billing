---
type: Design
title: One FOCUS cost model for collection, analysis and settlement
description: Defines how the 21 provider profiles preserve charge detail, answer the same cost question and supply traceable inputs to billing.
status: draft
ticket: HYB-538
updated: 2026-12-29
---

# One FOCUS cost model for collection, analysis and settlement

[HYB-538](https://linear.app/myblueton/issue/HYB-538) · 2026-12-29 KST · mac_mini · design baseline 5f50cdc4 · PR #960

The owner requested a redesign after the [response audit](response-coverage.md#where-details-disappear). This proposal covers data and queries, including the handoff to existing financial workflows. Root owns design, integration planning and document QA. Independent review covers financial accuracy, data ownership, tenant isolation and the read contract. No provider login, migration, tax change, February close or invoice action is part of this design.

## What the user should be able to answer

**Which services drove the change in cost, who consumed them and what reached the invoice?** Starting from the same authorized month and accounts, an operator can switch cost basis, open a service, inspect resources and tags, and trace the allocated share to a charge. Every result identifies its period definition, currency, evidence revision and missing data. Filters change the visible subset. They never change the source release or recalculate an approved pool.

The [reproduced Cloudflare case](response-coverage.md#offline-checks) is the first acceptance example. Both rows have an approved payer and USD. Product names come from x_ProductFamilyName. Values below are synthetic.

| Selected scope | Billed | Effective | What the operator can explain |
|---|---:|---:|---|
| Workers | 10 | 7 | Open the exact source line and see the mapping used |
| R2 | −2 | −1 | Inspect a signed correction, including its original classification |
| Both | 8 | 6 | Two services. Switching basis preserves both rows and changes the total |
| Both, R2 effective amount absent | 8 | 7 known, 1 missing | Partial result. An effective-cost settlement cannot consume it |

With no service evidence, keep a visible unknown service bucket. With no matching lines return an empty set. With lines but no known amounts return an unavailable measure. An actual sum of zero remains zero.

## Decisions and existing boundaries

| Current evidence at 5f50cdc4 | Proposed change and owner |
|---|---|
| [Scheduled rows](../../../modules/focus_import/schedule.py#L281-L320) are parsed and archived while [CostInputs](../../../modules/focus_import/cost_inputs.py#L13-L61) builds a narrow summary. | Python adapters produce approved source rows and control totals. Preserve detail before aggregation. Keep the summary only as a compatibility view during migration. |
| [Manual import](../../../packages/contracts/focus_import/versions.json) and [the console mapping](../../../apps/console/src/modules/sources/collected-focus/fields.ts#L20-L62) expose a different subset. | Reuse the [normalization registry](../../../modules/normalize/mapping.go#L264-L329) and a versioned field profile shared by readers. Go owns the profile digest and acceptance. Python applies its rules. React receives allowed field capabilities from Go. |
| [Demo allocation](../../../modules/focus_import/schedule_portfolio.py#L13-L88) expects a fixed pattern and currency. | Demo generation stops at delivery. Process its receipts through the same mapping, query, allocation and reconciliation logic in a separately scoped synthetic workspace. No synthetic fallback in live scopes. |
| [Scheduled API](../../../apps/api/server/focus_schedule.go#L177-L222) returns projections. [The console](../../../apps/console/src/app/CollectedCosts.tsx#L82-L154) chooses among them locally. | A scoped server query produces totals, chart buckets, facets and drill-down from the same published rows. The old API remains stable until parity is proven. |
| [Service mapping](service-cost-mapping.md#5-matching-rules-and-manual-decisions) and [monthly settlement](../../architecture/data-ownership/monthly-settlement-schema.md#focus-and-other-incoming-money) require explicit financial authority. | A separate financial read pins eligible releases and approved assignments. A selection or chart total cannot authorize a charge. |

```mermaid
flowchart TD
  A["Scheduled export, manual file or demo receipt"] --> B["Scope, schema and completeness checks"]
  B -->|uncertain| H["Hold with reason and preserve prior release"]
  B -->|accepted| C["Versioned charge lines and usage records"]
  C --> D["Control totals and atomic publication"]
  D --> E["Scoped queries for costs, usage and trends"]
  D --> F["Service mapping and allocation revision"]
  F --> G["Showback and residuals"]
  F --> I["Supplier reconciliation and contract rating"]
  I --> J["Monthly close, charge lines and invoice"]
  J --> K["Trace contributions to exact source revisions"]
```

The [current architecture decisions](../../architecture/current-design-decisions.md#processing-and-mart-boundaries) and [storage responsibilities](../../architecture/high-level-architecture.md#storage-roles) stand. Materialize shared detail for FOCUS because these consumers need it. Other sources keep their own grains. Reuse the [existing publication model](../../architecture/data-ownership/focus-physical-schema.md#postgresql-table-specifications), object storage and Parquet. Proposed implementation uses the existing PostgreSQL publication design for transactional decisions and one bounded analytical reader. The local scheduler database remains a job checkpoint. A ClickHouse projection can serve the same sealed releases on installations that use it. No new mandatory engine, cloud service or message broker.

## Evidence, identity and publication

All identities below start with installation and workspace, abbreviated S. This applies to records, parts, side tables, indexes, cache entries, worker leases, reader pins, held rows, manifests, backups and logs. A mixed-workspace delivery is held at the trusted intake boundary before publication. Permitted evidence stays scoped. Discard credentials, temporary download links and forbidden content before persistence.

| Record | Grain and immutable references | Owner |
|---|---|---|
| Source profile | S, provider, product/export type, dataset, declared version, schema fingerprint and profile revision. Record time convention, source authority, replacement semantics, quantity rules, expected parts and field mappings. | Go registry |
| Receipt and source revision | S, connection generation, native billing scope, dataset, exact coverage, native revision and part identity. Pin permitted originals or parsed-only evidence, sizes, digests, row counts and completeness watermark. | Intake |
| Charge occurrence | S, receipt, part, source ordinal. A parsed source row and its native line ID if present. Carry original period literals, parsed intervals, account roles and source key paths. | Python processing |
| Measurement | S, source measurement identity, interval, meter, quantity kind, unit and revision. Relate measurements to charges by documented contributions. A fee can have no quantity. | Python processing |
| Release and attempt | S, release ID, attempt, immutable receipt set, profile and numeric revisions, ordered row locators, quality counts, field coverage, exact controls and artifact digests. | Publication |
| Allocation contribution | S, allocation run revision, occurrence or approved source slice, basis, currency, target, rule, denominator, share and residual. Link to mapping and applicable date range. | Allocation |
| Financial dependency | S, close revision, customer, contract revision, rate revision, contribution IDs, charge line, settlement snapshot and invoice application. | Financial workflow |

Use the [separate fact grains](../../architecture/data-ownership/cost-analytics-data-design.md#facts-define-grain-before-tables). Keep costs as typed columns on a charge occurrence, with a logical measure key for each basis. Never replicate the full quantity onto every amount. A row ordinal is a locator inside a receipt. Economic identity across deliveries requires a profile-defined source key or an authoritative replacement scope.

1. Resolve authorized payer, child scopes and coverage from trusted configuration. Detect overlapping claims across automatic and manual inputs, including organization and team exports. A connection ID alone cannot partition economic coverage. Conflicting authority, missing partitions or an unorderable revision hold the affected scope.
2. Match the exact dataset and native schema. Verify header uniqueness, types, nested shapes, null rules, finite exact numbers, units, periods and declared control totals. Record missing optional evidence. Reject incomplete required identities, malformed required amounts and unsafe payloads. Quarantine unsupported versions. Changes to the same version require a compatible approved profile.
3. For a full snapshot, replace the **entire** approved scope atomically, including vanished rows. For growing month-to-date coverage use one stable billing-period scope and a monotonic through-date. For increments require nonoverlapping slices or stable event and correction identities. Equal repeated rows within a delivery retain multiplicity. An exact replay of the same receipt is idempotent. Never deduplicate on amount or a row hash alone.
4. Stage bounded batches under the current lease epoch. Recompute signed controls independently of query code for each scope, basis, currency, unit and coverage. Verify file hashes, exact counts, rejected rows and missing reasons. Sealed attempts alone are publishable. A confirmed empty replacement needs explicit complete-zero evidence. An empty poll cannot erase data.
5. Acquire ordered scope locks, recheck active generation, lease, predecessor, dependency pins and permissions, and atomically advance the affected publication pointers with an outbox record. A stale writer loses. After an unknown commit, look up that operation before retry. Reader snapshots pin a consistent vector of release and attempt pairs. Failed builds keep the previous vector readable with freshness and failure information, subject to current access.
6. A late revision invalidates affected open calculations. Mark dependent unissued results stale in the same authority boundary. Closed or issued results keep their original references. Route differences through the existing correction workflow. No implicit reopening, replacement invoice or double posting.

## Field contract

Apply the [225-key inventory](response-keys.csv) at build and activation time as a coverage checklist. The matrix records evidence, not executable mappings. Each profile declares source path and exact spelling, dataset/version, target ID, source and target types, conversion and null rule, unit or currency reference, time semantics, cardinality, allowed operations, disclosure class and evidence reference. Pin the digest used for each release. Unknown extensions are retained only when permitted, classified as unmapped and withheld from queries until reviewed. A newly observed name never becomes an executable expression.

Every applicable key has a state. Preserve `present` including zero, `source_null`, `absent_by_version`, `unsupported_by_provider`, `not_applicable`, `unmapped` and `invalid`. A missing expected value has its own `missing` reason. Profile-defined blanks follow the source null rule. Record source versus mapped or derived provenance independently. Visibility restrictions are evaluated before computing capabilities or counts. A restricted field does not appear as a missing value.

The following operation rules cover the union of the [versioned dictionaries](response-coverage.md#reading-the-field-matrix). Column names are case sensitive. Version compatibility must be explicit. Standard extensions or name aliases cannot override a populated standard field silently.

| Role | Exact standard IDs across 1.0–1.5 | Operations on authorized values |
|---|---|---|
| Supplier amounts | BilledCost, EffectiveCost, ListCost, ContractedCost | Sum one requested basis per BillingCurrency. Billed for invoice reconciliation, effective for economic cost. List and contracted explain pricing. Never coalesce bases. |
| Pricing-currency amount | PricingCurrencyEffectiveCost | Sum only within PricingCurrency, separate from billing-currency amounts. |
| Quantities | ConsumedQuantity, PricingQuantity, CommitmentDiscountQuantity | Sum distinct eligible measurements by compatible meter, quantity kind and corresponding unit. A repeated measurement with unresolved ownership is non-additive. |
| Unit prices | ListUnitPrice, ContractedUnitPrice, PricingCurrencyListUnitPrice, PricingCurrencyContractedUnitPrice | Show per row. A weighted rate requires compatible SKU, price definition, currency, pricing unit and a valid positive denominator. Never sum unit prices. |
| Currency and units | BillingCurrency, PricingCurrency, ConsumedUnit, PricingUnit, CommitmentDiscountUnit | Required partitions for matching measures. Filter and group. No implicit conversion. |
| Time | BillingPeriodStart, BillingPeriodEnd, ChargePeriodStart, ChargePeriodEnd | Filter by named interval semantics and bucket at the chosen grain. Retain original offsets and precision. |
| Accounts | BillingAccountId, BillingAccountName, BillingAccountType, SubAccountId, SubAccountName, SubAccountType | Filter using scoped IDs and show names. Keep payer and consuming entity distinct. |
| Provider roles | ServiceProviderName, HostProviderName, InvoiceIssuerName, ProviderName, PublisherName | Independent roles. Historical provider and publisher fields require explicit mappings. |
| Charge identity | ChargeCategory, ChargeClass, ChargeFrequency, PricingCategory, ChargeDescription | Group classifications, distinguish purchases, credits and corrections. Descriptions are restricted detail only. |
| Product and place | ServiceCategory, ServiceSubcategory, ServiceName, SkuId, SkuMeter, SkuPriceId, RegionId, RegionName, AvailabilityZone | Filter and group by scoped product, SKU and location. Keep native product separate from the mapped business service. |
| Resource | ResourceId, ResourceName, ResourceType | Scoped drill-down and paginated grouping. Names alone cannot establish ownership. |
| Commitments | CapacityReservationId, CapacityReservationStatus, CommitmentDiscountCategory, CommitmentDiscountId, CommitmentDiscountName, CommitmentDiscountStatus, CommitmentDiscountType | Filter by documented benefits and reservations. No inference from equal amounts or resource names. |
| Allocation | AllocatedMethodId, AllocatedResourceId, AllocatedResourceName, AllocatedServiceName | Separate supplier allocation dimensions from internal policy results. |
| Supplier documents | InvoiceId, InvoiceDetailId | Scoped evidence and reconciliation. A provisional or absent identifier cannot link by amount alone. |
| Structured attributes | Tags, AllocatedTags, AllocatedMethodDetails, ContractApplied, SkuPriceDetails, CommitmentProgramEligibilityDetails | Typed, allowlisted child paths, membership filters and scoped detail. Never explode a collection into repeated cost rows. |
| Request identity | CredentialId, PrincipalId, RequesterDetails | Restricted by default. Permit only approved pseudonymous dimensions. Never return raw credentials or unreviewed requester data. |

Use the existing [numeric activation rules](../../architecture/data-ownership/focus-physical-schema.md#numeric-profile-activation). Store exact coefficients and scales with per-field limits. Reject overflow and unapproved rounding at parsing, aggregation and financial boundaries. Preserve declared upstream rounding or floating-point provenance. Wire amounts are decimal strings. An unknown conversion, missing basis or absent FX revision cannot produce a converted total.

Retain the [other dataset grains](assessment.md#versioned-validation-and-intake-design). BillingPeriod identifies provider billing windows. InvoiceDetail reconciles charges by issuer, payer, invoice, detail, period and currency. ContractCommitment describes terms at their effective dates. SkuPrice remains preview evidence. Validate cardinality and aggregate compatible contributions before joins. Never add statement totals, commitment terms or catalog prices to CostAndUsage spend.

## Source-specific rules

Use the [provider evidence and caveats](response-coverage.md#findings-by-response). These are proposed dispositions, not vendor certifications. A source-specific path retains its original provider namespace and exact spelling. Promote it to a canonical dimension only under a reviewed rule. If two paths disagree, retain both and mark the affected mapping conflicted. A conflict blocks dependent allocation or billing.

| Profile | Rule to implement or condition to hold |
|---|---|
| Cloudflare | Preserve x_ProductFamilyId and x_BillableMetricId. Where standard fields are absent, map x_ProductFamilyName to the display service, x_ProductCategoryName to category and x_BillableMetricName to meter with mapped provenance. Do not invent a SKU or tags. |
| CoreWeave | Preserve hourly GPU usage and data_as_of. Keep location and capacity-plan summaries as alternative views over overlapping usage. Honor its invoice boundary. No supplier money from quantities alone. |
| Grafana | Verify an actual header profile before enabling monetary fields. Assign irregular hourly intervals once by start, detecting overlap across requests. |
| IBM | Bind enterprise rows to their payer. Treat x_OfferCredit and discount fields as explanations unless a profile documents a separate economic component. |
| Magalu | Preserve host and service provider names. Keep offset-aware irregular billing windows. Hold equal charge instants pending clarification. |
| Vercel | Keep team, invoiced account, organization-only spend and x_CostAttribution distinct. Parse structured tags only with a valid object. |
| Atlas | Map InvoiceIssuer to the issuer role only with evidence. Keep x_BilledDateStart and x_BilledDateEnd separate from resource use and invoice coverage. |
| Pinecone | Separate x_OrganizationId, billing customer, project and index. Verify part counts and freshness. Stream within approved limits or hold the full delivery. A quiet last day alone cannot prove completeness. |
| Redis | Preserve SkuPriceDetails, tags, database and pricing units. Convert inclusive request dates once. Keep charge periods independent. |
| AWS | Retain member account and operations, x_ServiceCode and discount maps. Verify the approved manifest, declared types and selected generation. Reconcile purchases and covered usage by basis. |
| Azure | Bind the exact export version. Preserve x_SkuTier, subscription, billing profile, x_CustomerId and USD equivalents separately. Do not infer AvailabilityZone. |
| OCI | Keep Region as native evidence pending a verified ID mapping. Pin timestamp encoding before admitting epochs. UsageQuantity and PricingQuantity may represent the same measurement. |
| Alibaba | Keep X_InstanceID, X_CommodityCode and X_BillingItemCode case sensitive. Hold ambiguous overlapping push generations. |
| Huawei | Map CommitmentDiscountID by an explicit alias. Parse text tags by the approved grammar. Normalize an inclusive last second only at documented precision. |
| Nebius | Keep container and contract-price relationships. Record active tag coverage dates. Require evidence of complete nonoverlapping file sets. |
| OVHcloud | Treat the latest complete month-to-date export as a replacement. Require a confirmed header before enabling unverified fields. |
| STACKIT | Resolve project and subaccount aliases by version. Preserve customer scope separately and reject conflicting identities. |
| Tencent | Retain capacity reservation ID and source blanks. Hold uncertain commitment type. Do not reconstruct missing effective cost. |
| Google Cloud | Retain repeated x_Tags with namespace and inheritance, x_Project ancestry, labels and x_Credits. Verify pricing currency. Never add a credit already included in BilledCost. |
| Snowflake | Preserve x_UpdatedAt and contract balance metadata. Absent resource or invoice detail stays unknown. Keep measured and rated usage distinct. |
| Databricks | Treat mapped SQL amounts as estimates. Missing-rate fallback zero carries invalid pricing evidence. Never promote that amount to verified cost. |

## Shared query behavior

Propose one versioned read contract in the existing Go API for the [scheduled console](../../../apps/console/src/app/CollectedCosts.tsx#L75-L154), imported source viewer and portfolio. Keep the current endpoints and response shapes while comparing in shadow. Prefer a bounded typed request over adding one endpoint per chart. The expression vocabulary is enumerated by field profile. No client SQL, raw paths, server file references or user-defined formulas.

- **Capabilities.** Resolve visible sources and fields with supported operations, version, provenance, units, coverage and safe value-search options. Return distinct unsupported and missing states for accessible scopes. Private fields cannot be searched, sorted, counted or inferred through an aggregate or error.
- **Selection.** Server derives S, actor, role and row predicates from the session. Supply time basis, range, zone, cost basis, measure, view, filters, group keys and bucket size. Use OR within one dimension and AND between dimensions. A payer filter uses provider-scoped IDs. A customer filter operates on assigned contributions, never on full shared source rows. No implicit currency conversion or fallback to all accounts.
- **Snapshot.** Resolve one release vector plus mapping, policy, attribution and access revisions for the authorized comparison range. Return an opaque, expiring snapshot bound to the actor, scope, view and query. Total, trend, facets, paged groups and details use that vector. Refine a query against the same authorized vector with a new selection token. Cancel stale requests and apply only the newest complete selection. Never mix partial responses from two selections.
- **Results.** Return exact sums per basis and currency, measurement sums by compatible unit, matched occurrences, known and missing counts by reason, estimated or provisional status, last verified coverage, and a stable continuation token. A partial sum is labeled partial. No rows and all-null rows have distinct statuses and null totals. Use the same predicate for chart and table. A Top N chart includes an exact remainder for additive breakdowns. Search within a facet affects only its option list.
- **Drill-through.** Each result carries a scoped link to contributing occurrences or allocated shares. A detail read can show the admitted original key, mapped value, conversion rule and revision, missing reason and lineage. A recipient with rights only to its allocated amount sees only its approved explanation. Never reveal another customer's denominator, rows or supplier prices through this link.

Illustrative request and one complete response for the opening example, with values scoped by the server. The examples introduce no live endpoint.

```json
{
  "view": "supplier",
  "time": {"basis": "charge_start", "from": "2026-01-01", "until": "2026-02-01", "zone": "UTC"},
  "measure": "BilledCost",
  "filters": {"ServiceName": ["Workers", "R2"], "BillingCurrency": ["USD"]},
  "groupBy": ["ServiceName"],
  "bucket": "month"
}
```

```json
{
  "snapshot": "example-only",
  "coverage": "complete",
  "throughExclusive": "2026-02-01T00:00:00Z",
  "measure": "BilledCost",
  "currency": "USD",
  "matched": 2,
  "known": 2,
  "missing": {},
  "sum": "8.00",
  "groups": [{"key": "Workers", "sum": "10.00"}, {"key": "R2", "sum": "-2.00"}],
  "buckets": [{"start": "2026-01-01", "sum": "8.00"}],
  "next": null
}
```

### Time, tags and comparison

Use half-open intervals. Charge analysis assigns an occurrence once by charge start in the chosen zone. Day, ISO week starting Monday, month and year are display buckets. Supplier billing periods and customer close periods use explicit calendar references. Never split a monthly charge across days or owners without finer evidence or an approved rule. Preserve noncalendar intervals. Compare equivalent elapsed coverage, mapping and estimate policy. Mark a partial period and withhold an unsupported delta or percentage with a zero baseline. Forecasts remain derived and outside settlement.

For tags, match the key, namespace and value on the same child. Use existence tests so multiple matching values count one parent once. Distinguish known untagged, missing requested key, unsupported tags, unavailable history and invalid payloads. Overlapping group memberships are non-additive. A total always comes from distinct source occurrences or distinct assigned shares. Never join repeated tags to repeated credits for a sum.

AI and GPU analysis requires documented service, SKU, resource, meter, model or tag evidence and a pinned classification rule. Keep GPU infrastructure, managed inference, other AI services and unclassified costs distinguishable. An overlapping GPU attribute can filter the same AI charge, never duplicate it in an additive breakdown. Show GPU-hours or tokens only when the unit and scope support them. No estimated conversion between GPU-hours, tokens and money.

### Access, scale and failure

The same method serves personal account scope, enterprise organizations, approved group members and MSP customer portfolios. Resolve authorized membership and effective attribution before grouping. Cross-workspace group views require an existing approved audience and independent scoped reads per member. Keep artifacts and snapshots within each owning workspace. Never merge raw workspaces or trust membership requested by a client. Reauthorize each read, child lookup, cache hit, export and financial use. A revocation invalidates the affected vector. Unknown and foreign IDs return indistinguishable not_found outcomes. Never return pooled totals containing unauthorized rows.

Bind caches and cursors to all scope, policy, field, selection and release revisions. Use stable sort plus occurrence ID for paging. Fail closed on expired pins, changed access, ambiguous inputs, missing parts, stale responses or refused budgets. Return scoped reasons for permitted records. Do not fall back to demo, unfiltered data or a partial portfolio. Serialize retention against pins, holds and financial dependencies per the [lifecycle protocol](../../architecture/data-ownership/focus-lifecycle-protocols.md#common-authority-and-serialization).

Use column pruning, bounded batches, partition pruning by S and charge period, and a release index for billing-window selection. Reuse rollups only when granularity, authorization, dimensions, measure and completeness exactly fit the query. A tag filter missing from a rollup routes to detail. Limit groups, page size, nested fan-out, scanned bytes, concurrency and execution time by installation policy. Reject excess with a narrowing instruction. Plan storage from actual compressed bytes, revision overlap, staging, indexes, backups and pinned history under the [admission policy](collection-architecture.md#4-capacity-is-an-admission-decision). Validate the [volume target](../../architecture/data-ownership/cost-analytics-data-design.md#current-decision-precedence) before selecting capacity. No throughput or SLA claim.

## From Showback to invoice

1. Resolve service ownership and customer assignments at consumption time using the [existing precedence](service-cost-mapping.md#5-matching-rules-and-manual-decisions). Preserve manual decisions, rule revision, effective dates, conflicts and unassigned amounts. An unapproved inference cannot become a customer charge.
2. Freeze pool membership, contract and service overrides, allocation basis and full denominator before filtering. Apply the [allocation controls](service-cost-mapping.md#6-allocation-reconciliation-and-settlement) by currency and revision. Signed source equals reasoned exclusions plus eligible cost. Eligible cost equals assigned shares plus absorption and explicit unassigned balances. Refuse conflicting policies, missing required usage or rounding rules and zero denominators.
3. Publish Showback separately from customer sales. A source view uses original charges. An allocated view uses only contribution shares. A rated view uses only calculated customer lines. With an illustrative USD 8 pool split 75/25, Showback is 6 and 2. Selecting the first customer returns 6. Selecting both returns 8. A hypothetical authorized 10% markup on the first share gives 6.60 before other contract terms. The supplier total stays 8.
4. Finance independently resolves the approved period scope, verifies exact controls and supplier reconciliation, and pins the applicable rate, currency, rounding, FX, adjustment and allocation revisions in [monthly close](../../architecture/data-ownership/monthly-settlement-schema.md#month-close-and-calculation-entities). A signed cost basis requires complete, eligible evidence. Usage-only pricing follows an independent approved tariff only when supplier cost is not required. Unknown supplier cost still prevents a margin claim.
5. Link every invoice application to explicit charge-line contributions and a settlement snapshot. Multiple invoices per customer, contract and month remain valid under the approved grouping rules. Serialize application claims to prevent reuse of the same economic coverage. Retry with the same operation identity returns the recorded outcome. A changed payload conflicts. An issued correction creates linked revisions. Preserve as-issued history and expose a separately labeled restatement under current access.

## Migration and acceptance

| Order | Bounded implementation | Exit condition |
|---|---|---|
| 1. Profile and detail | Introduce field profiles and a shadow writer next to Schedule.release. Start with Cloudflare, AWS, CoreWeave and Google. Apply the same admission suite to the remaining profiles above. | Every key in the inventory has an explicit disposition per applicable profile. Unsupported variants stay held. The opening example, usage-only data, exact credits and nested collections pass. |
| 2. Replay and publish | Reprocess only permitted, intact historical evidence under a new mapping revision. Mark previously parsed archives as such. Compare equivalent import and scheduled releases. | Independent counts, signed amounts, quantity controls and missing reasons reconcile. Replaying the same evidence does not double count. Missing historical keys require reacquisition or an explicit gap. |
| 3. Shared read | Shadow the existing summary and compare results by scope, window and currency. Switch analysis consumers per workspace and profile. | Exact parity for equivalent totals, explained service regrouping, consistent filters across drill-downs and no disclosure through facets, paging or cached data. |
| 4. Allocation and settlement | Replace demo-only rereads with release-bound contributions. Exercise four synthetic months and multiple accounts in isolation. | Full-denominator invariance, supplier controls, contract pricing, partial holds, multiple invoices and correction replay pass. Existing February stays open. |
| 5. Cutover | Enable only verified scopes. Keep pinned historical readers available and retire the old summary only after consumer migration. | Simulate interrupted publication, out-of-order snapshots, revocation, storage exhaustion and rollback. Revert reads to the last compatible authorized release. Never roll back issued records or use legacy totals as a billing fallback. |

**Decision limits.** Reuse the [existing collection gates](collection-architecture.md#5-migration-and-proof). Capacity, per-provider exact numeric bounds, rounding and FX policy, competing-source precedence, release eligibility, disclosure and retention remain deployment or owner decisions (v1.16 delivery plan lines 36–48, D02–D07 and D09). Missing decisions block their dependent actions. Unverified native headers and missing history remain explicit. No new support or conformance claim follows from this design.

## Design verification

- **PASS, design only.** Independent financial and data review against 5f50cdc4 covered ownership, monetary precision, replay, allocation denominators and corrections. Independent architecture review covered publication, field access, snapshot binding, revocation and workspace isolation. Neither reviewer found a blocking issue.
- **PASS, document QA.** Compared the standard ID table to the 225 inventory rows in response-keys.csv. All 71 distinct standard IDs occur once in the table. The profile table contains 21 entries. Parsed both JSON examples and checked group and bucket sums against the billed total using exact decimals. Checked local links, headings and metadata. Both test_okf_status.py checks passed. The initial staged whitespace check found a trailing blank line, removed before the passing recheck.
- **UNVERIFIED, runtime.** The examples define acceptance cases. No implementation, live source, capacity test, migration, browser test or financial transaction was exercised by this design review.

## Implementation boundary for the scheduled path

On 2026-12-29 the owner requested implementation through the query API and a four-month browser journey. Root owns modules/focus_import, tools/focus_schedule.py, apps/api/server, scheduled console data binding, tests and wiki. Base 39b0dfb4. Reuse the reviews above for unchanged design. Independent database/financial and contract reviewers cover the local integration.

- Implement the profile writer and replay reader over the immutable parsed gzip lines already published by Schedule.release (schedule.py lines 281–320 and 389–450). Retain ordinals and sign-independent exact controls over the normalized stream, pin its mapping fingerprint in new receipts, verify the archive and legacy projection on re-read. Older evidence without this fingerprint is explicitly replayed. Bind demo allocation to the same verified lines and preserve existing simulated contracts and approvals. No authorization for live charge posting.
- Add an administrator-only POST query under each existing schedule route using focus_schedule.go lines 120–222. Accept only supplier view, bounded account selections, charge-start UTC range, basis, allowlisted grouping and filters. One bounded synchronous response, no client-retained cursor or historical snapshot service. Reject overlapping releases for one economic payer, missing selected connections, changed release vectors and unapproved scopes. Recheck session after processing. Keep unreviewed source values and sensitive identifiers private, with masked account labels. Pin an exact release when the existing console requests a selected receipt.
- Use local installation bounds and keep the existing deployment dependencies. No automatic production cutover or manual-import migration. Compare provider response fixtures, credit and missing-value cases, query boundaries, and four synthetic months from schedule through the isolated demo ledger. Use the existing browser surfaces. Leave the owner's February open.

Independent contract/security and database/financial reviewers passed this bounded design at lines 221–227 before implementation. No blocking findings.

### Scheduled implementation and verification

HYB-538 · mac_mini · 2026-12-29 KST · changes over 39b0dfb4 · PR #960. Install the Go API, console and Python scheduler together, including charge_profiles.json. The API pins the registry digest passed to the worker. An incompatible worker fails closed. The existing demo ran an older binary against the working tree during development and reported schedule failures. Restarting its API with the matching build restored reads. The operator's February stayed open.

**Implemented contract.** POST to the existing authenticated schedule prefix plus `/query`. Use the session's existing CSRF and console headers. For example, the following request reads one synthetic connection.

```json
{
  "view": "supplier",
  "connections": ["aws"],
  "time": {"basis": "charge_start", "zone": "UTC", "from": "2026-02-01", "until": "2026-03-01"},
  "measure": "BilledCost",
  "filters": {"BillingCurrency": ["USD"]},
  "groupBy": ["ServiceName"],
  "bucket": "month",
  "limit": 2
}
```

Unlike the earlier illustrative single-currency shape, this route returns a partitions array. Each item identifies the kind, unit, meter, additivity, matched and known counts, missing reasons, sum, groups and buckets. A non-additive measurement stays on its own occurrence. Coverage describes known values in returned records. Check the release intervals separately for missing dates. An empty selection result has no partitions. The optional detail limit is a bounded sample of at most 100 occurrences. Supply the returned snapshot on the same request to reject changed evidence. Subaccount aliases are local to the selected release set and interval. The console uses receipt time with one window and revision to read the entire verified report. Day, Monday-based week, month and year support explicit UTC charge starts.

The [21 source profiles](../../../modules/focus_import/charge_profiles.json) pin the response inventory and distinguish evidence from field availability. Only reviewed scalar dimensions, measures, selected tag filters and explicit mappings enter this query. The standard version is a profile reference, not proof of the incoming version. Raw extensions, identities and arbitrary nested values are not exposed. The model derives charge detail from sealed parsed lines. It does not introduce a second warehouse, change the manual import API or make the demo ledger suitable for live invoicing. Large reads above 128 MiB, 512 receipts or 4,096 groups per result table require narrowing. The four-month synthetic ledger still enforces its existing USD and two-observations-per-day delivery rules. A quantity-only profile and estimated prices remain outside supplier-billed allocation.

**Independent review.** The data/finance and contract/security reviewers initially blocked typed timestamp replay, local Magalu coverage, subaccount disclosure and unresolved meter aggregation. Both passed the bounded fixes after static re-review. The writer independently checked them with tests. Root ran browser QA on Darwin arm64, Chromium 134.0.6998.35, Python 3.11.7 and Go 1.25.7. This is not owner visual acceptance.

- PASS for `python -m pytest -q --noconftest -p no:cacheprovider tests/focus_import/test_{charge_query,direct_contracts,object_contracts,report_query_contracts,schedule,scheduled_connections}.py` with 101 initial cases. Default discovery had stopped on missing psycopg in an unrelated database fixture. PASS for the corrected test_charge_query.py selection using the same options, nine cases including three new regressions and eight seeded signed-sum sequences. The [direct](provider-contracts.md), [report](report-query-sources.md) and [object](object-sources.md) evidence describes which responses are adapted from examples and which are schema-built. The [Cloudflare example](https://developers.cloudflare.com/api/billing/usage/methods/query/) supplied the zero cost and request quantities. The [Magalu example](https://docs.magalu.cloud/docs/finops/bss/billing-info/consumption-api) supplied decimal precision and equal charge instants. Equal instants remain held.
- PASS for `go build ./apps/api/cmd/hb-api` with an isolated output path and targeted TypeScript compiler diagnostics for CollectedCosts.tsx. FAIL for `go test ./apps/api/server -run '^(TestSourceRules|TestScheduleOwnerBinding|TestScheduleWithoutAWS|TestScheduleQuery|TestScheduledMSP|TestMeterAttribution|TestScopedPolicyOrder|TestMappedAI)$' -count=1`. Only TestSourceRules failed, on the pre-existing packages/primitives/decimal import in demonetting.go. No guard exception was added.
- PASS for local Playwright actions in a separate sample data directory. The isolated Vite server needed the installed font directory allowed for the linked dependencies. Select each provider, both accounts and four windows. Compare the amount and service table against exact sums of archived rows for 160 selections and check the usage-only message for eight others. Verify the revised pinned receipt read on Magalu and AWS. A 42-account query initially timed out at ten seconds. After reducing repeated work and setting the query deadline to 24 seconds, all five browser queries (billed, effective, list, contracted and consumed quantity) reconciled across 168 account-months and 10,080 occurrences. The two-account AWS team filter matched 480 occurrences. No production latency claim.
- PASS for opening automatic collection, analysis, cost explorer, allocation and Showback, and settlement for each month. Compare the displayed supplier totals with the independently summed eligible source lines and verify the contract addition. Confirm settlement, close, issue, and open invoices in the isolated demo only. Each month showed 1,000 customers, 2,000 contracts and 6,000 invoices. Open one customer's five invoices across two contracts. Reload after restart and confirm the February total. Separately sign in to the original demo and check February is still awaiting settlement.

| Month | Eligible USD | Contract addition USD | Issued USD in isolation |
|---|---:|---:|---:|
| 2025-11 | 335,665.00 | 35,881.78 | 371,546.78 |
| 2025-12 | 477,829.00 | 51,131.03 | 528,960.03 |
| 2026-01 | 596,299.00 | 63,630.74 | 659,929.74 |
| 2026-02 | 647,636.00 | 69,212.17 | 716,848.17 |

UNVERIFIED for live accounts, exhaustive provider response variants, production settlement, rollout to other readers and platforms, and individual review of every issued line.

## Follow-through on c7847ed4

On 2026-12-29 the owner requested the source guard fix first, then manual-file and analysis query integration, browser verification across four demo months, and merge to main. Root owns code, tests, wiki, QA and release. Independent database/financial and contract reviewers cover the respective changes. Keep the operator's February open. No live account changes.

The previous TestSourceRules failure at apps/api/server/source_test.go:49 identifies the direct decimal dependency in demonetting.go:6–32. Retain the guard. Use candidateAmount(in.Profile, "0") for upfront profile validation and candidateAmountAdd for present operands (approvalproducer.go:562–588). Preserve missing operands, exact arithmetic, input bounds, pairing and refusal behavior. Verify TestDemoInvoiceNettedSource and TestSourceRules.

### Extending the read to files and portfolio analysis

Root owns the implementation and Chromium checks over c7847ed4. Keep the scheduled POST contract. Extract its exact total and partition builder for authorized imported overview rows, partitioned by currency with known and missing counts, and for verified demo delivery controls before allocation. Preserve the import coordinator's transaction, existing filters, snapshot, account search semantics and coefficient fields. Keep the private tab-only CSV/GZ reader offline. Adapt it to the same query shape over signed integer coefficients, retaining service occurrence counts and clearing service search on context changes.

Expose the allocated perspective on GET /api/v1/demo/focus-schedule/query with the existing portfolio parameters and session checks. Return exact USD BilledCost partitions with monthly buckets from authorized, assigned contributions before pagination, grouped by provider for the selected month. Distinguish this scope from list-only searches, excluded usage, estimates, customer charges and document adjustments. Use the same result builder for the single-scope internal monthly file preview under its existing POST, step-up and save controls. No file bytes in URLs, new writes, access expansion or changes to persisted evidence. Clients reconcile scope, rows and sums before displaying a result. Keep legacy endpoints and reject mismatches. Exercise four months, all portfolio dimensions, empty and combined selections and manual file flows in isolated browser sessions.

### File and analysis verification

HYB-538 · mac_mini · 2026-12-29 KST · PR #960 · changes over c7847ed4. The finance reviewer passed the netting change, the extension design and the financial implementation. The contract reviewer passed the design, blocked the first client on missing native response support and passed the bounded fix. Static reviews covered the financial and session boundaries. Root performed the following QA.

- The scoped Go server run passed TestSourceRules, TestDemoInvoiceNettedSource, TestPortfolioBoundary, TestPortfolioFilters, TestScheduledMSP, TestMonthlyFocusSettlement, TestMonthlySource and TestMappedAI with optimizations disabled for the server package. The standalone source guard passed as well. The build exposed name collisions with the connection result and a test bucket. Both names are now query specific.
- The nine existing cases in test_charge_query.py passed. The additional imported basis case passed after installing the pinned database drivers into a temporary test path. No live warehouse was used. Targeted TypeScript diagnostics and the file and overview API tests passed, including native scope fallback. Native responses without focusQuery are adapted only after legacy contract validation. The file picker in the private console stays offline. The saved internal month and the imported overview keep their existing access gates.
- Chromium read the isolated scheduled archives for 21 providers, two accounts each and November 2025 through February 2026. Excluding the estimate and usage-only providers from billed cost left 38 supplier accounts. Exact USD controls were 335665.00, 477829.00, 596299.00 and 647636.00. A CSV.gz built from those charge columns matched all 152 account-month totals in the actual picker and preview components mounted on an isolated Vite test page. A service with no matches returned zero rows. The activation and private owner shell were not part of that component test. In the full operations console, downloaded Azure, Google Cloud and OCI example files each matched three rows and 125.50 USD through preview and save in isolated storage.
- Chromium compared account and provider costs with archived amounts. It recomputed customer, service, combined and multiple selections from allocated accounts, and checked Home, collection, explorer, Showback and settlement against the same selection. The four monthly analyses covered trend, change, forecast, AI, GPU and tags, with unavailable comparison or prediction on short history. GPU dimensions, selection reset and an empty combination were checked. Enterprise, group and personal analysis totals matched their own fixture history and provider totals. The existing demo returned February open with 647636.00 USD cost and 716848.17 USD calculated charge. No close or issue command was sent.
- During concurrent local builds the isolated demo returned a 503 on the first November read and a 502 socket hang-up on a February analysis navigation. The scheduler also logged transient unavailability. Both reads passed when retried. The serialized ledger refresh and timeouts remain a reliability risk. No production load claim, new provider authorization or independent owner visual sign-off is implied.

### Concurrent demo reads and private file navigation

HYB-538 · mac_mini · 2026-12-29. Root owns server, schedule, console integration and browser checks. The scheduled sample worker builds and validates each ledger outside the simulation lock. Publish under the lock only for the same tenant slot, pointer and revision. No request rebuilds that worker's ledger. Serve the existing verified version during a poll. Missing or invalid evidence fails closed, including writes. Return 202 with Retry-After for a pending initial portfolio GET and let the console repeat that read for a bounded interval. Preserve the existing independent input check before billing changes. Preserve session and role checks. Finish SQLite receipt selection and pin binding before reading archives, bound the snapshot size and queue competing schedule commands within the request deadline. Keep the existing projection, digest and archive checks.

Resolve the clicked demo identity from a fresh same-workspace demo response before login. Keep private credentials on their existing route. Reuse file preview and reporting routes for direct access to account, month and service totals without transmitting file contents or persisting them. Check delayed validation, revisions, invalid receipts, concurrent collection with reads, stale login and private file navigation with synthetic charges. Do not close February.

### Concurrent reads and private file verification

HYB-538 · mac_mini · 2026-12-29 KST · change over 2eed99ec. Static design reviews passed. The financial reviewer identified correction approval and direct case writes that could cross a failing refresh. These paths now verify the input first. The contract reviewer identified an incompatible pending response on the reviewer endpoint. Only the portfolio query GET now returns the pending shape. Both bounded fixes passed independent re-review. Claude CLI provided layout advice only. Root checked the rendered flow.

- Reproduced a stale demo login in an existing tab after credential rotation. A page reload restored login before the fix. In the isolated console the same account button succeeded without reloading after a server restart.
- The scoped Go checks covered scheduled MSP, readers during a blocked poll, revision fencing, tenant ledger replay, HTTP boundaries, owner binding, collection without AWS and source rules. The corrected scheduled MSP and source rules checks also passed, including rejection of changed evidence at approval. Nine selected scheduler tests passed, including a second SQLite writer committing during archive processing. Six demo login and file tests passed. Targeted TypeScript diagnostics were clean.
- Activated a synthetic private administrator and signed in through the browser. The isolated Vite harness mapped the local origin and private auth port to avoid replacing the running installation. It used the existing private authentication binary and sample session service. The CSV.gz contained 38 billed account groups from the four scheduled months. Across both Alibaba Cloud accounts, the eight displayed amounts matched the source. A missing service produced an empty result. Selecting January for the second account carried Cloud Server and 4576.81 USD into the explorer.
- The isolated browser ran AWS Check now alongside a month change. November through February matched 335665.00, 477829.00, 596299.00 and 647636.00 USD. February AWS account two showed 22723.84 USD in the explorer and settlement. A parallel HTTP run returned 200 for all 13 requests including sign-in, four archive lists of 168 inputs each, scheduled check and four month reads. Checks used synthetic data. No live provider connection, production capacity guarantee, February close or owner acceptance is claimed.
