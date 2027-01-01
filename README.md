# Hybrid Billing

**Hybrid Billing is a self-hosted billing platform for managed service providers and enterprise finance teams.** It helps you allocate shared costs, apply contract rates, review discounts and extra fees, and explain each customer's bill before you approve it.

[Run the demo](docs/wiki/install-and-build.md) · [MSP billing](#how-msp-billing-works) · [FOCUS providers](#focus-provider-coverage) · [Review a customer bill](#review-a-customer-bill) · [Preview a price adjustment](#preview-a-price-adjustment) · [Explore the product wiki](docs/wiki/README.md)

## Review a customer bill

**Why is Demo Fintech being charged USD 32,508.83 for January?** In **Billing → Bill runs**, select **2027-01 → Demo Fintech → Explain this charge**. The contract applies a 12% markup to the eligible cost of one Microsoft Azure account. If your demo starts in a different month, use the month shown in **Bill runs**.

| Cost basis | Contract markup | Customer charge | Gross margin |
| ---: | ---: | ---: | ---: |
| USD 29,025.74 | 12% | **USD 32,508.83** | USD 3,483.09 (10.71%) |

The markup is a percentage of cost. The margin is the share of the customer charge left after subtracting cost. The calculation keeps the source precision of USD 29,025.739767 and rounds the charge to cents. This bill is awaiting approval.

![January charge explanation showing the Azure cost, 12% contract markup, rounding and approval status](docs/wiki/images/charge-detail.png)

## How MSP billing works

A managed service provider (MSP) can pay one supplier bill for many customers. One customer can also use several providers under different contracts. Hybrid Billing connects **who incurred the cost**, **which contract sets the price** and **which invoice contains the charge**.

| Billing task | What the operator checks |
| --- | --- |
| Map accounts to customers | Match each provider account and business service to a customer and contract. Review unmapped costs before closing the month. |
| Allocate costs | Split shared costs by an agreed rule and reconcile the shares with the source total. Showback explains each share. Chargeback assigns approved amounts to the responsible business units. |
| Price the service | Apply the contract rate, markup, discounts and additional fees. Compare the customer charge with supplier cost to see the margin. |
| Close and invoice | Review exceptions and approve the monthly run. A contract can have several account-level invoices in the same month. Trace a correction from the original invoice to its replacement and check which version the customer can see. |

**MSP development demo.** The four-month portfolio uses its own synthetic dataset. In February 2026, Fern Hills Retail used Grafana Cloud through account `C0016-grafana`. Contract `C0016-02` adds a 12% markup. The customer sees the selling price. The operator can also see what the service cost and how much margin it earned.

| Supplier cost | Contract markup | Customer charge | Gross margin | Invoice |
| ---: | ---: | ---: | ---: | --- |
| USD 269.92 | 12% | **USD 302.31** | USD 32.39 | `DEMO-160092` |

The demo has 1,000 customers, 2,000 contracts and 6,000 billable accounts per month. Filtering by customer, provider, account or service narrows the results on screen. Monthly close still covers the entire billing period.

## FOCUS provider coverage

The [FinOps Open Cost and Usage Specification (FOCUS)](https://focus.finops.org/) gives cloud, AI, data platform and SaaS providers a common way to describe costs and usage. Hybrid Billing uses these records to trace a charge back to its provider, billing account, service and period.

The [FOCUS data generator directory](https://focus.finops.org/get-started/) lists the versions and availability below. Select a provider to open its documentation. The last column describes the data source for each Hybrid Billing profile. Access depends on the provider, account permissions and export configuration.

**Demo coverage.** The four-month portfolio uses synthetic data for 21 providers. It includes 19 providers in billable cost and reports CoreWeave usage and Databricks estimates separately. AWS has also been tested with a live account. Live validation of the other providers is pending.

| Provider | Directory version | Availability | Data source |
| --- | --- | --- | --- |
| [AWS](https://docs.aws.amazon.com/cur/latest/userguide/table-dictionary-focus-1-2-aws-columns.html) | 1.2 | Generally Available | AWS Data Exports in Amazon S3 |
| [Microsoft Azure](https://learn.microsoft.com/en-us/azure/cost-management-billing/dataset-schema/cost-usage-details-focus) | 1.2 | Public Preview | Cost Management export in Azure Blob Storage |
| [Google Cloud](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/focus-export) | 1.2 | Public Preview | Cloud Billing export in BigQuery |
| [Oracle Cloud (OCI)](https://docs.oracle.com/en-us/iaas/Content/Billing/Concepts/costusagereportsoverview.htm) | 1.3 | Private Preview | FOCUS reports in Object Storage |
| [Alibaba Cloud](https://www.alibabacloud.com/help/en/user-center/user-guide/export-alibaba-cloud-standard-billing-focus) | 1.0 | Public Preview | Billing export in OSS |
| [Huawei Cloud](https://support.huaweicloud.com/intl/en-us/usermanual-cost/costcenter_000002_03_07.html) | 1.0 | Generally Available | Cost Center export in OBS |
| [IBM Cloud](https://cloud.ibm.com/docs/account?topic=account-export-usage-focus) | 1.2 | Generally Available | Enterprise usage report API |
| [Magalu Cloud](https://docs.magalu.cloud/docs/finops/bss/billing-info/consumption-api) | 1.0 | Generally Available | Daily usage API for the billing account |
| [Nebius](https://docs.nebius.com/signup-billing/usage/focus-fields) | 1.2 | Generally Available | Contract export in Object Storage |
| [OVHcloud](https://docs.ovhcloud.com/en/guides/manage-and-operate/cost-center/export-billing-data-to-bucket) | 1.3 | Generally Available | Billing export to an S3-compatible bucket |
| [STACKIT](https://docs.stackit.cloud/platform/cost-and-billing/focus/) | 1.2 | Generally Available | Scheduled Object Storage export |
| [Tencent Cloud](https://intl.cloud.tencent.com/document/product/555/67495) | 1.0 | Generally Available | Billing export in COS |
| [Cloudflare](https://developers.cloudflare.com/api/billing/usage/methods/query/) | 1.0 | Generally Available | Account usage API v2 |
| [Grafana Cloud](https://grafana.com/docs/grafana-cloud/platform/cost-management-and-billing/focus/focus-api-usage/) | 1.2 | Generally Available | Hourly usage CSV via API |
| [Vercel](https://vercel.com/docs/rest-api/billing/list-focus-billing-charges) | 1.3 | Generally Available | Team or organization charges via API |
| [MongoDB Atlas](https://www.mongodb.com/docs/atlas/billing/focus-report/) | 1.3 | Generally Available | Invoice report API and CSV download |
| [Redis Cloud](https://redis.io/docs/latest/operate/rc/api/examples/generate-cost-report/) | 1.2 | Generally Available | Asynchronous cost report API |
| [Snowflake](https://docs.snowflake.com/en/sql-reference/billing/focus_cost_usage_v1_3) | 1.3 | Public Preview | Billing view queried with SQL |
| [Pinecone](https://docs.pinecone.io/admin/billing/download-usage-report) | 1.4 | Generally Available | Organization usage report via the Admin API |
| [CoreWeave](https://docs.coreweave.com/billing/focus-export-api) | 1.0 | Public Preview | Hourly usage via the billing export API |
| [Databricks](https://github.com/databricks-solutions/cloud-infra-costs/blob/main/focus/focus_query_1_4.sql) | 1.3 | Public Preview | SQL transformation of system tables |

The directory version describes the provider offering. The Cloudflare API profile uses a 1.3-aligned schema, and the Databricks demo uses a 1.4 transformation. Check the delivered fields before treating a report as a source of invoice amounts.

## From shared costs to invoices

| Billing decision | Where to look | What to check |
| --- | --- | --- |
| Who owns the cost? | **Costs → Cost explorer** | Identify the provider, account, period and usage behind a charge. |
| How should we split a shared service? | **Costs → Allocation** | Review the allocation basis, each recipient's share and any remainder against the original pool. |
| Which rate applies? | **Bill runs → Explain this charge** | Check which contract rule applied. The demo includes both cost pass-through and customer-specific markups. |
| What changed the amount? | **Pricing rules → Calculation steps** | Inspect the base price, discount and additional fee in the order they apply. |
| Can we issue the invoice? | **Billing → Bill runs** | Review evidence, blockers and approvals. Track invoice issue, delivery and settlement separately. |

For example, a group might split a USD 10,000 shared platform bill between two subsidiaries based on measured usage. A 60/40 split assigns USD 6,000 and USD 4,000. **Showback** reports those shares. **Chargeback** uses the approved shares for internal billing. For an external customer, the contract determines the selling price.

This allocation example is illustrative. The local demo uses costs assigned directly to customer accounts. Shared pools must first be created through the API.

## Preview a price adjustment

In **Pricing → Pricing rules**, select the first sample month (**2026-10** here) and the **AWS Support (Business)** row with one month of usage and a billed cost of USD 152.88. Name the review **Monthly support**. Enter a selling price of **USD 200** per **1** month, a **10%** discount and a **USD 15** fee. Choose **Preview candidate**.

The discount brings the price to USD 180. The fee brings it to **USD 195** before currency conversion and tax. This preview leaves the January bill unchanged.

![Pricing preview with a USD 200 base price, 10% discount, USD 15 additional fee and USD 195 result](docs/wiki/images/pricing-preview.png)

## Review the monthly bill run

Compare each customer's charge and margin, then open the contract or the supporting calculation for any amount that needs review. Use **Billing → Approvals** to inspect pending decisions.

![January bill run with four customers, the selected contract, margin, approval and closing steps](docs/wiki/images/bill-run.png)

### Monitor billing on Home

**Home** shows charges, supplier costs and margin for the selected month. **Actions needed** lists pending reviews and reconciliation work.

![Home showing January billing totals, margin, approvals and upcoming deadlines](docs/wiki/images/home.png)

### Trace charges to source costs

The browser screenshots use synthetic data from October 2026 through January 2027. **Cost explorer** covers 3,169 rows across nine accounts and four providers. The January bill run covers four customers. Only costs linked to the selected charge enter its calculation.

![Cost explorer showing AWS, Microsoft Azure, Google Cloud and on-premises VMware vSphere over four months](docs/wiki/images/cost-explorer.png)

## Run it locally

Follow the [installation and build guide](docs/wiki/install-and-build.md) to build the Go API and React console, load the sample and sign in. The local demo uses synthetic data. Keep it on loopback and use a disposable data directory.

Hybrid Billing is under development. Production installation, identity integration and recovery still require validation. The [menu reference](docs/wiki/menus.md) identifies screens that are available, conditional or pending.

- [Source modules](docs/wiki/modules.md) maps the application to its implementation.
- [Local FOCUS workflow](docs/ops/installation/local-focus-path.md) covers the separate storage and ingestion environment for FinOps Open Cost and Usage Specification (FOCUS) data.
- [Contributing](CONTRIBUTING.md) explains how to submit changes.

## License and commercial inquiries

The current project-authored original material is offered under the [PolyForm Noncommercial License 1.0.0](LICENSE), with the applicability described in [LICENSING.md](LICENSING.md). It is source-available, not an OSI open-source license.

**For-profit companies must contact [myblueton@gmail.com](mailto:myblueton@gmail.com) and sign a separate agreement before using Hybrid Billing for commercial purposes, even if they use it only for internal operations** such as tracking cloud costs or allocating costs across departments. An inquiry alone does not grant permission.

**Exception for corporate sponsors and contributors.** Corporate sponsors of Hybrid Billing and project contributors may use [project-owned material](LICENSING.md#internal-business-use) for their own internal operations without contacting the owner or signing a separate agreement. This exception does not cover resale or services provided to customers.

The owner reports sole development and no external distribution or downloads; this has not been independently audited. Any rights already obtained for earlier MIT copies remain unaffected, with the [historical license and notice](LICENSES/MIT-legacy.txt) preserved for that scope. They do not offer the current revision under MIT. Third-party rights and external-contributor commercial permissions remain separate. See the [owner's transition decision](docs/licensing/source-available-adoption.md), [current policy](docs/licensing/product-policy.md) and [third-party notices](THIRD_PARTY_NOTICES.md).
