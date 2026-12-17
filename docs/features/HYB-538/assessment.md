---
type: Review Report
title: Enterprise cloud billing and FOCUS 1.5 readiness
description: MSP billing workflow, gaps against the ratified standard and screen-specific acceptance scenarios for Hybrid Billing.
status: draft
ticket: HYB-538
updated: 2026-12-18
sources:
  - resource: ../HYB-492/design.md
  - resource: ../../planning/v1.16/domain-contracts.md
  - resource: ../../reviews/HYB-491-competitors-and-intent/planning-alignment.md
  - resource: ../../../apps/api/server/normalizefocus.go
  - resource: ../../../packages/contracts/focus/NOTICE.md
  - resource: https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/tree/09d09ab07fbbb098eea09452222154c5d14eb407
---

# What an MSP must be able to prove

[HYB-538](https://linear.app/myblueton/issue/HYB-538) compares main `1be2e7a6` on mac_mini with the ratified standard on 2026-12-17. The first acceptance case is a billing operator explaining one customer invoice line back to an eligible provider charge, contract revision, calculation and independent decision. The same evidence must also explain an excluded line. **The Go path cannot currently claim FOCUS 1.5 support.** No live provider, tenant, payment, invoice transmission or production data was used.

[Owner decisions OD-1 to OD-7](../HYB-492/design.md#12-owner-decisions-this-design-follows) prioritize MSP monthly settlement. [Domain ownership](../../planning/v1.16/domain-contracts.md#data-ownership) separates source, contract, reconciliation, claims and issuance. The [earlier review](../../reviews/HYB-491-competitors-and-intent/planning-alignment.md) predates several integrations. Retain its task intent and use current code for capability. Local v1.16 detailed-requirements.md:25,95,179 and architecture.md:16,82 add direct versus resale responsibility, dated FX precedence, provider roles, potentially more than one million rows per day and overlap controls. These local inputs are absent from the tracked baseline. Volume is a design input, with no throughput result.

## A synthetic acceptance case

For month M, supplier invoice A includes USD 100 of resale usage and a USD 10 supplier credit. A separate directly billed customer account reports USD 40. Reconcile A to USD 90 and retain the separate USD 40 as evidence. Under a synthetic contract that explicitly passes through this credit and marks up the net by 10%, the draft sale is USD 99. A separately approved USD 4 downward net adjustment yields USD 95 before tax. The original sale remains USD 99. The source reconciliation remains USD 90. The direct charge contributes nothing to this resale invoice. These values are test inputs, never default commercial rules.

Show the chain S03 → S06 → O04/O03 → B04/B05 → B08 → B09 → I01 → R02, preserving the authorized month, account and contract context. The operator must be able to locate the USD 10 credit once, reconcile the USD 9 markup and identify who approved the USD 4 change. A replacement manifest invalidates dependent evidence. Apply HYB-537's supersession block before issue or close until replacement or independently approved retirement. After close keep the frozen basis and correct the issued document. Do not sum an additional EUR charge with USD. Never expose supplier margin or another customer's evidence to the portal.

## Standard and implementation

The [FinOps Foundation announcement](https://www.finops.org/insights/introducing-focus-1-5/) records ratification on 2026-12-03. Research used the [final v1.5 tag](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/releases/tag/v1.5) at the commit in Sources. The [data model](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/blob/v1.5/specification/datasets/data_model.md) and [model rules](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/tree/v1.5/specification/requirements_model/releases/1.5) govern applicability. Provider availability, consumer import coverage, financial correctness and conformance of a generated export need separate evidence.

| Dataset | Trigger and proposed acceptance |
|---|---|
| CostAndUsage | Mandatory. Validate version, metadata, column presence, types, null rules and applicable row and group rules. Preserve evidence of extensions and unknown fields. |
| BillingPeriod | Payable invoices. Resolve the provider billing window independently from usage, import and customer billing periods. |
| InvoiceDetail | Payable invoices. Reconcile by workspace, issuer, invoice, currency and documented scope. Treat detail as reconciliation evidence to avoid counting usage twice. An invoice ID may be provisional. |
| ContractCommitment | Contract commitments. Link commitment terms to applicable charge periods and prevent duplicate allocation of purchases and covered usage. |
| SkuPrice | Conditional preview for unit pricing. Keep price estimation separate from invoiced facts and exclude the preview from a core conformance claim. |

The [1.5 change log](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/blob/v1.5/CHANGELOG.md) also changes how savings should be interpreted. Distinguish negotiated terms from applied commitment benefits. Keep billing and pricing currencies independent. Keep BilledCost for invoice reconciliation and EffectiveCost for economic cost analysis, with the contract explicitly selecting the rating basis. Preserve both pricing and consumed units. InvoiceIssuerName, ServiceProviderName, HostProviderName and the MSP selling party can differ. A required HostProviderName column can contain a permitted null.

### Evidence from the current tree

| Location | Observed limitation | Required change before enablement |
|---|---|---|
| packages/contracts/focus/embed.go:5–14 and NOTICE.md | Only the 1.2 subset is embedded. The separate 1.3 JSON is also a derivation. | Pin an independent version, dataset, profile, digest and attribution per contract. Preserve legacy bytes and replay. |
| apps/api/server/normalizefocus.go:10–34,49–71,142–155 and normalizecmds.go:514 | Source selection, mapping, exact decimal profile, digest and ignored header catalogue are bound to 1.2. | Resolve an explicit version before parsing. Reject mismatches, ambiguous headers and unsupported conditions before adoption. Never silently downgrade. |
| apps/api/server/focusconncmds.go:212, focusreceipts.go:167,200 and candidatefocussource.go:10–61 | Registration, receipt and charge provenance carry the existing selection. The latter pages input then accumulates all rows. | Bind version through manifest, mapping, receipts, replays and approval digest. Validate bounded memory with representative row widths and restart before claiming volume support. |
| apps/api/server/chargebindingroles.go:23–25 and apps/console/src/modules/pricing/pages/billing-setup/target-fields.ts:3–5 | The available cost target and quantity roles name the old subset. | Drive supported roles from the approved server contract. Revalidate saved selections when switching versions. |
| apps/console/src/modules/onboarding/setup/copy.ts:109–111,169–176 | AWS setup describes 1.2 and qualifies pro forma export availability. | Show actual provider, agreement, export format and tested version separately from target coverage. |

### Column gap by feature level

Static name comparison only. For each Markdown column file under the pinned Cost and Usage dataset, read Column ID and Feature level. Subtract distinct non-null fields[].source values in packages/contracts/focus/1.2.json. Same names provide no assurance about types, nullability or meaning. Legacy ProviderName and PublisherName need evidence-based mapping. Neither establishes both hosting and service identity.

| Level | Columns in 1.5 | Names absent from the 1.2 mapping |
|---|---:|---|
| Mandatory | 21 | BillingAccountName, ChargeDescription, HostProviderName, ServiceProviderName |
| Conditional | 44 | AllocatedMethodId, AllocatedResourceId, AllocatedResourceName, AllocatedServiceName, AllocatedTags, BillingAccountType, CapacityReservationId, CapacityReservationStatus, CommitmentDiscountCategory, CommitmentDiscountId, CommitmentDiscountName, CommitmentDiscountQuantity, CommitmentDiscountType, CommitmentDiscountUnit, CommitmentProgramEligibilityDetails, ContractApplied, CredentialId, InvoiceDetailId, InvoiceId, PricingCategory, PricingCurrency, PricingCurrencyContractedUnitPrice, PricingCurrencyEffectiveCost, PricingCurrencyListUnitPrice, PrincipalId, RegionId, RegionName, RequesterDetails, ResourceName, ResourceType, SkuId, SkuMeter, SkuPriceDetails, SubAccountName, SubAccountType |
| Recommended | 4 | AllocatedMethodDetails, AvailabilityZone, ChargeFrequency, ServiceSubcategory |

For requester attribution, apply the operating condition before requiring PrincipalId, CredentialId or RequesterDetails. Treat identifiers as sensitive metadata. Never ingest secret material as an identifier. Deny unapproved disclosure in details, search, exports, logs and assistant answers. For split allocations, reconcile the allocated amounts once and retain method and AllocatedServiceName. For AI usage preserve ModelDeveloper, ModelFamily, ModelId, ModelVersion, TokenDirection and TokenCacheAction within SkuPriceDetails when applicable. Exercise mixed tokens, cached reads and writes, and non-token charges without inferring missing classifications.

Column names and classifications above are a comparison derived from the [FOCUS specification](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/tree/v1.5/specification/datasets/cost_and_usage/columns). Copyright Joint Development Foundation Projects, LLC, FinOps Open Cost and Usage Specification (FOCUS) Series and its contributors. [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). This comparison omits the normative rule text.

## Provider-specific evidence

The following are design constraints from official documentation accessed 2026-12-17. They do not establish native 1.5 availability for any provider.

| Provider | Operator test |
|---|---|
| [AWS Billing Conductor](https://docs.aws.amazon.com/billingconductor/latest/userguide/understanding-proforma.html) and [Data Exports](https://docs.aws.amazon.com/cur/latest/userguide/dataexports-create.html) | Separate invoice basis from pro forma pricing and billing group scope. A custom credit must not be applied twice. Hold overlapping payer and member exports until the authoritative source is selected. |
| [Microsoft CSP reconciliation](https://learn.microsoft.com/en-us/partner-center/billing/read-your-bill) and [Azure scopes](https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/understand-work-scopes) | Distinguish partner, customer and subscription. Compare daily rated usage against invoice reconciliation with aligned pretax scope. Surface non-usage items, adjustments and unmatched credits before finalization. |
| [Google Cloud detailed export](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/detailed-usage) and [FOCUS setup](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-focus-setup) | Preserve reseller parent and billed subaccount, project and invoice month. A late tax or adjustment can have a different usage month. Check source retention and authorized evidence availability independently. |

## Screen-by-screen review scope

The [50-screen mapping](../HYB-492/design.md#23-mapping-of-all-50-screens) supplies identifiers and tasks. The local Korean wireframes under docs/ui/screens were rendered as contact sheets for structural comparison. Most billing and source screens repeat a table, side panel and lower summaries. This makes operational differences hard to see at overview scale. O04 has a [customer hub specification](../../ui/screens/O04/spec.md) instead of a local wireframe. These SVGs are local references, absent from this Git tree. They predate the [current visual system](../../design-system.md). No live layout finding or owner acceptance is inferred.

The existing MonthPage.tsx:27–63 in apps/console/src/modules/calculation/pages/billing-runs already presents charge, margin, waivers, pending approvals and blockers. Preserve that context. Check the scope of the ready count against pagination before using it to close. The [interim registry](../../../apps/console/src/app/interim-panels.ts) includes whole screens and individual tabs. [Route selection](../../../apps/console/src/app/live-screens.ts) varies by audience and local mode. A screenshot of one route does not establish another route's behavior.

Use [Cloudscape collection patterns](https://cloudscape.design/patterns/) for scoped filters and contextual inspection. Retain the full viewport, neutral boundaries, keyboard focus, tabular LTR numbers, currency codes and localized dates. In every screen distinguish withheld, unavailable, partial, empty and known zero. Test return navigation, denied deep links and long identifiers. Verify KO, EN and AR at desktop and 390 px. The following are proposed acceptance scenarios, separate from implementation status or visual sign-off.

| Screen | Operator decision and evidence to inspect |
|---|---|
| S01 | Choose a provider account, opaque credential reference, tested version and export scope. Show the last successful delivery independently from connectivity. |
| S02 | Check setup rights separately from ongoing collection rights. Show unsupported agreements and the authorized fallback. |
| S03 | Compare declared dataset, observed schema, manifest revision, coverage and active versus held replacement. |
| S04 | Trace a customer charge to provider, host, issuer, resource, billed and effective cost, consumed and pricing units. |
| S05 | Inspect immutable evidence, mapping revision, retention status and restricted attributes without disclosing secrets. |
| S06 | Explain each variance by invoice, currency, period, missing scope, duplicate, late credit or rounding. |
| O04 | Select a customer and follow account, contract, usage and invoice links without losing month or scope. |
| O01 | Distinguish legal party, organization and account. Deny access based on a matching display name alone. |
| O02 | Preview dated reassignment across month boundaries and preserve historical ownership. |
| O03 | Confirm payer, direct versus resale path, service fee, eligible items, effective revision and payment terms. |
| B04 | Preview the applied rule, excluded lines, tier, quantity basis and contract exception before requesting approval. |
| B05 | Trace FX source, fee, approved snapshot, rounding and hold reason in both currencies. |
| B06 | Explain commitment purchases, consumption, unused cost and coverage without counting a benefit twice. |
| B07 | Separate marketplace seller, hosting provider, invoice issuer and pass-through eligibility. |
| B01 | Reconcile the cost pool to eligible infrastructure costs without re-adding an imported cloud charge. |
| B02 | Verify measurement interval, missing usage, units and asset ownership at the charge date. |
| B03 | Trace the allocation method, recipients, rounding remainder and unallocated amount back to one pool. |
| B08 | Identify the blocking customer, affected amount and next permitted action. Keep rated and adjusted figures distinct. |
| U02 | Inspect cutoffs, timezone, late inputs and the exact stage that prevents closing. |
| B09 | Compare original and proposed amounts, evidence revision and conflicts of interest before decision. |
| B10 | Verify how much of an eligible source is already claimed, reversed and still available. |
| B11 | Separate pre-issue adjustment, available credit, reservation and inquiry. Explain withdrawal, decline and supersession. |
| I01 | Verify approved evidence, restated net, tax and remaining creditable amount before correction. |
| I02 | Distinguish ERP submission, acknowledgement, rejection and retry. Show duplicate protection and synthetic scope. |
| I03 | Inspect file digest, approval, expiry and replacement status before handoff. |
| I04 | Verify recipient scope, document revision, package contents and delivery status before transmission. |
| R01 | Compare only compatible periods, cost bases and currencies. Keep provisional and final margin separate. |
| R02 | Follow actor, decision, source revision and correction history without exposing restricted payloads. |
| U01 | Start from the billing month, unresolved exposure and next step. Preserve internal chargeback semantics. |
| U03 | Separate assigned decisions, work in progress and completed jobs. Restore the initiating context. |
| U04 | Group actionable blockers by owner, due date and affected scope with a recovery path. |
| C01 | Show the authorized customer's payable amount, currency and period without supplier costs or margin. |
| C02 | Trace disclosed invoice usage while withholding internal rates, identifiers and other customers' rows. |
| C03 | Follow an inquiry and its resolution without presenting the inquiry as an approved credit. |
| L01 | Enter the intended workspace and recover keyboard focus after failed sign-in. |
| L02 | Check invitation scope and expiry without leaking unrelated workspace membership. |
| L03 | Provide a recovery path with indistinguishable unknown-account responses. |
| M01 | Review membership scope, affected proposals and consequences of removing a billing operator. |
| M02 | Distinguish configured sign-in methods from verified availability and recovery readiness. |
| M03 | Show effective rights, validity and separation constraints for the resource under review. |
| M04 | Separate machine collection rights from human approval rights and show rotation status without secret values. |
| M05 | Review personal sessions and security changes without exposing tenant-wide information. |
| P01 | Distinguish service health, processing lag, queue saturation and business readiness. |
| P02 | Trace integration retries, target scope and last confirmed outcome with redacted diagnostics. |
| P03 | Identify the recovery point and whether evidence, manifests and journals reconcile after restore. |
| P04 | Show retention scope, active holds and consequences for historical proof before deletion. |
| P05 | Tie readiness claims to the exact build, tested version and outstanding checks. |
| P06 | Make synthetic scope and reset consequences explicit before changing demo state. |
| P07 | Distinguish entitlement, expiry and retained read access from actor permissions. |
| A01 | Link answers to authorized source evidence and freshness. Never present an assistant suggestion as a financial decision. |

## Delivery order and proof required

1. Preserve HYB-537's staged release gate. Complete document, issue and close integration together before enabling release. Follow with B11 and the existing HYB-492 dependencies. The screen inventory above does not reorder those dependencies.
2. For 1.5 start with versioned contracts and synthetic positive and negative fixtures for each operating condition. Review financial, tenant, data and API changes before code. Pin the old receipts and digests. Verify missing column versus permitted null, precision and currencies, repeated imports, mixed versions, malformed nested data, held revisions and restart.
3. Trace the same synthetic invoice through normalization, customer attribution, pricing, approval, document and reporting. Prove cross-workspace denial, duplicate exclusion, reconciliation, stale evidence and adjustment recovery. Measure memory and latency separately from correctness on a representative volume.
4. Review current rendered screens against the cases above, beginning with S01–S06 and B08. Preserve screen item IDs. Use the designated visual lead, terminology review and owner confirmation for each revised screen. Require real evidence for any supported provider/version combination. A successful parser alone does not qualify it.

## Verification boundary

Static research on mac_mini at main `1be2e7a6`. Source inspection, local wireframe overview, version comparison and scenario mapping only. No current browser session, live provider verification, performance measurement, UI acceptance or product conformance test was performed for this report. No new service capability is enabled.

Independent static reviews of blob `fd16c802` on 2026-12-17 passed for financial/data interpretation and for screen requirements, writing and tenant boundaries. Python checks passed for the exact set of 50 screen IDs against HYB-492 §2.3, local path existence, front matter, balanced fences and credential patterns. `git diff --cached --check` passed. `python3 -m unittest discover -s tests/docs_format -v` failed on existing HYB-341 status values. Those files are outside this change.

## Versioned validation and intake design

The owner ordered implementation after HYB-537 on 2026-12-17. Root owns packages/contracts/focus and the S03 imports-service integration on the HYB-538 branch based at 93e8606f. Independent financial/data and permission/contract reviewers cover both design and change. This increment checks export structure before any mapping is eligible. It does not route unverified 1.5 input through 1.2.

- Use a separate SHA-256 pinned 1.5 JSON contract and a Go structural validator. Extract canonical dataset and column IDs, feature levels, nullability, types and JSON container from the pinned final release above. Use dataset.md rules for the three blank condition cells. Require consumption currency for PricingCurrencyEffectiveCost, plus unit pricing for the two corresponding unit prices. ResourceType requires both provisioned resources and type assignment. Keep recommended fields advisory. Require CostAndUsage, both invoice datasets for payable invoices, ContractCommitment for contract commitments, and preview SkuPrice for unit pricing. Track preview distinctly. Legacy bytes, selection, receipt IDs and digests stay unchanged.
- A caller supplies an explicit complete set of true or false operating conditions, version and digest. Reject absent or unknown flags, duplicate dataset or column IDs, wrong version, unknown non-extension columns, absent mandatory or applicable conditional fields, and inconsistent row width. Limit inputs before processing. Support bounded x_ extension names as opaque columns. Do not disclose raw inputs, extensions, attribution values or secret material in diagnostics. Accept null only through a nil cell when the column permits it. No empty-to-zero conversion. Validate UTF-8, exact decimal strings within the existing 20 integer and 18 fractional digit profile, UTC seconds, currency code shape, period order and JSON container, depth and duplicate keys. Reject unsupported number representations without rounding. No storage, cross-workspace joins, logging, or economic effects.
- The S03 intake screen uses the same static contract for a localized local header comparison. Accept only a bounded list of column names, no file upload, row values, persistence or network calls. Show mandatory gaps, conditional fields separately by operating condition, preview status, unsupported columns and missing or duplicate names. Never echo unrecognized input. Reset on scope change. No positive readiness, provider capability, invoice approval or compliance claim follows from the comparison. Keep the existing upload and collection controls separate. Use the visual lead and TW review for this change.
- Check all operating conditions against positive and missing headers, required datasets, malformed and mixed inputs, precision, nulls, timestamps, JSON and old digest stability. Test UI comparison logic and inspect isolated renders. Full semantic rules, official metadata validation, provenance, provider enablement, billing joins, reconciliation, grouped totals and owner acceptance remain separate pending work. The operator must not use a structure result as permission to bill.

### Structural increment evidence on mac_mini, 2026-12-17

Independent financial/data and tenant/public-contract design review passed on the final design above. The implementation in this commit derives 150 definitions from the pinned dataset column files. `packages/contracts/focus/1.5.json` has SHA-256 `37846a2ebec915d9f78013a792021d3f12978af40d929d061924de306d6a29bb`. The Go profile checks 26 explicit conditions. It restricts currency strings to three uppercase letters without validating ISO membership. Nonstandard provider credit units, scientific notation, unsupported date forms and values outside this profile require separate handling. No fallback to 1.2 is provided. The S03 comparison is local to the authorized intake list. It cannot validate row semantics.

- PASS on the initial implementation using `go test -count=1 ./packages/contracts/focus -run '^Test(Structure15.*|TheEmbeddedContractIsTheFileOnDiskWithItsPinnedDigest|TheNoticeCarriesTheUpstreamLicence|SourceRules)$'`. PASS on `go test -count=1 ./packages/contracts/focus -run '^Test(Structure15Values|SourceRules)$'` after tightening nested numbers. The financial review passed. The contract reviewer initially rejected multiline header input and nested exponent/precision bypass. Bounded re-review passed after correction.
- PASS on the initial and corrected S03 inputs using `node_modules/.bin/tsx --test src/modules/sources/pages/imports-service/focus-header.test.ts` and `node_modules/.bin/tsc --noEmit --strict --skipLibCheck --target es2022 --module esnext --moduleResolution bundler --jsx react-jsx --resolveJsonModule --types vite/client,node src/env.d.ts src/modules/sources/pages/imports-service/{Screen.tsx,focus-header.test.ts}` under apps/console. TW re-review passed after provider-credit clarification and Arabic count isolation.
- Claude CLI ui-designer supplied the layout after seeing current isolated S03 renders. Visual comparison used the references above and synthetic empty, result and preview panels at widths 390 and 1440 for KO/EN/AR in Chrome 159 on macOS 26.2. No document overflow observed. The sampled border colors include the primary action during hover. No owner acceptance, native review or full-session QA. The first review found a wide select and Arabic chevron collision. Second review FAIL on select inset and RTL alignment despite resolved overlap. Deferred for owner review under the two-attempt limit.

## Synthetic CostAndUsage integration

The next implementation unit after db5251a9 connects the structural contract to the existing Go intake and normalization pipeline. Root owns the mapping derivation in packages/contracts/focus, apps/api/server integration and scoped synthetic tests. Independent financial and tenant/contract reviewers cover design and change. This is an explicit, deliberately narrow test profile, not a default for unknown providers.

- In SeedSample only, explicit source version `focus-1.5-usage` selects a pinned `focus-1.5-subset` mapping and distinct decimal profile ID with the same exact limits. This choice declares UsageMeasurement true and other conditions false for this synthetic fixture. Require all 21 mandatory headers plus ConsumedQuantity and ConsumedUnit. Refuse extensions, ignored fields, other datasets, corrections, non-Usage categories, blank measurements and unsupported nulls. Keep the four billing-currency cost measures separate, preserve the host, service provider and issuer, and bind BillingAccountId to the selected synthetic scope. Only BilledCost with BillingCurrency may control the file. The mapping predicate and structural digest are independently pinned. No connector advertises 1.5.
- Use existing mapping declaration and independent adoption, upload checking, stated totals, publication, counted normalization, input review and reconciliation. Never auto-approve. Validate structural rows on admission and refuse mismatched artifact profiles on manifest replay in either direction. Protect the same workspace, provider, scope and month against simultaneous legacy and 1.5 targets, since CountKey includes target. Reuse the established replacement gates within one version. Preserve 1.2 bytes, IDs and snapshots when only 1.2 data is present. Expose the actual version on receipts and per-run provenance. Include both versions in status and overview where scopes differ. No double-counting InvoiceDetail as a charge.
- Verify explicit adoption, wrong source rejection, scope and amount checks, mixed input refusal, exact normalized cost, reviewed input and legacy regression with synthetic records. No new provider, real account or role. Full multi-dataset financial semantics, unsupported currencies, inferred provider capability and production activation remain excluded from this profile.

### Integration evidence on mac_mini, 2026-12-17

The integration revision immediately following db5251a9 adds the profile above. S04 identifies sample declarations and the billing setup reads available versions from the server. Only an unsupported optional target is omitted. The legacy default stays selected. No layout redesign in this increment.

- PASS for independent financial/data and tenant/contract design and Go change review. The console contract review initially failed because a mismatched target could supply fields or expose adoption actions. Re-review passed after enforcing unique version ownership and rejecting mismatched adoption reads. Financial terminology review passed with the USD wording clarified to identify the sample. Native-language review is pending.
- PASS for selected behavior in `go test -count=1 -timeout 6m ./apps/api/server -run '^Test(Usage15.*|BindingSourceVersionsAreTheDeclarableOnesAndTheSeed|TargetFieldsRead|TheFocusFixtureNormalizesAndCountsThroughTheCommands|TheNormalizeJournalKeepsTheCountedRunAcrossRestarts|FocusOverviewSumsCountedRowsExactly|FocusReceiptsListTheWorkspaceFocusDeliveries|AnEligibleFocusRunCapturesAnExactCandidateThatCanBeRequested)$'` (the original selection also ran TestSourceRules, which failed on the new file's package imports). The synthetic HTTP test preserved USD 0.200000000000000001 through reviewed candidate capture. Moving registration and digest functions without behavior changes into normalizefocus.go resolved the import boundary. PASS with `go test -count=1 ./apps/api/server ./packages/contracts/focus -run '^TestSourceRules$'`.
- PASS in apps/console for `node_modules/.bin/tsx --test src/modules/pricing/pages/billing-setup/target-fields.test.ts` before the mismatch fix and `node_modules/.bin/tsx --test --test-name-pattern="sample usage" src/modules/sources/pages/normalized-runs/model.test.ts src/modules/pricing/pages/billing-setup/target-fields.test.ts` after. Scoped strict TypeScript passed for Mappings.tsx, Propose.tsx and both test files with src/env.d.ts. Isolated synthetic S04 reads displayed the sample usage target after submitting the version in KO, EN and AR at 390 and 1440 pixels. No authenticated UI or billing setup render verification.
- UNVERIFIED for production ingestion, complete row and group rules, additional datasets beyond structural checks, new-profile restart, volume, the combined resale and credit scenario above, and owner screen acceptance. The assessment of main describes the starting point. This profile does not establish full FOCUS 1.5 support.

### S03 reopened on 2026-12-17

The owner reopened the two select findings at 15d5b029. Root kept the existing design and restored inherited direction, 12px at the text start and 32px at the chevron. PASS for isolated synthetic Chrome reads on mac_mini at 390 and 1440 px in KO/EN/AR. The harness required the Markdown notice loader. Claude CLI ui-designer passed KO mobile, EN desktop and both AR renders for the scoped findings, inferring the reference comparison. Arabic desktop width varies with root font size. No claim of session verification or owner acceptance.

### Nested records and condition coverage

On 158e6e4e root owns packages/contracts/focus and this assessment. The independent contract and financial reviewer checks the design and change. Extend Layout15.CheckRow after its structural validation with the [six published nested schemas](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/tree/09d09ab07fbbb098eea09452222154c5d14eb407/specification/schemas/datasets) for AllocatedMethodDetails, CommitmentProgramEligibilityDetails, ContractApplied, RequesterDetails, ContractCommitmentApplicability and preview SkuPriceEligibility. Apply only to known present non-null columns. Preserve bounded duplicate-key and numeric checks. Use exact JSON numbers for ratios and distinguish absent, null, false and zero. Reject schema errors without echoing values. Keep structural catalogue bytes, 1.2 and the disjoint 23-column synthetic mapping unchanged. No new API, stored data, approval, payout or conversion of preview information into billable usage.

Exercise positive and negative nested records, each condition toggled from all enabled, required column omissions and the existing structural row cases. Do not conflate validation of these six schemas with model-wide compliance, tenant access or provider support.

Independent design and implementation review PASS on the nested checks and numeric boundaries. On 2026-12-17 mac_mini, `go test -count=1 -run '^Test(Nested15|Conditions15|Structure15Values|SourceRules)$' .` in packages/contracts/focus passed nested, row and source cases but failed the expectation that AvailabilityZone was mandatory. The pinned contract recommends that field. The corrected test permits the omission and still requires an explicit condition. PASS on `go test -count=1 -run '^Test(Conditions15|SourceRules)$' .` with all 26 switches. The result covers nested schemas within product limits, without certifying the complete model.

### Issued invoice comparison

At bb304ffc root owns packages/contracts/focus and this assessment. The independent financial and contract reviewer checks both design and change. Add a pure Layout15 check for an already authorized single-workspace snapshot scoped to one issuer, billing account, invoice, currency and interval, matching modules/reconcile/profile.go. No persistence, tenant access, release decision, new server route or provider authorization. Accept one Closed BillingPeriod row, Issued InvoiceDetail rows and associated CostAndUsage rows in the declared layout. Require the PayableInvoices condition. Validate every row before use. Refuse incomplete IDs, mixed scopes, unmatched details in either direction and duplicate detail IDs. Never deduplicate usage by identical values. Unique artifact and row identity remain prerequisites at the intake boundary.

Compare InvoiceDetail BilledCost exactly to independent statement amounts by detail and sum to the stated invoice total. Compare signed CostAndUsage BilledCost separately by detail and invoice against the published [rounding tolerance](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/blob/09d09ab07fbbb098eea09452222154c5d14eb407/specification/appendix/rounding_variance_tolerance.md). Use exact squared comparisons and inclusive limits. Restrict the initial currency table to USD, EUR, JPY and KRW with known subunits. Refuse unsupported currencies. Do not combine payment amounts, EffectiveCost or another invoice. No adjustment or tolerance write-off. The check only answers whether the supplied totals correspond. It cannot validate historical transitions, artifact completeness or source authority.

Test synthetic usage and credit, wrong scope, open states, missing and repeated details, exact statement mismatch, signed precision at the floor and statistical limit, and cumulative variance beyond invoice tolerance. Reuse prior structural evidence.

Design correction after independent review. Under the [invoice BilledCost rules](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/blob/09d09ab07fbbb098eea09452222154c5d14eb407/specification/datasets/invoice_detail/columns/billedcost.md), require a separate non-tax comparison with non-tax row counts, plus individual detail checks including tax and the full payable comparison. Never let tax mask other variance. Require recognized categories, segregate tax and allow mixed non-tax categories only under an aggregate Usage detail. Check the tax-offset counterexample. [Minor units](https://docs.adyen.com/development-resources/currency-codes/) checked 2026-12-17. The variance check is confined to the FOCUS comparison, without changing product reconciliation thresholds.

Independent design re-review and implementation review PASS after tax separation. On 2026-12-17 mac_mini the initial `go test -count=1 -run '^Test(Invoice15.*|SourceRules)$' .` in packages/contracts/focus passed tolerance and source checks. The duplicate fixture changed the first ID, causing a statement mismatch before duplication. Repeating the first ID on the second record isolated the intended refusal. PASS with `go test -count=1 ./packages/contracts/focus -run '^Test(Invoice15|SourceRules)$'`, including 32 seeded permutations with signed high precision, tax offsets and invoice-level variance. This is a standalone file-contract comparison. No live or stored supplier invoice was reconciled.

### S01 MSP connection collection

Following aaf097d3, root owns Hub.tsx, screen-copy.ts, cloud.css and the connection hub render tests under apps/console/src/modules/onboarding/setup and the terminology record. Follow the Cloudscape collection and Microsoft scope references above. Claude CLI ui-designer inspected the synthetic KO desktop and EN/AR mobile hub. Keep seven columns with extra space for state and delivery. Preserve the account suffix and current detail link. Show last check time independently from the counted delivery's month, revision, UTC time, rows and held notice. Use the shared full-row mobile behavior on the two evidence cells. Keep localized readable secondary text and allow extra date width. Avoid a universal connection success indicator or inferred provider/version badge. The read contract provides neither proof of version nor secret access. No additional reads or rights. Verify distinct times, waiting, held, missing reads, masking, narrow and desktop KO/EN/AR layouts and independent wording review.

S01 checks on mac_mini 2026-12-17. PASS for `node_modules/.bin/tsx --test --test-name-pattern='hub rows|the hub keeps' src/modules/onboarding/setup/{connection-render,render}.test.tsx` under apps/console and scoped TypeScript with the flags above, Hub.tsx and connection-render.test.tsx. TW found an unsupported assumption that any held-list entry was newer and held. The designer found 12px actionable notes. Now distinguish actual refused and held outcomes without asserting ordering and show 14px text. PASS for the changed hub rows test, scoped TypeScript and bounded TW and Claude CLI ui-designer re-reviews. Isolated KO/EN/AR Chrome at 390 and 1440 px showed no horizontal overflow. Only supplied reference summaries were used by the visual lead. No native-language, owner, authenticated or actual account acceptance.

### Artifact metadata binding

Following 69b41bc5, root owns packages/contracts/focus and this assessment. An independent reviewer covers the design and change for file-contract and completeness risks. Under the [pinned metadata rules](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/tree/09d09ab07fbbb098eea09452222154c5d14eb407/specification/metadata), check a normalized single-generator snapshot of one active instance and one referenced schema per dataset against Layout15. Require an independent expected generator and artifact references for dataset, instance, schema and time-series mode. Require exact ID matches, unique active instance and schema IDs, creation date, version, column order, names and normalized logical types, including extension names and required Tags provider prefixes. Preserve structural contract bytes. Accept optional recency reports only with matching instance, update times, explicit completeness for snapshots or valid non-overlapping sectors with explicit completion flags for time series. Reject unknown or duplicate associations. False means a valid report of incomplete data. Absent recency is unknown. No readiness or automatic billing follows from validation.

Use typed Go input for already decoded records to avoid prescribing a provider transport. Require callers to supply authoritative references separately. Exclude provider parsing, historical schema changes, optional encoding and precision attributes and verification of truth or coverage of the reported intervals. Exercise all datasets, swapped schema IDs, unknown columns, malformed timestamps, missing flags, duplicate IDs, incomplete sectors and unknown recency. No storage, network or permission changes.

Design correction. Require a nonblank DatasetInstanceName for every declared instance and a valid metadata-level RecencyLastUpdated even when the optional Recency collection is absent. Missing reports still imply unknown completeness. Retain extension names in the layout and require independent normalized extension types from the artifact reference.

Independent design re-review and implementation review PASS after adding required instance names and metadata timestamps. PASS on mac_mini, 2026-12-17 with `go test -count=1 -run '^Test(Metadata15|Structure15|SourceRules)$' .` in packages/contracts/focus. Includes a five-dataset snapshot, out-of-order sectors without input mutation, an extension and missing and incomplete reports. The normalized type vocabulary uses the structural catalogue's String, Decimal, Date/Time, Object and Array. Time series have a local 65,536-sector limit per report. Data acquisition and historical versions remain outside this check.

### Customer invoice readability, 2026-12-18

The owner wants customers to identify what they are paying for on the invoice itself and requested a comparison with external billing services. Root owns the comparison at 561f4040 on mac_mini. Evidence is from public documentation accessed on 2026-12-18 and the local synthetic demo. No supplier account, real invoice or customer data was used.

| Official evidence | Surface and observed capability | Application to Hybrid Billing |
|---|---|---|
| [AWS Bills](https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/getting-viewing-bill.html) | The console exposes account, service and region breakdowns and separates invoices. | Show supplier and service first. Keep the account and region available for disputes. |
| [Azure invoice](https://learn.microsoft.com/en-us/azure/cost-management-billing/understand/understand-invoice) | The documented subscription invoice explains service, meter, region, billable quantity and rate. This format does not establish a universal Azure template. | For metered items show the customer's applicable rate, its unit and billable quantity. Identify fixed charges as fixed. |
| [Google Cloud cost table](https://docs.cloud.google.com/billing/docs/how-to/cost-table) | The invoice-month report groups by project, service, SKU and consumption model, with a downloadable breakdown. | Link the invoice subtotal to the exact billed resources and usage periods, preserving credits and rounding. |
| [Microsoft CSP](https://learn.microsoft.com/en-us/partner-center/developer/get-invoice-billed-unbilled-consumption) | Full rated usage includes product and meter names missing from the basic projection. This is partner reconciliation evidence. | Retain human names at ingestion, distinguish customer subscriptions and publish only authorized sale information. |
| [AWS Billing Conductor](https://docs.aws.amazon.com/billingconductor/latest/userguide/understanding-proforma.html) | Pro forma charges can include pricing rules, fees and credits, distinct from the AWS payable bill. | Label seller, underlying provider and document state separately. A supplier bill or a calculated estimate cannot stand in for the customer invoice. |
| [Cloudmore reseller API v1, p. 4](https://www.web.cloudmore.com/hubfs/Cloudmore_API_Documentation%20V1.0.pdf#page=4) | The historical integration guide describes a monthly billing report per organization covering multiple services. It does not establish current UI behavior. | Organize the customer statement by billed organization and month before grouping the underlying services. |
| [Stripe Invoicing](https://docs.stripe.com/invoicing/group-line-items) | Invoice templates can display a group subtotal while hiding line detail. | Keep understandable service subtotals on the document even if a detailed annex is available. Never hide a material fee inside an unexplained total. |

#### Observed gap

The demo home showed USD 60,779.16 for four customers in January 2027, all pending approval. The Fintech explanation showed USD 32,508.83 and a missing service label beside SKU azure-support-standard. The support charge was USD 1,301.09. These are calculation observations, not an issued invoice. The source catalogue at apps/api/demoload/catalog.go:55–67 identifies Azure Support (Standard). The source includes ServiceName (dataset.go:16,206). The demo binding in customers.go:106–107 maps the SKU but omits service. Directly reusing the display name as a pricing key could invalidate spaced names (modules/rating/rate.go:361–365 and types.go:22–34) and affect matching and claim fingerprints (apps/api/server/candidateread.go:268).

The explanation reads line.Service (apps/api/server/billrunexplainlines.go:112), as does the pre-issue preview (financialpreview.go:249). The synthetic ERP document path generates a row ID and component description (financialdocument.go:299). Reconstructed exports do likewise (exportssource.go:96). The invoice inspector shows line.text (apps/console/src/modules/issuance/pages/invoices/Detail.tsx:48). Changing only the operator's explanation leaves the issued description unresolved.

#### Recommended customer contract

1. Show the MSP seller, billed customer, contract or subscription label, service period, currency, state and total. Use document number, issue date and payment terms only from their authoritative records. Keep aggregate operator amounts out of customer documents.
2. Put the recognizable provider, service or plan, customer-facing account alias and subtotal on the invoice. For example, a proposed line for the observed pending calculation reads “Microsoft Azure · Azure Support (Standard) · January 2027 · USD 1,301.09”. It describes one charge only. Show consumption dates separately from invoice month for late items.
3. Provide customer-safe details by region, SKU, usage quantity and unit, pricing quantity and unit where different, applicable customer rate or tier, currency and final charge. Where pricing aggregates several usage records show the charge once with its contributing records. Never substitute supplier unit cost, infer zero for an unallocated row, or reconstruct a selling rate by division. Separately identify applicable support, managed services, discounts, credits, adjustments, taxes and rounding. Reconcile the detail to each subtotal and the subtotals to the payable total in each currency.
4. Carry approved customer-facing descriptions independently of rating identifiers from the reviewed source revision through preview, immutable issue and export. Require the same workspace, customer, contract, period and revision for supporting evidence. Exclude wholesale cost, markup rules, margin, internal IDs and unapproved resource names or tags. Preserve previously issued bytes and digests. For new documents route unresolved service identities to operator review before issuance, without guessing from SKU. Historical documents must not be silently relabeled.
5. Verify a multi-service month, repeated SKUs across accounts, time-shifted credits, fees, aggregated rows, missing names, stale revisions, cross-customer denial and exact currency totals. This is a proposal. No runtime change, provider certification, production invoice, native-language approval or completed customer acceptance is implied.

Verification on mac_mini, 2026-12-18. PASS for the root comparison of public documentation, prior synthetic session observations and cited source paths. Independent static review PASS on the customer contract, financial boundaries and local gap analysis at 561f4040 plus the proposal. External sources, including the supplementary historical Cloudmore reference, and live amounts were not independently verified. PASS for `git diff --check`. Runtime tests NOT_RUN for this document-only change.

## 2026-12-18 · Service-wide presentation and line identity

Root owns the shared console shell, table and summary styles, charge explanation and invoice preview. The CLI ui-designer recommended a flat ledger layout after inspecting six synthetic renders. Use Cloudscape collection density and Google Cloud service hierarchy with existing Plex typography. Keep the server's totals, disclosure boundaries and line order. Put recorded service and SKU alongside the charge before calculations. For recognized FOCUS inputs, resolve service names from retained normalized rows only when the line and digest match. Never infer a subscription, alter an issued document or change a rating input. Check affected renderers and representative synthetic routes in Korean, English and Arabic. Owner acceptance remains pending.

- [Interface Design](https://skills.sh/dammyjay93/interface-design/interface-design) and [Impeccable](https://skills.sh/pbakaus/impeccable/impeccable) informed hierarchy and the removal of repeated decorative containers. No external skill was installed. Adapted [Cloudscape collections](https://cloudscape.design/patterns/) for inline inspection and [Google Cloud cost tables](https://docs.cloud.google.com/billing/docs/how-to/cost-table) for service and SKU identity. Deferred [Stripe-style grouping](https://docs.stripe.com/invoicing/group-line-items) because a page of source rows cannot establish a complete customer subtotal.
- Independent design and implementation review passed for the HYB-538 diff based on 5dd9fb6e, including financial boundaries, permissions, optional product_name and existing terminology. Resolution is bounded to 4,096 retained rows per request. Missing, stale, oversized or inaccessible origins leave the existing service and SKU available where recorded. Issued documents, portal line contracts and subscription names remain unchanged.
- PASS for scoped Go server tests covering demo generation, explanation, preview and source rules. Console explanation render and capture model tests passed (22), as did targeted TypeScript checking. No full suite. The new product name was observed on a synthetic operator explanation. A populated approved preview was not visually verified.
- Chrome visited the design inventory routes at 1440px in Korean. Activation and recovery showed login. Route visits do not verify interactive or role-specific states. Home, monthly runs and customer explanation rendered at 390px and 1440px in Korean, English and Arabic without document overflow.
- CLI ui-designer compared six final synthetic renders and passed the shared shell, metrics and service-first table scope. Remaining observations include the wide M01 sign-in selector, boxed U01 month filter and wrapped source identifiers. Keyboard interaction, screen-by-screen redesign, issued invoice identity and owner acceptance remain open.

### Account summary refinement

The owner requested a customer-readable first view. The CLI designer identified duplicated status, wrapped SKU codes and repeated absent line amounts. Independent design review passed for an operator summary. Use the existing rated amount per matched candidate and currency, verified provider and recorded service names. Keep source lines in one separate disclosure because candidate line pages share a cursor. Show no invented product allocations or fee breakdown.

The implementation against 7dd64bf0 passed independent financial, permission, contract and terminology review. Targeted Go server checks, 23 console tests and scoped TypeScript checking passed. Synthetic Chrome showed the account, provider, recorded services and server-rated amount at 390px and 1440px in KO, EN and AR. Enter expanded additional services and Space opened the calculation details. CLI ui-designer passed summary, disclosure and mobile layout but flagged the AR customer heading. After isolating the customer and month the H1 re-review passed at 390px. Multi-account visual verification, native-language review, approved invoice preview visual verification and owner acceptance remain pending.

## Login-first service design

Root owns presentation in the console service entry frame and the shared workspace layouts. Start with sign-in, account activation and help. The CLI designer inspected the prior L01, U01, S04, M01 and C01 renders. Separate the identity field from the form, keep language selection visible, distinguish sample access, and collapse the illustration on narrow viewports. Preserve prelaunch warnings, focus, submission, recovery and session behavior. Adopt labelled fields and password visibility from [GOV.UK passwords](https://design-system.service.gov.uk/patterns/passwords/). Keep the existing workspace field because the system scopes sign-in by workspace. Verify synthetic entry states and affected console layouts in Chrome.

Independent design and change review passed for the entry frame, application copy and authentication boundaries. The server controls demo availability. Chrome checked sign-in, help, invalid activation, password visibility, language menu, validation links, disclosure and demo entry. KO/EN/AR checks covered 1440px and 390px. Scoped TypeScript checking passed. The CLI designer flagged loss of the invalid border on hover. The correction preserved the error border and a separate 2px keyboard focus outline in all six configurations. The CLI re-review passed the corrected Korean mobile renders. Valid activation, real credentials, screen readers and owner acceptance remain unverified.

### Workspace rollout

Root owns display-only changes to shared navigation and workflow styles, overview order and portal empty values. Follow the CLI design direction to prioritize the home charge, widen the provider table, bound user filters and avoid presenting unavailable portal amounts as figures. Apply restrained section rules to list, editor, setup, report, portal and unavailable states discovered in the route inventory. Keep available actions, permission gates, currency and links unchanged. No new inspection mode, data source or customer access.

Scoped shell and overview tests passed (21), along with targeted TypeScript checks. Independent implementation review found no blocking access or monetary regressions. Chrome visited the Korean desktop console and portal inventory including interim states. Home, users, cost explorer, portal overview, bill runs, customer hub, imports and installation also rendered at 390px and in English and Arabic. No document overflow was observed in the sampled widths. The CLI review flagged R01 amount hierarchy and O04 name truncation and change wrapping. Both were corrected, along with inherited rotation on closed menu icons. The CLI re-review passed the Korean desktop corrections. Chrome checked R01 and O04 at both widths in all three languages. This evidence covers default views, not every subview, role or production workflow. Interim states and disconnected portal readers remain unchanged. Owner acceptance remains open.

## English workspace refinement

The owner identified the monthly bill run as an example of excessive spacing and competing instructions across the service. Root owns shared header, navigation, table styles and B08 presentation. The CLI designer inspected five English views and proposed compact task controls and a single summary band. Adapt the Cloudscape collection pattern already cited above, preserving readable wrapped monetary values rather than truncating long or exact amounts. Independent design review passed for moving only confirmed loaded demo steps into About this data and placing precision and permission notes near the related controls. Keep blockers, counts, unavailable values and the approval gates unchanged. Check the English inventory plus representative narrow, Korean and Arabic renders, and scoped render tests.

The [operating profiles](../../planning/v1.16/overview.md), [workspace design](../../planning/v1.16/ui-design.md) and [monthly close design, §4.1](../HYB-492/design.md) guide this revision after 5098d5a1. The desktop header identifies the signed-in workspace. B08 explains the relevant billing audience, separates cost from charge and margin, shows the approval deadline when available and places close authority under the monthly status. Customer account counts and prior-month changes remain unavailable from this read model.

Independent financial, permission and terminology review passed both the design and source changes. The first scoped run passed 23 tests. After corrections, 17 affected shell and bill-run tests and scoped TypeScript checks passed. Chrome captured 49 English desktop console views and sampled B08 at 390 and 1440 in English, Korean and Arabic, plus English at 1280. Demo steps and exact display were exercised. These checks do not cover all roles, currencies or mobile table interactions.

CLI visual review passed the initial shared shell but failed B08. The second pass confirmed the rights placement and wide column split but still failed on the first English margin percentage wrapping and Arabic decimal alignment at 1440. Workspace truncation at 1280, UTC wrapping and narrow table scrolling remain risks. Deferred for owner review after the second pass. No owner acceptance or merge.

## English menu review at e48bc035

Root reviewed the default English views against the [v1.16 screen catalogue and flows](../../planning/v1.16/ui-design.md) and HYB-492 navigation. Chrome used synthetic data at 1440 × 930 and 390 × 930. The inventory covers 50 route IDs plus the customer charge explanation. The prior monthly detail findings stand separately. Entry checks used the sign-in page, the activation path without a valid invitation and the help query. Portal checks cover the disconnected state only.

### Where work stops

- **Opening a month.** [Bill runs](../../../apps/console/src/modules/calculation/pages/billing-runs/runs-copy.ts#L87) directs operators to Closing to open a run and add customers. [Closing](../../../apps/console/src/modules/operations/pages/core-index-close/copy.ts#L41) explicitly says neither action is available. Make the read-only boundary consistent and link only to an available action.
- **Issuance and delivery.** I01 shows no documents. Its empty state explains the draft prerequisite but offers only refresh in the body. The [I02 interim page](../../../apps/console/src/app/interim-panels.ts#L52) points to Approvals even though [I03 is a child](../../../apps/console/src/app/service-ia.ts#L62) with a month, customer and file view. Surface the authorized file path directly. I04 delivery packages remain unavailable.
- **Customer verification.** [C01–C03](../../../apps/console/src/modules/customer-portal/pages/workspace/Screen.tsx#L7) show disconnected data alongside draft criteria or empty tables. Put connection status ahead of filters. A customer could not verify the billed product, usage, invoice or inquiry here. The operator charge explanation shows an account total and several service names. That does not establish the amount attributable to each service on a customer invoice.
- **Unavailable destinations.** [B11, U03, U04, A01 and P06](../../../apps/console/src/app/interim-panels.ts#L36) also lead to interim guidance. Flag availability consistently before navigation, retaining useful alternatives.

### Other menu observations

| Views | What an operator sees and what to improve |
| --- | --- |
| L01–L03, U01 | Entry and recovery offer a return path. Home prioritizes money on desktop and actions on mobile. Keep the period visible with both. |
| B08 list, B09–B10 | The narrow month list requires scrolling to reach money. Approval filters precede the first request. Lead with the pending decision and amount. Coverage distinguishes missing scope from applied amounts. |
| O01–O04 | Customers pairs status, charge and next action effectively. Tree and change screens put revision metadata before the target. Contracts requires navigating to Products to check what was sold. |
| B01–B03 | No pools or VM history in this sample. The pool instructions expose API operation names. Give the operator a responsible role and next step before technical details. |
| B04–B07 | Source selection and review fields compete on pricing and FX. On mobile the FX form precedes the source picker. Keep the selected source visible. Preserve the distinction between unknown classification and zero purchases or savings. |
| S01–S03 | Connections exposes delivery status. Onboarding is a draft. Received inputs places scope and upload before existing files, pushing file status below the mobile viewport. Lead with receipt failures and completeness for returning operators. |
| S04–S06 | Cost explorer identifies source cost and scope. Evidence is empty until approval. Reconciliation puts permissions and explanatory text ahead of discrepancies. Prioritize unmatched runs. |
| R01–R02 | Reports distinguishes provisional amounts. Repeated no-run messages obscure the active period. Audit has filters and outcomes. Native month and date controls showed Korean formatting in this English session. Keep periods unambiguous. |
| M01–M05 | User selection and account context are visible. Role definitions and several sign-in methods are unavailable. Service account filters occupy substantial desktop space even with no accounts. |
| P01–P05, P07 | Revision details and repeated execution limits precede operational state, especially on mobile. Keep safety limits visible near actions and group technical evidence below the current decision. Licensing is unconfigured in this sample. |

No page-level horizontal overflow or persistent decorative edge strips were observed in the sampled views. Local scrollers remain in tabs and tables. Signed-out requests returned 401 and B10 returned 404 responses with a rendered coverage table. The [coverage fixture](../../../apps/console/src/modules/calculation/pages/claim-history/api.test.ts#L66) handles absent coverage, but individual responses were not classified. This is a visual and navigation review. Other locales, populated customer documents, complete keyboard and assistive technology journeys, permission permutations, mutations and owner acceptance remain unverified.

## Menu implementation following 619b14b2

Root owned the console presentation changes. Independent design review required the existing disclosure boundary, separate source costs, charge currencies and fees, and no inferred allocations. The CLI designer reviewed desktop and mobile contact sheets and proposed a provider, account and service hierarchy, task-first controls and an early disconnected state. As in the Google Cloud and Stripe references above, the account amount precedes service details. A service subtotal is unsafe on a partial page. The view instead presents individual recorded charges, prioritizing charged lines within the visible subset. Quantity has no unit in this response. SKU, pricing and cost evidence remain in the calculation details.

I01 puts recorded document lines before comparison with a bill run. C01–C03 retain their existing draft features and explicitly identify the missing reader. The console does not expose operator data to the portal. B08 describes the read-only calendar. I02 exposes I03 using the existing allowed related links. Home follows HYB-492 §4.2 mobile action order with the selected month above decisions. Source selection precedes FX editing, received files precede upload, and consecutive months with no run retain their individual states with less repetition. Shared navigation, filter spacing, amount alignment, operational metadata and unavailable panels apply across the menu inventory.

Initial scoped checks found a missing zero distinction in the empty state and an invalid page action tuple. Independent source review also caught a usage-only label and hidden standalone fees. The corrected source passed independent review and scoped TypeScript checks. All 40 tests in the correction run passed. Unchanged invoice, report and interim tests retain the first run's passing results. Chrome checked the English console inventory at 1440 and 390, with targeted 1280, Korean and Arabic samples. The charge list expanded from 50 to 78 lines. No page overflow was detected in these samples. The first visual review flagged missing desktop sheet evidence and mobile action order. The corrected evidence includes desktop captures and mobile Home with filters after actions.

This pass covers the service UI and preserves all seven interim destinations. It does not connect the portal, add missing invoice fields, change financial rules or demonstrate delivery of a real invoice. The demo invoice list was empty. Native date formatting remains host dependent. Keyboard journeys, all role variants and owner acceptance remain open.

The second CLI visual check passed desktop sheet coverage, U01 action order, Arabic amount alignment and source line order. Its overall result was FAIL because the mobile sheet still contained pre-correction captures for I03, B01 and R02 and omitted the U01 footer. Current 390px Chrome reads on those four pages found zero related menus in the header, one in the mobile footer and “Related work” as the last main text. That direct check resolves the location discrepancy but does not constitute independent visual acceptance. Independent mobile confirmation remains pending after two passes.

## Service-first charge explanation after c1680ca6

The owner found repeated source lines too complex to read as a bill. Root owns B08 charge explanation and I01 document detail. The CLI designer compared the English desktop and mobile renders with the previous grouping brief. Adopt the Google Cloud service hierarchy and Stripe grouped-line principle cited above. Keep product lines expandable and preserve the operator's account and calculation evidence. Never present the current bill run as the issued document. The invoice uses the recorded description, amount and tax status, with review metadata collapsed and a single document-level trace limitation.

Independent design review required complete evidence and exact reconciliation. The summary groups [verified service names](../../../apps/api/server/approvalnormalized.go#L434) by provider and charge currency. It uses the service field, SKU or unnamed group when no normalized name exists. Each service includes signed charge entries. Separate fees are never allocated. Exact totals must match both the line totals and the customer calculation. Missing pages, truncated evidence, duplicates or conflicting totals retain the source-line view. Confidential rows remain behind the existing disclosure check.

Independent change review flagged duplicate expected currencies. The fix and regression case passed re-review. The first visual check identified alignment, subtotal, chevron, focus and expanded mobile layout issues. The correction uses the shared chevron, full-width rows, separate provider subtotal and aligned mobile amounts. Twenty scoped charge explanation and invoice tests and targeted TypeScript checks passed after keeping the pagination announcement beside the line sums. Synthetic Chrome checks covered 1440 and 390 in English, Korean and Arabic, including keyboard expansion and exact display. The January sample displays nine service groups for 78 source lines. The portal remains disconnected. The document detail was tested with fixtures, not an issued customer document. Owner acceptance remains open.

CLI visual re-review passed English summary alignment, chevrons, subtotal and focus. Overall FAIL after two passes. Defer Arabic service label alignment, separators between expanded items, desktop quantity alignment and consistent expanded amount weight to owner review.

## Top navigation contrast after aead5cb3

The owner reported a washed-out Korean language selector. Chrome reproduced white lettering on #eef2f5 for both hover and open states. Root scoped the change to the common header, utility disclosure behavior and shell regression check. [Carbon's UI shell guidance](https://www.carbondesignsystem.com/building-blocks/core/components/ui-shell-header/guidelines) separates product identity, system controls and global utilities. Keep that hierarchy with logical RTL placement, retaining existing account order and the canonical search border for contrast. The CLI designer reviewed the Korean states. Use the 48px navy bar with consistent hover fill and white trigger focus. Restrict light hover surfaces to the drawer and flyouts, with dark text and blue focus inside them. The work and help disclosures now reuse the data menu's dismissal behavior to avoid overlapping panels.

Chrome checked Korean, English and Arabic at 1440, 1280, 1024 and 390. Language selection, search focus, utility hover, Escape and mobile drawer colors were inspected. The first CLI check flagged the shared ghost button hover on the account trigger. The corrected desktop and mobile account and mobile menu buttons computed white foreground on the 10% white tint over navy in all three locales. The initial 30 shell, data and contrast tests passed. All 12 affected shell tests passed after the correction. Scoped TypeScript passed with the project's allowImportingTsExtensions setting. The first review noted slight search asymmetry in Arabic at 1280 and a double outline appearance on drawer search. Owner acceptance remains open.

The CLI re-review passed the corrected account and mobile menu hover renders.

## Automatic console language after 5399966f

The owner requested Korean for Korean language preferences, Arabic for Arabic preferences and English otherwise. Root reviewed the default branches in service entry and the console shell. Both now use the primary browser language with the runtime locale as a fallback. Supported explicit route and query choices take priority. A language choice remains in the URL. No location inference, jurisdiction, currency, authorization or translation change is involved.

Nine scoped helper tests and the targeted TypeScript check passed. Chrome contexts for ko-KR, ar-SA, fr-FR and en-US rendered the expected language and direction on sign-in, signed-in Home, a direct Approvals route and preview Home. Selecting Korean in the Arabic context persisted across reload of that URL. System fallback was tested with supplied locale values. Native OS settings were not changed.
