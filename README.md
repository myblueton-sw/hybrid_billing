# Hybrid Billing

**Hybrid Billing is a self-hosted billing platform for managed service providers and enterprise finance teams.** It helps you allocate shared costs, apply contract rates, review discounts and extra fees, and explain each customer's bill before you approve it.

[Run the demo](docs/wiki/install-and-build.md) · [Review a customer bill](#review-a-customer-bill) · [Preview a price adjustment](#preview-a-price-adjustment) · [Explore the product wiki](docs/wiki/README.md)

## Review a customer bill

**Why is Demo Fintech being charged USD 32,508.83 for January?** In **Billing → Bill runs**, select **2027-01 → Demo Fintech → Explain this charge**. The contract applies a 12% markup to the eligible cost of one Microsoft Azure account. If your demo starts in a different month, use the month shown in **Bill runs**.

| Cost basis | Contract markup | Customer charge | Gross margin |
| ---: | ---: | ---: | ---: |
| USD 29,025.74 | 12% | **USD 32,508.83** | USD 3,483.09 (10.71%) |

The markup is a percentage of cost. The margin is the share of the customer charge left after subtracting cost. The calculation keeps the source precision of USD 29,025.739767 and rounds the charge to cents. This bill is awaiting approval.

![January charge explanation showing the Azure cost, 12% contract markup, rounding and approval status](docs/wiki/images/charge-detail.png)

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

The current project-authored original material is offered under the [PolyForm Noncommercial License 1.0.0](LICENSE), with the applicability described in [LICENSING.md](LICENSING.md). It is source-available, not an OSI open-source license. Commercial-purpose use outside the license's permitted purposes requires a separate agreement; contact [myblueton@gmail.com](mailto:myblueton@gmail.com).

The owner reports sole development and no external distribution or downloads; this has not been independently audited. Any rights already obtained for earlier MIT copies remain unaffected, with the [historical license and notice](LICENSES/MIT-legacy.txt) preserved for that scope. They do not offer the current revision under MIT. Third-party rights and external-contributor commercial permissions remain separate. See the [owner's transition decision](docs/licensing/source-available-adoption.md), [current policy](docs/licensing/product-policy.md) and [third-party notices](THIRD_PARTY_NOTICES.md).
