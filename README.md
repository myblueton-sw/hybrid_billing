# Hybrid Billing

Hybrid Billing helps teams answer two questions about the services they run. **What did we pay, and who should bear the cost?** It brings provider usage, customer contracts and monthly billing reviews into a self-hosted application.

[Run the local demo](docs/wiki/install-and-build.md) · [Explore the screens](#follow-a-charge-through-the-demo) · [Browse the source wiki](docs/wiki/README.md)

![Home showing the January bill run, customer charges, supplier costs, margin and pending decisions](docs/wiki/images/home.png)

## Who uses it?

| Team | Decision |
| --- | --- |
| Managed service provider | Which contract rate applies to each customer, and how much margin remains? |
| Enterprise finance or FinOps | Which teams used a shared service, and how should its cost be divided? |
| Group finance | Which costs belong to each company, and which amounts still need review before close? |

A **supplier cost** is what the provider charges. An **internal allocation** assigns part of that cost to a team or company. Teams can show their share for visibility (showback) or use an approved allocation for an internal charge (chargeback). A **customer charge** uses the customer's contract and pricing rules. Keeping these amounts separate lets a reviewer explain the difference.

## Follow a charge through the demo

These are browser captures from a local run with synthetic data. The sample covers four months, four providers, nine accounts and four customers. You can explore it without a provider account.

### 1. Find the source cost

Open **Costs → Cost explorer** to compare AWS, Microsoft Azure, Google Cloud and on-premises VMware vSphere. Select a month and provider, then open the collected rows to see what contributed to the total. This view covers all four months. Home shows one bill run.

![Cost explorer with 3,169 source rows, a four-month trend and a breakdown by provider](docs/wiki/images/cost-explorer.png)

### 2. Review one customer's bill

Open **Billing → Bill runs** and select **Demo Fintech**. In the January example, the calculation used **USD 29,025.74** in costs and produced a **USD 32,508.83** charge. The difference is **USD 3,483.09**. Choose **Explain this charge** to inspect the calculation. The charge is still awaiting approval.

![Demo Fintech selected in a four-customer bill run with the contract, margin, approval and closing steps](docs/wiki/images/bill-run.png)

### 3. Check what remains before close

Return to **Home → Actions needed** to see pending approvals and reconciliation work. A reviewer can check the supporting records before a charge moves forward. Approval, invoice issuance, delivery and settlement are tracked separately.

## Run it locally

Follow the [installation and build guide](docs/wiki/install-and-build.md) to build the Go API and React console, load the sample and sign in. The local demo uses synthetic data. Keep it on loopback and use a disposable data directory.

Hybrid Billing is under development. Production installation, identity integration and recovery still require validation. The [menu reference](docs/wiki/menus.md) identifies screens that are available, conditional or pending.

- [Source modules](docs/wiki/modules.md) maps the application to its implementation.
- [Local FOCUS workflow](docs/ops/installation/local-focus-path.md) covers the separate storage and ingestion environment for FinOps Open Cost and Usage Specification (FOCUS) data.
- [Contributing](CONTRIBUTING.md) explains how to submit changes.

## License and commercial inquiries

The current project-authored original material is offered under the [PolyForm Noncommercial License 1.0.0](LICENSE), with the applicability described in [LICENSING.md](LICENSING.md). It is source-available, not an OSI open-source license. Commercial-purpose use outside the license's permitted purposes requires a separate agreement; contact [myblueton@gmail.com](mailto:myblueton@gmail.com).

The owner reports sole development and no external distribution or downloads; this has not been independently audited. Any rights already obtained for earlier MIT copies remain unaffected, with the [historical license and notice](LICENSES/MIT-legacy.txt) preserved for that scope. They do not offer the current revision under MIT. Third-party rights and external-contributor commercial permissions remain separate. See the [owner's transition decision](docs/licensing/source-available-adoption.md), [current policy](docs/licensing/product-policy.md) and [third-party notices](THIRD_PARTY_NOTICES.md).
