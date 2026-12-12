---
type: Review Report
title: HYB-491 competitor comparison of Hybrid Billing with external billing products
description: Desk comparison of Hybrid Billing, as built today and as planned, with MSP cloud resale, FinOps and usage billing products across deployment, sources, pricing, bill run and approval, invoicing, portal, corrections, tenancy, localisation and pricing model, with differentiation, parity, gaps and evidence limits.
status: stable
tags: [HYB-491, competitors, market, review]
---


Research date: 2026-12-11. Read-only desk research using public vendor documentation and press, fetched or found by web search. No product was used hands-on. **Vendor states** means the cited page says it. **Inference** means my reading. **Unknown** means I found no public statement. That is not evidence the feature is missing. It builds on the HYB-490 UI-pattern research (the HYB-490 external pattern research, cited as [R]) and does not repeat it.

Hybrid Billing status comes from the repository at main 900ecffc: `README.md`, `docs/planning/*`, `docs/reviews/HYB-490-console-review/report.md` [HB490] and the `modules/` tree.
- **Built today** means visible in the rendered console with the HYB-489 synthetic demo data, or proven by a recorded local validation run.
- **Code only** means a Go domain module with tests exists (for example `modules/issuance`, `erpadapters`, `fx`, `corrections`, `tokenmeter`), but HYB-490 found the screen not connected.

## 1. Comparison matrix

Legend: ✓ documented · partial · ✗ documented absent or not offered · unknown · n/a. Numbers in brackets refer to the sources in section 6.

### 1a. Market, deployment, data and pricing

| Product | Target customer | Deployment / residency | FOCUS and clouds | On-prem / VMware | AI / LLM usage | Markup / rebilling model |
|---|---|---|---|---|---|---|
| **Hybrid Billing, built today** | MSP + enterprise/group (stated) | partial: self-hosted by design. A local Docker stack only. No production installer or auth integration [HB-README] | partial: FOCUS 1.0 sample and 1.2/1.3 registry ingest. AWS, Azure and GCP sample or synthetic data. No live provider certified [HB-README] | partial: synthetic VMware rows. The VM history screen says no source [HB490] | ✗ on screen. No AI source type in onboarding [HB490]. `tokenmeter` exists as code only | partial: charge candidates and "markup" lines exist. The rule is hidden and pricing setup returns 403 [HB490] |
| **Hybrid Billing, planned** | same | ✓ customer-operated, OS-independent | ✓ AWS, Azure, GCP, OCI, Alibaba [HB-req] | ✓ VMware, DC | ✓ HawkEye/TokenMeter [HB-req] | ✓ ordered pricing chain PC-01 [HB-saas] |
| AWS Billing Conductor | AWS resellers, chargeback | SaaS (AWS) | AWS only. Pro forma CUR; no FOCUS export documented [2] | ✗ | ✗ | ✓ pricing plans and rules, custom line items [1][3] |
| Microsoft Partner Center + Cost Mgmt for partners | CSP partners | SaaS | Azure only. FOCUS export exists in Cost Mgmt [8] | ✗ | ✗ | partial: one markup rule per billing profile, documented for Azure China [7]; global rule unknown |
| Google Cloud Channel Services | GCP resellers/distributors | SaaS | GCP only. BigQuery rebilling export [11] | ✗ | ✗ | ✓ repricing configs: base, markup, per-SKU, entitlement level [9][10] |
| Flexera One (incl. CloudCheckr, since 2025) | MSPs + enterprises | SaaS | ✓ AWS, Azure CSP, GCP [12][13] | unknown | unknown | ✓ discount sharing/obfuscation; CloudCheckr custom rates and charges [12][15] |
| Vantage (MSP invoicing) | MSPs + enterprises | SaaS | ✓ many providers. FOCUS-mapped custom providers [18] | unknown | ✓ OpenAI, Anthropic connectors [18] | ✓ billing rules (markup, discount, credits) [17][R] |
| Korean MSP tools (Bespin OpsNow, Megazone HyperBilling) | MSP customers | SaaS, bundled with resale | AWS, Azure, GCP consolidated invoice (Bespin) [19]. HyperBilling is AWS-centred [21] | unknown | unknown | partial: resale billing and local-currency invoice [19][21]. Rules not public |
| IBM Cloudability | Enterprises, MSPs | SaaS | ✓ multi-cloud. FOCUS custom-data ingest [22] | partial: via FOCUS custom data [22] | unknown | showback/chargeback via Business Mapping [22] |
| Finout | Enterprises | SaaS | ✓ multi-cloud + SaaS (MegaBill) [23] | unknown | ✓ OpenAI, Anthropic [23] | chargeback via virtual tags; not invoicing [23] |
| Kubecost / OpenCost | Platform teams | ✓ self-hosted in-cluster, air-gapped option [25][26] | partial: OpenCost aligns to FOCUS [26] | ✓ custom on-prem node prices [26] | ✗ | ✗ showback only |
| Zuora | Subscription enterprises | SaaS. US/EU regions, EU isolated [27] | ✗ (not a cost tool) | ✗ | usage rating (generic) | ✓ catalog pricing; no cost-plus markup |
| Stripe Billing + Metronome | SaaS/AI vendors | SaaS | ✗ | ✗ | ✓ token metering (Metronome) [29] | ✓ usage/tiers; no cost-plus markup |
| m3ter (Salesforce since 2026) | B2B SaaS | SaaS [30] | ✗ | ✗ | ✓ usage/token models [30] | ✓ usage pricing |
| Lago | SaaS/AI vendors | ✓ self-hosted AGPLv3 or cloud [31] | ✗ | ✗ | ✓ usage metering | ✓ usage pricing |
| Kill Bill | Engineering teams | ✓ self-hosted, Apache 2.0 [32] | ✗ | ✗ | partial: in-arrears usage [32] | ✓ catalog pricing |

### 1b. Bill run, invoicing, portal and corrections

| Product | Bill run, review, approval | Invoice, tax, ERP | Customer portal / white-label | Corrections, credits, disputes |
|---|---|---|---|---|
| **HB built today** | partial: an approval queue holds 4 real pending items among 29 sample items. The runs tab is not connected [HB490] | ✗ on screen (empty). `issuance` and `erpadapters` exist as code only | ✗ not connected [HB490] | ✗ not connected [HB490] |
| **HB planned** | ✓ close, four-eyes on money | ✓ ERP handoff. Tax policy is unresolved [HB-req] | ✓ | ✓ corrections, credits, inquiries |
| AWS Billing Conductor | ✗ no bill run or approval [R] | ✗ no invoice issuing; pro forma data only [R] | ✗ | credit custom line items [2] |
| Microsoft partner | billed/unbilled split; invoice by the 8th [5] | Microsoft invoices the partner. Partner's customer invoicing is out of scope | partial: customers see marked-up costs [7] | unknown |
| Google Channel | ✗ | export only [11] | ✗ | credits hidden per basis [9] |
| Flexera / CloudCheckr | partial: scheduled or API invoice runs [15] | ✓ PDF/CSV invoices [15]. ERP unknown | ✓ white-label app and invoices [12][15] | unknown |
| Vantage | ✓ Awaiting Approval → Approved & Sent. Calendar months only. Manual trigger [17] | ✓ PDF; tax via billing profile; CSV to GL. No direct ERP [17] | partial: customers view approved invoices. MSP logo only [17] | partial: regenerate before approval; no credit notes documented [17] |
| Korean MSP tools | unknown | ✓ local-currency invoice (Megazone) [21] | partial: OpsNow white-label reported [20] | unknown |
| Cloudability / Finout / Kubecost | ✗ (showback) | ✗ | ✗ | ✗ |
| Zuora | ✓ bill run, draft → post; optional auto-post. Manual check, not a configured approval [27] | ✓ invoicing, tax, ZATCA e-invoicing [27] | ✓ | ✓ credit memos |
| Stripe + Metronome | partial: draft → finalized. Metronome grace window [28][29] | ✓ Stripe Tax, NetSuite connector [28] | ✓ customer portal [28] | ✓ credit notes adjust tax [28]. Metronome void/regenerate [29] |
| m3ter | ✓ Pending → Approved → Locked [30] | partial: pushes bills to NetSuite for invoicing [30] | unknown | recalculation reopens to Pending [30] |
| Lago | ✓ grace-period draft review [31] | ✓ invoicing; tax/ERP integrations are Premium [31] | Premium [31] | ✓ credit notes |
| Kill Bill | ✗ invoices generated on change [32] | partial: tax through plugins [32] | Kaui admin UI [32] | ✓ credit adjustments (CBA) [32] |

### 1c. Tenancy, localisation, audit and commercial model

| Product | Multi-entity / tenant / RBAC | Arabic RTL · Korean · multi-currency | Audit / compliance | Product pricing |
|---|---|---|---|---|
| **HB built today** | partial: tenant-scoped query authorization validated locally (HB-32/33/34). Product auth not integrated | ✓ EN, KO and AR (RTL) console UI. partial: FX screens. ✗ invoice documents | partial: designed, not certified | not decided |
| **HB planned** | ✓ installation/workspace/tenant, RBAC | ✓ | ✓ audit trail | unknown |
| AWS Billing Conductor | billing groups in one org [1] | AWS console locales; currency unknown | AWS compliance | $8.25 → $5.25 per account per month [4] |
| Microsoft partner | billing profile and customer scopes [6] | Azure portal locales | Microsoft compliance | included with CSP |
| Flexera | advanced MSP user management [12] | unknown | unknown | quote |
| Vantage | MSP → managed accounts [17] | currency management [17]. AR/KO unknown | unknown | quote |
| Zuora | ✓ multi-entity, bill runs per entity [27] | ✓ Arabic locales in templates + ZATCA [27]. RTL layout unknown | regional DCs [27] | quote |
| Stripe | Connect accounts | ✓ Korean invoices. ✗ Arabic not in invoice language list [28] | SOC/PCI | % of billing volume (public) |
| m3ter | unknown | unknown | unknown | quote |
| Lago | multi-entity, RBAC and audit trails are Premium [31] | ✗ AR/KO not in document locales [31] | Premium audit [31] | OSS free; Premium quote |
| Kill Bill | ✓ tenants [32] | multi-currency catalog [32]. AR/KO unknown | unknown | free OSS |
| Chargebee (reference) | n/a | ✗ AR/KO not in billing locales [33] | n/a | n/a |

## 2. Per-group summary

**MSP cloud resale.**
- The hyperscaler tools each cover one cloud.
  - AWS Billing Conductor and Google Channel Services price only and produce pro forma data or exports; neither issues invoices.
  - Microsoft invoices the partner, not the partner's customers.
- Inference: an MSP still needs a multi-cloud invoicing layer on top.
- The multi-cloud layer is filled by SaaS vendors:
  - Flexera, which absorbed CloudCheckr with Spot in March 2025 [14];
  - CloudHealth, now Broadcom, with a fixed price-book order [16];
  - Vantage, the most explicit about approval [17].
- All of them are SaaS. None documents self-hosting, on-prem or VMware billing.
- Korean MSPs (Bespin, Megazone) bundle billing with their own resale. Feature detail is not public.

**FinOps and showback.** Cloudability, Finout, Ternary and Kion allocate and charge back cost but do not run a bill run or issue invoices. Finout and Vantage already ingest OpenAI and Anthropic usage directly [18][23]. Kubecost and OpenCost are the only self-hosted cost tools in the sample, and they cover Kubernetes only [25][26].

**Billing engines.**
- They have mature invoice lifecycles: draft, approve or post, lock, then credit or void.
- They have tax and ERP connectors and customer portals.
- None ingests provider cost data or computes cost-plus markup. Inference: they bill a vendor's own catalog, not resold cloud cost.
- Lago and Kill Bill can be self-hosted. Lago puts multi-entity, RBAC, audit, portal and tax/ERP integrations behind Premium [31].
- Consolidation is under way: Stripe completed its Metronome acquisition [29] and Salesforce acquired m3ter [30].

## 3. Where Hybrid Billing differs, matches or lags

**Differentiated in plan, unrealised today**. Within this sample, no product documents the following:
- **Self-hosted, multi-cloud cost to invoice for MSPs.** FOCUS ingest, plus markup, approval and ERP handoff, under customer control. Self-hosted competitors are billing engines without cost ingest (Lago, Kill Bill) or Kubernetes cost tools without billing (Kubecost). Caveat: CloudBlue Commerce once documented a Linux self-install [38], and Kion keeps data in the customer's own cloud [39]. Neither was verified as a full equivalent.
- **Arabic RTL and Korean as first-class operator UI.** No competitor documents an Arabic operator UI. Zuora has Arabic invoice locales [27]. Stripe has Korean invoices but no Arabic [28].
- **One model for provider cost, selling price and internal allocation across cloud, on-prem and AI.** The parts exist separately: ABC margin, Cloudability allocation, Finout AI cost. No single product in the sample documents all three.
- **Four-eyes control on money.** Competitors document approve/lock (m3ter, Vantage). None documents maker-checker separation. This is weak evidence: absence in docs is not absence in product.

**Parity once built.** Cost, charge and margin views (ABC). Approval before send (Vantage, m3ter). Corrections by credit or void (Stripe, Lago). Multi-entity (Zuora). Showback allocation (Cloudability, Finout).

**Lags today.** Every money-out capability. Live provider connectors. Customer portal and white-label. Tax and e-invoicing. Named ERP connectors. A production installer. AI usage sources. Today Hybrid Billing is behind even AWS Billing Conductor on visible pricing and margin [HB490].

## 4. Most important competitive gaps for MSP and enterprise buyers

1. **No working loop from bill run to invoice, lock and correction.** Vantage, Zuora, m3ter, Stripe and Lago all ship one. In Hybrid Billing the runs, invoices, credits and closing screens are not connected [HB490].
2. **No live reseller connectors with provider-specific semantics:**
   - Microsoft billed versus unbilled data [5];
   - Google's rebilling basis and hidden reseller margin [9];
   - AWS pro forma data that excludes credits [2].
   Without these, Hybrid Billing cannot replace the MSP's current tooling.
3. **Pricing is not visible or editable.** Competitors put repricing on the customer page (Google) or in pricing plans (ABC). Hybrid Billing returns 403 on pricing setup and hides the applied rule [HB490].
4. **No customer portal or white-label.** Flexera, CloudCheckr and Vantage give the MSP's end customers branded access. Hybrid Billing's portal is not connected.
5. **No tax or e-invoicing for target regions.** Zuora supports ZATCA with Arabic PDFs [27]. Hybrid Billing's tax policy is unresolved, and Korean electronic tax invoices were not researched.
6. **No certified ERP or accounting connector.** m3ter, Orb and Stripe document NetSuite connectors [28][30][34]. Hybrid Billing's ERP adapters are code only.
7. **The self-hosted claim has no installer, upgrade path or IdP integration yet [HB-README].** Meanwhile Lago and Kill Bill install with Docker today.
8. **No AI/LLM or Kubernetes source on screen.** Vantage and Finout connect OpenAI and Anthropic. Kubecost allocates inside clusters.

## 5. Evidence gaps

- **Korean tools:** OpsNow and HyperBilling markup rules, approval steps, ERP links and electronic tax invoice support are not public. Korean-language pages yielded little, and SK/KT/NHN MSP portals were not found. The OpsNow white-label claim [20] comes from a search snippet.
- **Middle East:** no documented cloud-MSP billing product with an Arabic UI was found. CloudBlue (multi-tier, white-label) was not verified for Arabic or current self-hosting [38].
- **Microsoft global markup rules:** only the Azure China document was found [7].
- **Flexera:** invoice approval, ERP links, on-prem and AI sources are unknown. CloudHealth's current partner documentation is behind Broadcom's support portal.
- **Pricing:** most vendors quote on request. Only AWS Billing Conductor and Stripe publish prices.
- **RTL rendering:** no competitor documents whether invoice or UI layout mirrors for Arabic.
- **Sources:** several cells rest on vendor marketing or third-party listings, notably Kill Bill tenancy, Pax8 [37] and Ternary [24]. Hands-on trials would be needed for certainty.
- **Hybrid Billing:** "built" is judged from the HYB-490 administrator-only, read-only capture. Write paths after approval were never exercised.

## 6. Sources

- [HB-README] `README.md`; [HB-req] `docs/planning/recent-owner-requirements.md`; [HB-saas] `docs/planning/saas-subscription-billing.md`; [HB490] `docs/reviews/HYB-490-console-review/report.md`; [R] HYB-490 external references.
1. https://docs.aws.amazon.com/billingconductor/latest/userguide/what-is-billingconductor.html
2. https://docs.aws.amazon.com/billingconductor/latest/userguide/understanding-proforma.html
3. https://aws.amazon.com/about-aws/whats-new/2025/12/enhanced-custom-line-item-controls-aws-billing-conductor
4. https://aws.amazon.com/aws-cost-management/aws-billing-conductor/pricing/ ; https://aws.amazon.com/blogs/aws-cloud-financial-management/ad-everything-you-need-to-know-about-aws-billing-conductors-new-pricing-model
5. https://learn.microsoft.com/en-us/partner-center/billing/read-your-bill
6. https://learn.microsoft.com/azure/cost-management-billing/costs/get-started-partners
7. https://learn.microsoft.com/azure/cost-management-billing/manage/markup-china
8. https://learn.microsoft.com/en-us/azure/cost-management-billing/dataset-schema/cost-usage-details-focus
9. https://docs.cloud.google.com/channel/docs/rebilling/rebilling-overview
10. https://docs.cloud.google.com/channel/docs/rebilling/manage-repricing-configurations
11. https://docs.cloud.google.com/channel/docs/rebilling/export-data-to-bigquery
12. https://docs.flexera.com/flexeraone/EN/WhatsNew/FeatureList/PartnerFeatures.htm ; https://flexera.com/about-us/partners/flexera-for-msps
13. https://docs.flexera.com/flexera/EN/Administration/ManageAzureCSPPartner.htm
14. https://www.flexera.com/about-us/press-center/flexera-completes-acquisition-of-netapps-spot-finops-portfolio
15. https://cloudcheckr.com/managed-service-provider/cloud-billing-tools-for-msps ; https://cloudcheckr.com/cloud-billing/cloud-billing-management-msps-resellers
16. https://knowledge.broadcom.com/external/article/282954/partner-generated-billing-pgb-order-of-o.html
17. https://docs.vantage.sh/msp_invoicing
18. https://vantage.sh/integrations ; https://www.vantage.sh/blog/vantage-launches-focus-vantage-sh
19. https://bgus.freshservice.com/support/solutions/articles/20000009709
20. https://www.opsnow.com/en/post/news-0002 (snippet, unverified)
21. https://megazone.com/us/product/hyper-billing ; https://www.megazone.com/us/?p=51822
22. https://www.ibm.com/products/cloudability/business-mapping ; https://community.ibm.com/community/user/question/finops-open-cost-and-usage-specification-focus ; https://newsroom.ibm.com/2024-10-30-Apptio-Expands-TBM-Portfolio-to-Redefine-How-Organizations-Manage-and-Optimize-Technology-Investments
23. https://www.finout.io/glossary-definition/megabill ; https://www.finout.io/megabill/ai-virtual-tag
24. https://docs.ternary.app/docs/ternary-msp-platform ; https://www.applytosupply.digitalmarketplace.service.gov.uk/g-cloud/services/599630309304213
25. https://www.ibm.com/products/kubecost ; https://newsroom.ibm.com/blog-ibm-acquires-kubecost-to-broaden-hybrid-cloud-cost-management-capabilities
26. https://opencost.io/docs/configuration ; https://opencost.io/blog/focus
27. https://docs.zuora.com/en/zuora-billing/bill-your-customer/collect-payments/billing-and-payments-workflow ; https://docs.zuora.com/en/zuora-platform/user-management/multi-entity ; https://docs.zuora.com/en/basics/environments/zuora-data-centers ; https://docs.zuora.com/zuora-billing/bill-your-customer/billing-document-templates-configuration/configure-html-templates-for-billing-documents/additional-resources-on-html-templates/supported-languages-in-html-templates ; https://knowledgecenter.zuora.com/Zuora_Billing/Bill_your_customers/E-Invoicing/Manage_country-specific_configurations_for_Saudi_Arabia
28. https://docs.stripe.com/billing/invoices/workflow ; https://docs.stripe.com/invoicing/customize ; https://docs.stripe.com/tax/invoicing/refunds ; https://docs.stripe.com/connectors/netsuite/credit-notes-credit-memos ; https://support.stripe.com/questions/language-recognition-for-invoices-with-stripe-billing
29. https://stripe.com/newsroom/news/stripe-completes-metronome-acquisition ; https://docs.metronome.com/invoice-customers/how-invoicing-works/ ; https://docs.metronome.com/invoice-customers/issue-credit-memos
30. https://docs.m3ter.com/guides/billing-and-usage-data/running-viewing-and-managing-bills/approving-and-locking-bills-managing-bill-lifecycle ; https://www.m3ter.com/docs/guides/m3ter-integrations/netsuite ; https://www.salesforce.com/news/stories/salesforce-signs-definitive-agreement-to-acquire-m3ter/
31. https://getlago.com/docs/pricing ; https://docs.getlago.com/guide/invoicing/invoicing-settings/grace-period ; https://docs.getlago.com/api-reference/resources/locales ; https://docs.getlago.com/guide/self-hosted/overview
32. https://github.com/killbill/killbill ; https://docs.killbill.io/latest/userguide_subscription.html
33. https://www.chargebee.com/docs/billing/2.0/customers/supported-locales
34. https://docs.withorb.com/integrations-and-exports/netsuite-overview
37. https://devx.pax8.com/docs/understanding-usage-products
38. https://docs.cloudblue.com/cbc/21.0/Operations-Provider-Guide/Product-Overview.htm
39. https://kion.io/platform/finops/
