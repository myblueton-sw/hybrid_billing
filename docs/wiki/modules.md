---
type: Reference
title: Domain module index
description: Responsibilities and source locations for the Go and Python domain modules.
status: draft
ticket: HYB-573
updated: 2026-12-31
---

# Domain module index

[Wiki home](README.md) · [Menu reference](menus.md)

Use this index to locate the code behind a question. Each link opens a source directory. The groups organize related responsibilities for readers. They do not imply a call order or a separate deployed service per directory.

## Identity and access

| Source | What to inspect |
| --- | --- |
| [identity](../../modules/identity/), [passwords](../../modules/passwords/), [authpolicy](../../modules/authpolicy/) | Find people, password links, sign-in policy evaluation and publication. |
| [auth](../../modules/auth/), [gate](../../modules/gate/) | Trace authorization decisions, approval inspection and enforcement. |
| [accesschange](../../modules/accesschange/), [bulkrevoke](../../modules/bulkrevoke/), [accesshistory](../../modules/accesshistory/) | Follow access requests and revocations through bulk jobs and historical attribution. |
| [customeraccess](../../modules/customeraccess/), [disclosure](../../modules/disclosure/), [customerusage](../../modules/customerusage/) | Check customer admission, visible projections and usage export packaging. |
| [internal](../../modules/internal/), [financialpermission](../../modules/financialpermission/), [financialrequestauthority](../../modules/financialrequestauthority/) | Inspect the shared grant machinery and checks on financial permissions and requests. |
| [inputauthority](../../modules/inputauthority/), [pricingauthority](../../modules/pricingauthority/), [termsauthority](../../modules/termsauthority/) | Locate grants for inputs, pricing and terms. |
| [draftauthority](../../modules/draftauthority/), [documentauthority](../../modules/documentauthority/), [resultauthority](../../modules/resultauthority/), [protectedauthority](../../modules/protectedauthority/) | Find the registries governing drafts, documents, results and protected operations. |

## Organizations and commercial setup

| Source | What to inspect |
| --- | --- |
| [organizations](../../modules/organizations/), [relationships](../../modules/relationships/) | Look up parties, organization snapshots and planned relationship changes. |
| [contracts](../../modules/contracts/), [components](../../modules/components/) | Follow contract lifecycle, proration, settlement and component definitions. |
| [servicecatalog](../../modules/servicecatalog/), [targetlists](../../modules/targetlists/) | Decode catalog pages and locate target lists. |
| [pricingpolicy](../../modules/pricingpolicy/), [formula](../../modules/formula/), [rating](../../modules/rating/) | Trace policy binding, formula compilation and the composition of rated amounts. A monthly fee requires a period from the first of one month up to the first of the next, including the December to January transition. |
| [fx](../../modules/fx/), [fxsim](../../modules/fxsim/) | Inspect exchange-rate feeds, calendars and conversion alongside simulated inputs. |

## Collection and cost

| Source | What to inspect |
| --- | --- |
| [onboarding](../../modules/onboarding/), [connectors](../../modules/connectors/) | Find cloud setup, adapter capabilities, bindings and overlap checks. |
| [Account scheduler](../../modules/focus_import/schedule.py), [portfolio input](../../modules/focus_import/schedule_portfolio.py) | Follow per-account deliveries into the demo, including separate usage-only and estimate records. |
| [Schedule](../../modules/focus_import/schedule.py), [sample ledger](../../apps/api/server/demo_portfolio_ledger.go) | Trace a pinned receipt snapshot from SQLite through archive verification. The scheduled demo validates outside the reader lock and publishes only against the original revision. |
| [Scheduled attribution](../../apps/api/server/demo_portfolio_basis.go), [scope projection](../../apps/api/server/demo_portfolio_projection.go), [internal review](../../apps/api/server/demo_portfolio_internal.go) | Reconcile assigned cents and usage to each scheduled billing account. Apply grants before returning account links. Bind new internal decisions to this source revision. Existing sample approvals stay separate. |
| [Group upload](../../modules/focus_import/group_cost.py), [hourly comparison](../../modules/focus_import/commitment_scenario.py) | Check complete synthetic CSV coverage, EC2 usage eligibility and full hourly commitment charges. The same engine observes selected verified AWS receipt rows before grouping. No upload is posted to the ledger. |
| [Product analysis](../../modules/focus_import/product_cost.py) and [dashboard](../../apps/console/src/app/ProductDashboard.tsx) | The scheduled scenario route dispatches product-v1 to a separate synthetic parser. Reconcile daily Decimal costs and remaining usage rates with [integer micro-unit totals](../../apps/console/src/app/product-analysis.ts). The [monthly outlook](../../modules/focus_import/product_outlook.py) adds a September holdout and October forecast to each resource with signed modeled alternatives. The original seven-day wire fields remain for compatibility. [Product inference](../../modules/focus_import/product_inference.py) shares a 12-second maximum across optional calls, reserving two seconds of the remaining scenario deadline for return. The [gateway](../../apps/api/server/focus_schedule.go) supplies that deadline after queueing. Late model results cannot update the report. The optional product-v1 ranking field carries deterministic question intent separately from nullable model focus. Legacy responses use the submitted prompt when both are absent. [Diagnostics](../../modules/focus_import/product_diagnostics.py) add two signed quantity effects per stream and an optional constrained Qwen check. [Product analysis](../../apps/console/src/app/ProductBrief.tsx) reconciles the remainder to the monthly change after filtering and compares offer risks. The [comparison](../../apps/console/src/app/CommitmentView.tsx) keeps excluded resources at baseline. See [calculation limits](README.md#product-cost-analysis). |
| [Collection access](../../modules/focus_import/collection.py) | Query actors denied schema access during journal readiness receive a permission rejection, including after restore. A denial cannot establish an empty checkpoint. |
| [Cost assistant](../../modules/focus_import/cost_assistant.py), [schedule entry](../../tools/focus_schedule.py) | Follow the [cost assistant architecture](../features/HYB-563/verification.md#cost-assistant-architecture). The [route inventory](../../apps/api/server/stepup.go) classifies both scenario uploads as read-only like queries. [Workspace holds](../../apps/api/server/trusthold.go) still block them. Inspect pinned supplier partitions, exact daily comparisons, forecast refusal and optional loopback Qwen topic and diagnostic selection. The server rechecks the snapshot after inference and returns no generated prose. The [S04 assistant](../../apps/console/src/app/CostAssistant.tsx) separates Qwen suggestions from calculated amounts. Compare monthly totals and affiliate rows, then compare RI and Savings Plans as alternatives. Bars are visual only. See the [extended verification](../features/HYB-563/verification.md#extended-verification-and-s04-design). |
| [Charge profiles](../../modules/focus_import/charge_profiles.json), [normalized lines](../../modules/focus_import/charge_model.py), [query](../../modules/focus_import/charge_query.py) | Follow an authorized scheduled account through a verified archive, cost basis, usage meter and source revision. [Scheduled query](../features/HYB-538/focus-query-design.md#implementation-boundary-for-the-scheduled-path) covers the API boundary. [Query totals](../../modules/focus_import/query_totals.py) serve scheduled and imported rows. [Assigned costs and internal file results](../../apps/api/server/focus_query.go) use the [same console contract](../../apps/console/src/shared/focus-query.ts). |
| [Demo allocations](../../apps/api/server/demo_portfolio_allocation.go), [pricing preview](../../apps/api/server/demo_portfolio_pricing.go), [settlement](../../apps/api/server/demo_portfolio_billing.go) | Trace synthetic customer meters, shared costs and contract markup through to a frozen bill. |
| [focusconn](../../modules/focusconn/), [focusread](../../modules/focusread/) | Trace connection schedules and local or S3 export reads. |
| [focus_import](../../modules/focus_import/), [focus_local](../../modules/focus_local/) | Inspect Python collection and import logic and its local database and HTTP service. |
| [sourcefile](../../modules/sourcefile/), [sourceenvelope](../../modules/sourceenvelope/), [intake](../../modules/intake/) | Check file parsing, source envelopes, extraction and intake manifests. |
| [normalize](../../modules/normalize/), [normalizeinputs](../../modules/normalizeinputs/), [inputreview](../../modules/inputreview/) | Find source mapping, normalized inputs and comparison controls. |
| [vmhistory](../../modules/vmhistory/), [vcentersim](../../modules/vcentersim/), [sourcesim](../../modules/sourcesim/) | Review VM attribution and aggregation alongside simulator fixtures and faults. |
| [hawkeye](../../modules/hawkeye/), [tokenmeter](../../modules/tokenmeter/), [energyuse](../../modules/energyuse/) | Locate integration reads and the energy-use ledger. |
| [costpool](../../modules/costpool/), [poolinputs](../../modules/poolinputs/), [sharedpool](../../modules/sharedpool/), [shareuse](../../modules/shareuse/), [allocation](../../modules/allocation/) | Trace cost basis and weights, pool approval, use booking and residual allocation. |
| [commitment](../../modules/commitment/), [marketplace](../../modules/marketplace/) | Inspect allocation of commitment benefits and marketplace agreements, fees and payouts. |

The [primary reader](../../modules/focusread/console.go) publishes one signed current and historical receipt. The [paired worker](../../modules/focus_import/primary_console.py) validates the active export and current raw inventory before ingestion. [Private settlement](../../apps/api/cmd/hb-aws-connect/settlement.go) resolves assignments against the workspace catalog, checks the snapshot and stores exact amounts and service records in the local journal.

## Billing and delivery

The [MSP scheduler](../../apps/api/server/demo_recurring.go) reads locked USD allocations, persists partial issues with the ledger and preserves them during manual completion. The [dispatcher](../../apps/api/server/demo_recurring_dispatch.go) maps each customer to its Odoo partner and polls separately from ledger writes. It budgets local receipt recovery, status checks and new submissions independently. Status-only jobs cannot submit an invoice.

The [manual handoff](../../apps/api/server/demo_manual_odoo.go) binds a separate two-person approval to the original monthly invoices and configured partner mapping. Scheduled records are excluded. The ledger keeps the original issuer, invoice number, date and amount. The local reference connects the Odoo move to the billing month and allocation account. A correction blocks further manual dispatch for that account. Check any request already in flight in Odoo before resolving a correction.

[Operations](../../apps/console/src/app/MSPOperations.tsx) reuses the portfolio projections. [Receipt comparison](../../apps/console/src/app/RecurringInvoices.tsx) matches the selected invoice index against approved manual and scheduled results by month, allocation account, contract, invoice number and integer USD cents. A different ledger version invalidates the displayed comparison. Schedule reviewers receive no customer index, ledger version or receipt rows.

The [persistent Odoo demo](../../apps/api/server/demo_odoo.go) limits scheduling to one synthetic contract and month. It uses the shared dispatch queue. After an attempted submission, recovery checks the original receipt without granting permission to issue again.

[Invoice automation in Connections](install-and-build.md#manage-the-schedule-in-connections) binds an approved original to a monthly schedule and an optional ERP Connect mapping. Two authorized operators confirm the policy independently. When the authority service is unavailable, the settings read returns HTTP 503 with `authority_unavailable`. The ERP mapping check has a 12-second timeout and creates no accounting entry. Delivery can create only a draft. Posting remains a separate approval in Odoo.


| Source | What to inspect |
| --- | --- |
| [invoicetax](../../modules/invoicetax/) | Split synthetic minor-unit quotes with one supplied rate and half-up rounding per line or price basis. A missing total means the whole document is unresolved. Exempt and zero-rated amounts have explicit zero tax on resolved documents. |
| [Rating inputs](../../modules/rating/types.go), [supplier reconciliation](../../apps/api/server/invoicetax_supplier.go), [tax calculation](../../modules/invoicetax/) | The sample server binds each rated line to a contract term at its tax point. Supplier tax can affect the verified cost basis only. The customer calculation receives the rated quote and customer treatment. |
| [Invoice discounts](../../modules/invoicetax/discount.go), [sample adapter](../../apps/api/server/invoicetax.go) | Allocate disjoint discounts by original quote in one jurisdiction and currency. Use the largest remainders with line ID ties. Preserve original amounts, allocated discounts and adjusted quotes. Reject stacked rating discounts and mixed price bases within an offer. |
| [Tax approval](../../apps/api/server/invoicetaxfreeze.go), [tax journal](../../apps/api/server/invoicetaxfreezejournal.go), [appendjournal](../../modules/appendjournal/) | Review the frozen quote, adjustment and tax evidence for an approved sample charge. The journal recovers prior decisions. Reads require current access, matching evidence and a sufficient gross limit. Unresolved amounts remain blocked. |
| [Invoice tax](../../modules/invoicetax/), [approved splits](../../apps/api/server/invoicetaxissue.go), [net detail](../../modules/issuance/netdetail.go) | Trace a synthetic self invoice from the original quote to the approved net and tax. The draft total includes tax. The detail digest covers only net rows and their identifying evidence. Internal chargeback bypasses sales tax. |
| [System issuance](../../modules/issuance/issue.go), [portal release](../../apps/api/server/portal_issued.go), [country checks](../../apps/api/server/country_issue_test.go) | Issue an approved draft against its exact digest. A retry by the same job returns the same document. Reserved numbers require the existing manual path. A separate publication permit binds the customer session to a stored snapshot. CSV needs its own permission. The local integration covers KRW, USD, AED and SAR. The [scheduler](../../apps/api/server/invoice_scheduler.go) uses the [shared server clock utilities](../../apps/api/server/clock.go) for its one-second polling interval. It rechecks the active session, permissions, approval and tax evidence before one-shot issuance. The [isolated sample host](install-and-build.md#scheduled-invoices) supports US, KR, AE and SA self issuance. A scheduled issue neither closes the cycle nor releases a document to customers. |
| [ERP Connect](../../apps/api/internal/erpconnect/connect.go), [Odoo guard](../../integrations/odoo/hb_connect/invoice.py) | Use [unattended issuance](install-and-build.md#unattended-monthly-issuance) for scheduled draft delivery. Choose an installed provider, verify a company mapping, submit a draft and read back its status. A separate finance user approves and posts in Odoo. The [runbook](install-and-build.md#erp-connect) describes aggregate and per-line delivery, tax-inclusive pricing and credentials. |
| [Monthly plans](../../apps/api/server/invoice_monthly.go) | Derive the local issue date from the billing period, recheck the plan and reserve the contract period once across workers. [Authorization and recovery](install-and-build.md#monthly-scheduling) remain explicit. |
| [ERP tax validation](../../apps/api/server/invoicetaxerp.go), [ledger binding](../../modules/erpledger/taxbinding.go) | Trace original and adjusted quotes, approved service and monthly fee splits, and retry identity. Approval belongs to the server. The ledger checks the ordered submission and verifies net plus tax against gross. |
| [ERP sale journal](../../apps/api/server/invoicetaxsale.go), [receipt reconciliation](../../apps/api/server/invoicetaxresult.go), [issuance source](../../apps/api/server/financialissuancesource.go) | Follow an approved synthetic ERP submission through external receipt, application and final approval. The journal retains conflicts and prevents a second sale. Issuance uses the verified ERP number, net and tax. |
| [Tax corrections](../../apps/api/server/correctionstax.go) | Validate remaining net and tax for each component, bind replacements and reject ERP credits without trusted evidence. |
| [reconcile](../../modules/reconcile/), [corrections](../../modules/corrections/) | Investigate billing differences and links to corrected final records. |
| [approvals](../../modules/approvals/), [closing](../../modules/closing/) | Inspect decision checks, calendar stages and close items. |
| [claims](../../modules/claims/), [balances](../../modules/balances/), [adjustments](../../modules/adjustments/) | Trace holds and applications, balance lots and reversals, then adjustment drafts and releases. |
| [issuance](../../modules/issuance/), [receivables](../../modules/receivables/) | Find document admission, invoice rendering, terms, allocations and outstanding status. |
| [cases](../../modules/cases/), [incidents](../../modules/incidents/) | Follow case findings and incident plans. |
| [recognition](../../modules/recognition/), [erpadapters](../../modules/erpadapters/), [erpledger](../../modules/erpledger/) | Locate recognition batches, ERP document preparation, polling and observed results. |
| [exports](../../modules/exports/), [publication](../../modules/publication/), [delivery](../../modules/delivery/) | Find text and spreadsheet artifacts, publication versions and delivery attempts. |

## Evidence and platform services

| Source | What to inspect |
| --- | --- |
| [evidence](../../modules/evidence/), [evidencestore](../../modules/evidencestore/), [evidencelink](../../modules/evidencelink/) | Find artifact bundles and holds, storage backends and link verification. |
| [decisionledger](../../modules/decisionledger/), [appendjournal](../../modules/appendjournal/) | Inspect recorded decision bundles and append-only journal operations. |
| [commands](../../modules/commands/), [events](../../modules/events/), [jobs](../../modules/jobs/) | Locate command execution and refusal reasons, event inboxes and job retention. |
| [overview](../../modules/overview/), [assistant](../../modules/assistant/) | Find overview queries and assistant call records. The admin assistant page is pending. |
| [trust](../../modules/trust/), [trustchange](../../modules/trustchange/), [egress](../../modules/egress/), [protected](../../modules/protected/) | Review destination trust, change requests, addresses and protected channels. |
| [plugins](../../modules/plugins/), [webhooks](../../modules/webhooks/) | Find signed plugin manifests, subscriptions and webhook deliveries. |
| [installer](../../modules/installer/), [licensemode](../../modules/licensemode/), [thirdparty](../../modules/thirdparty/) | Inspect installation diagnostics, licensing checkpoints and third-party release records. |
| [migration](../../modules/migration/), [recovery](../../modules/recovery/), [retention](../../modules/retention/) | Find migration batches, recovery operations and retention runs. |
| [perfgate](../../modules/perfgate/), [releasetrace](../../modules/releasetrace/), [support](../../modules/support/) | Inspect performance runs, release results and support bundles. |
| [sandbox](../../modules/sandbox/), [simulation](../../modules/simulation/) | Find sandbox operations and simulation runs. |

Source snapshot [1be2e7a6](https://github.com/myblueton-sw/hybrid_billing/tree/1be2e7a6f51c8a25784eeb04063d5858545fd959) · [HYB-539](https://linear.app/myblueton/issue/HYB-539). Runtime behavior remains UNVERIFIED.
