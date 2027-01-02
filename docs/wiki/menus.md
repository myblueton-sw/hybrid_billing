---
type: Reference
title: Console menu and action reference
description: Screen names, routes, related work, profile differences and unavailable actions.
status: draft
ticket: HYB-576
updated: 2027-01-02
---

# Console menu and action reference

[Wiki home](README.md) · [Domain code](modules.md)

Search by the Korean label, English label, screen ID or hash route. Each ID opens its module's route manifest. A specification link appears only where the snapshot includes the file.

The tables use [service navigation](../../apps/console/src/app/service-ia.ts) and [screen purposes](../../apps/console/src/planning/purposes.ts) for the MSP profile. The purpose describes the intended task. A **pending** entry opens an interim panel for administrators. Its arrow points to related work available from that panel. Other entries can depend on the session, service mode and data. See [dispatch rules](../../apps/console/src/app/ScreenBody.tsx) and [interim destinations](../../apps/console/src/app/interim-panels.ts).

[Navigation](../../apps/console/src/app/ServiceNavigation.tsx) filters entries by the allowed set. A related screen normally opens under its parent. If the parent is hidden, an allowed child may appear directly. Blank sections disappear. Home and Reports link directly.

Long administrator pages have a **Back to top** button after the content. It returns keyboard focus to the main area and keeps the current URL and filters. Under **Help**, choose **Contribution and support** for the project repository.

## Create account

On the service sign-in page, select **Create account** below the sign-in controls. Use the same site that issued the file or invitation.

- For the first administrator of a private installation, select the current activation.txt from the private data directory. The browser reads it locally and submits the one-time token for validation. Enter the login email, contact email and password. After creation, follow **Sign in** to reach connection selection. Provider access still requires separate approval.
- For an existing workspace, paste the full invitation link from the administrator. Check the assigned login before setting its password. Password reset links belong in the original recovery flow.
- A demo account only opens the sample workspace. A private activation file belongs on its own installation. Keep activation files and invitation links private.

## Profile differences

The [session profile](../../apps/console/src/service/api.ts) determines the labels. The Customers section becomes Departments in single-enterprise mode and Group companies in group mode. The following entries also change their names.

| ID | MSP | Single enterprise | Group |
| --- | --- | --- | --- |
| B08 | 청구 실행 / Bill runs | 내부 비용 정산 / Internal cost runs | 청구 실행 / Bill runs |
| I01 | 청구서 / Invoices | 내부 부담 명세서 / Internal cost statements | 청구서·내부 명세서 / Invoices and internal statements |
| O04 | 고객 / Customers | 부서 / Departments | 계열사 / Group companies |

On O04, select a customer in MSP mode, a department in enterprise mode or a group company in group mode to [review inquiries by month](../../apps/console/src/modules/organizations/pages/customer-hub/List.tsx).

## Personal monthly settlement

Private administrators can open **Personal costs → Monthly settlement** at `#/billing-runs`. Select a connection, month and currency. **Cost mapping** opens the same selection in Costs by service. Register the service, organization and cost center, choose the rule scope and check its impact. Return to Monthly settlement to verify amounts including discounts.

The current UTC month is a preview. Unresolved assignments prevent saving. For a past month, review the selected connection and total, confirm the allocations and save an internal statement. The saved time is in UTC. The Arabic caption separates the calendar date from the 24-hour time. A changed calculation can be compared with the last saved version. This action does not close a period or issue an invoice. The scheduled input route `#/billing-runs?schedule=1` remains a source view. See the [private panel](../../apps/console/src/app/showback/Settlement.tsx).

## Compare costs in the demo portfolio

On **Home**, select multiple providers, billing accounts or business services. MSP users can also select multiple customers. The [filters](../../apps/console/src/app/PortfolioFilters.tsx) update immediately. A row can match any selection in one field and must match every field in use. For example, selecting AWS and Google Cloud plus two customers limits the results to those providers for those customers.

On **Home** or **Cost analysis**, use **Group by** when several fields have multiple selections. The [chart](../../apps/console/src/app/PortfolioColumns.tsx) assigns colors to the first five selections and combines additional selections under **Other**. Choose a legend entry to highlight its monthly costs. Choose it again to clear the highlight. The totals above the bars stay unchanged. The forecast bar shows a single estimate for the filtered scope.

**Cost explorer** and **Cost allocation** in MSP show the cost within the selection. **Monthly settlement** distinguishes the entire month's status from the filtered results. **Invoices** shows charges after pricing and corrections, so its total can differ from supplier cost. Reset the filters to restore the full accessible scope.

### Compare Showback and Chargeback

Search for **Showback** to find the cost breakdown or **Chargeback** to find internal statements in Enterprise and Group. The menu names describe the task.

1. In the primary training workspace choose **Enterprise** or **Group** and January 2026. Open **Costs by team** or **Costs by affiliate** for the assigned cost. Select multiple teams, divisions or affiliates, then narrow by provider, account and service. The scope line names up to five members and counts any others.
2. As the demo administrator, open **Saved groups**, name this selection and save it. Reopen it in another month to compare the same units. Removing the group deletes the saved filters. Neither operation changes access, ownership or monthly approval.
3. Open **Internal cost statements** from the cost breakdown. Unless a dated policy applies, Enterprise assigns 100% and Group assigns 15% of each account as the internal share. The remaining cost is shown separately. Each account rounds to cents. Adding the share to the supplier cost would double count it.
4. To review a complete historical month, choose **View full month** and **Request monthly approval** as the full demo administrator. Use a separate invoice reviewer session, open **Internal cost statements and corrections** at `#/home?review=split&lang=en`, expand **Review units and providers** and check the recipients and account amounts before selecting **Approve full month**. This approves all units and providers for that month. Return to the administrator view and refresh. A confirmed internal statement has a CB number. A filtered view only explains the portion of the approved month in scope.

February remains open for previews. Internal approval creates no customer invoice or ERP entry. MSP customer billing follows its own settlement process. Personal statements are read-only. See the [worked examples and remaining integration gaps](../features/HYB-538/assessment.md#showback-and-chargeback-across-the-service).

### Trace account costs and changes

1. In the Enterprise or Group demo, select a team or affiliate in the cost breakdown or **Internal cost statements**. Check the month, selected unit and approval state. The assigned cost includes both the internal share and the remainder. The original budget bears the remainder in this demo. If both budgets are the same, the detail combines their responsibility.
2. Select an account to see its source budget, recipient, applicable rate, calculation and final responsibility. Expand the usage evidence to inspect the service, SKU, resource, quantity, unit, tags and collection reference where available. From Cost Explorer choose **Trace allocation and responsibility** to return to that account. Your access determines which prior assignments you can see.
3. Read the prior amount and signed change under each balance in the internal statement. Compare **Cost drivers** with cost analysis for the same selection. Incoming and outgoing accounts contribute their current and negative prior amounts respectively. Transfers within the selection have no net allocation effect. A departing account can have a zero current cost even when the provider still records usage.
4. For continuing accounts the estimated usage effect multiplies the quantity difference by the prior average billed cost per unit on matching service, SKU, unit and resource. Price, mix and unmatched items remain in other changes. The statement omits unavailable usage effects and zero movement counts. Expand **Calculation** to inspect the method. The first month has no prior comparison. Rate changes affect the internal share separately.

In **Cost explorer**, select an organization and a source account to see the matching allocations. A split account can have multiple allocation IDs. Open **Allocation and account details** to check an ID. In **Product allocation**, select a consumer to open that source and organization for the applicable month. In the MSP workspace, compare the customer’s allocated cost and charges in **Cost allocation** with **Monthly settlement**. Open a line for its calculation. A cost comparison uses prior cost only. No prior invoice amount is inferred.

### Set up a dated internal allocation

1. As the full administrator of the primary demo tenant, open the directory for **Enterprise** or **Group**. Choose **Manage teams** or **Manage affiliates**, add a name and select the parent division where applicable. Only custom entries are editable.
2. In **Service groups**, select the billing accounts that belong together. Search by provider, service or account ID. A saved filter only changes what you see. A service group changes ownership when a policy uses it.
3. In **Cost allocation policies**, choose the target, an optional group, a whole percentage from 1 to 100 and both months, inclusive. A group rule moves the full cost to the target. The percentage sets the share of that cost borne internally. A target default covers its other accounts. Rules at the same level cannot overlap for the same account or target.
4. Open the recipient in the cost breakdown. Compare its assigned cost with the total across matching units. Check each account, policy and period in the breakdown. Switch to **Internal cost statements** to check the share and approval status. A restricted user sees only authorized source accounts, even if another account moves to that team.
5. Edit or remove unused entries from their management tab. Remove references first. Submitted and approved months cannot be changed by editing recipients, rates or group membership. Use February 2026 to preview new rules without approval.

### Share a product across affiliate organizations

1. In **Group**, open **Organization tree** from the affiliate directory. Select an affiliate and add a parent organization. Add its children with effective months within the parent term. For a transfer, end the current entry and create a successor under its new parent.
2. In **Cost allocation policies**, open **Products and services**. Create each product and the shared service independently. Choose one usage unit for the service. A referenced service keeps its unit. Renaming the record updates the label on linked rules unless an approved or submitted month prevents it.
3. For metered allocation, open **Monthly usage** and register a service, product and organization. Choose **FOCUS · Automatic** to select a billing account with the same exact usage unit as the service. Narrow the match by subaccount, tag key and value, or resource. Check the monthly counts and quantities before saving. All selected conditions must match. The same source row cannot feed two automatic readings. The scheduler supplies verified whole units for the primary training tenant. For manual entry, leave unknown quantities blank and enter zero for confirmed non-use.
4. Open **Product allocation**. Select a source allocation, the receiving affiliate, the business service and its owner. Check the source budget separately. A source can have only one product or service group rule for a month.
5. Choose the product for each consuming organization within the receiving affiliate. Use up to 16 distinct recipients. **Monthly usage** divides each reading by the total for the selected recipients in that month. Missing readings and months with zero total block the rule. Editing a reading recalculates open allocations. **Fixed percentages** uses positive whole weights totaling 100%. Set the recovery rate separately. For example, with 1,000 USD of source cost, a 60% weight assigns 600 USD. An 80% recovery rate assigns 480 USD of that amount to the internal statement. The remaining 120 USD stays with the source.
6. Choose a preview month and review the amounts before saving. Open a recipient in **Costs by affiliate**, then **Internal cost statements**. Each row shows the amount assigned directly to that recipient. Selecting a parent includes descendants once, even when a child is also selected. Expand the allocation to inspect the original account, rule ID, service owner, consumer, estimated usage and calculation.

For an automatic split, expand the account in the internal statement. **Usage source** identifies the reading used to calculate the ratio, including the matching row count, selector and collection receipt. The shared cost can come from a different account. Its estimated usage is an output of allocation. For example, 164 of 10,660 measured hours assign 49.27 USD of a shared 3,202.77 USD to one organization. At 80% recovery the organization bears 39.42 USD and the source retains 9.85 USD.

## 홈 / Home

| Screen | Menu label | Route | Parent or audience | Task and availability |
| --- | --- | --- | --- | --- |
| [U01](../../apps/console/src/modules/operations/screens.json) · [spec](../../docs/ui/screens/U01/spec.md) | 홈 / Home | `#/home` | Direct entry | See this month's money per currency and what needs action, and open the screen where the work is done. |
| [U04](../../apps/console/src/modules/operations/screens.json) | 처리 필요 항목 전체 / All actions needed | `#/billing-findings` | U01 | **Page pending** → B09 `pending`. Review unusual billing results found by checks and record how each was resolved. |

## 청구 / Billing

| Screen | Menu label | Route | Parent or audience | Task and availability |
| --- | --- | --- | --- | --- |
| [B08](../../apps/console/src/modules/calculation/screens.json) · [spec](../../docs/ui/screens/B08/spec.md) | 청구 실행 / Bill runs | `#/billing-runs` | Direct entry | Review each month's charges, approvals and close readiness for every customer, then close the month with a second person's approval. |
| [S06](../../apps/console/src/modules/sources/screens.json) · [spec](../../docs/ui/screens/S06/spec.md) | 대사 / Reconciliation | `#/reconciliation` | B08 | Compare source inputs, resolve differences and publish inputs for calculation. |
| [U02](../../apps/console/src/modules/operations/screens.json) · [spec](../../docs/ui/screens/U02/spec.md) | 마감 관리 / Closing | `#/closing` | B08 | See each month's closing steps, due dates and progress per customer, read-only, with links to the month in Bill runs. |
| [B09](../../apps/console/src/modules/issuance/screens.json) · [spec](../../docs/ui/screens/B09/spec.md) | 승인함 / Approvals | `#/approvals` | Direct entry | **Recognition pending** → B09 `pending`. **Delegation pending** → B09 `history`. Review requests that need approval and record your decision. |
| [I01](../../apps/console/src/modules/issuance/screens.json) · [spec](../../docs/ui/screens/I01/spec.md) | 청구서 / Invoices | `#/invoices` | Direct entry | Look up invoices by month and customer. |
| [B10](../../apps/console/src/modules/calculation/screens.json) · [spec](../../docs/ui/screens/B10/spec.md) | 청구 반영 추적 / Billing coverage trace | `#/claims` | I01 | Trace how each charge was applied, partly applied or reversed, with its references. |
| [B11](../../apps/console/src/modules/history/screens.json) · [spec](../../docs/ui/screens/B11/spec.md) | 크레딧·문의 / Credits and inquiries | `#/credits-cases` | Direct entry | **Page pending** → O03 `payment-terms`. Check customer balances, reserved credits and credit cases. Recording adjustments needs the credit service, which is not connected. |
| [I02](../../apps/console/src/modules/delivery/screens.json) | 인계·전달 / Handoff and delivery | `#/submissions` | Direct entry | **Page pending** → B09 `pending`. Send billing results to the ERP and confirm what the ERP accepted. |
| [I03](../../apps/console/src/modules/delivery/screens.json) · [spec](../../docs/ui/screens/I03/spec.md) | 파일 인계 / File handoff | `#/handoffs` | I02 | Hand over billing files to downstream systems and check the outcome of each handoff. |
| [I04](../../apps/console/src/modules/delivery/screens.json) · [spec](../../docs/ui/screens/I04/spec.md) | 전달 패키지 / Delivery packages | `#/exports` | I02 | **Page pending** → O03 `documents`. Decide what customers may see and prepare the packages delivered to them. |

## 고객 / Customers

Order for `single_enterprise` is O04 → O01 → O03.

Order for `group` is O01 → O04 → O03.

| Screen | Menu label | Route | Parent or audience | Task and availability |
| --- | --- | --- | --- | --- |
| [O04](../../apps/console/src/modules/organizations/screens.json) · [spec](../../docs/ui/screens/O04/spec.md) | 고객 / Customers | `#/customers` | Direct entry | See each customer's accounts, contract, pricing, monthly charges and approvals in one place. Each change opens on its own screen. |
| [O03](../../apps/console/src/modules/organizations/screens.json) | 계약 / Contracts | `#/contracts` | Direct entry | Set up the contract parties, schedules, products and documents that decide how each customer is billed. The billing profile selects the synthetic self-issuance region and time zone. USD uses US and UTC, KRW uses KR and Asia/Seoul, AED uses AE and Asia/Dubai, and SAR uses SA and Asia/Riyadh. Language changes preserve those settings. [Scheduling](install-and-build.md#scheduled-invoices) uses the API. |
| [O01](../../apps/console/src/modules/organizations/screens.json) | 조직 구조 / Organization structure | `#/organizations` | Direct entry | Browse the organization tree, its accounts and groups, and how they changed over time. |
| [O02](../../apps/console/src/modules/organizations/screens.json) | 조직 변경 / Organization changes | `#/organization-changes` | O01 | Plan a change to organizations or relationships, check its impact and send it for approval. |

## 요금 / Pricing

| Screen | Menu label | Route | Parent or audience | Task and availability |
| --- | --- | --- | --- | --- |
| [B04](../../apps/console/src/modules/pricing/screens.json) | 요금 규칙 / Pricing rules | `#/rates` | Direct entry | Set the sales prices applied to usage and costs. |
| [B05](../../apps/console/src/modules/pricing/screens.json) · [spec](../../docs/ui/screens/B05/spec.md) | 환율·반올림 / Exchange rates and rounding | `#/exchange-rates` | Direct entry | Set the exchange rates and rounding rules used in calculation. |

## 비용 / Costs

Order for `single_enterprise` is B03 → S04 → B01 → B06 → B07.

| Screen | Menu label | Route | Parent or audience | Task and availability |
| --- | --- | --- | --- | --- |
| [S04](../../apps/console/src/modules/sources/screens.json) | 비용 탐색기 / Cost explorer | `#/source-data` | Direct entry | Explore collected source costs by month, provider and account, and inspect the rows and runs behind them. In the scheduled view (`#/source-data?schedule=1`), administrators can choose Analyze below a verified supplier service table for cost changes, a seven-day scenario and savings checks. Qwen can suggest a next check supported by the cost data. Local Qwen can analyze categorical signals from verified costs. For AWS EC2, compare assumed quotes on one SKU. In **Product cost analysis**, [download and upload the six-provider example](README.md#product-cost-analysis) to compare October costs, matched commitment offers, signed savings and the September backtest. Expand a product to inspect scope and excluded resources. Use **AWS EC2 · RI and Savings Plans calculator** for the single-SKU template. Estimates and usage-only deliveries are excluded. |
| [B01](../../apps/console/src/modules/pricing/screens.json) · [spec](../../docs/ui/screens/B01/spec.md) | 인프라 원가 구성 / Infrastructure cost composition | `#/cost-pools` | Direct entry | See how infrastructure costs are composed before they are allocated. |
| [B02](../../apps/console/src/modules/sources/screens.json) | 계측·자산 이력 / Metering and asset history | `#/meters` | B01 | Review VM collection, assets, daily usage records, attribution and usage statements. |
| [B03](../../apps/console/src/modules/pricing/screens.json) · [spec](../../docs/ui/screens/B03/spec.md) | 비용 배분 / Cost allocation | `#/allocations` | Direct entry | Define how shared costs are split across organizations and contracts. |
| [B06](../../apps/console/src/modules/pricing/screens.json) | 약정 / Commitments | `#/commitments` | Direct entry | Track commitment purchases and how their benefits are applied. |
| [B07](../../apps/console/src/modules/pricing/screens.json) | 마켓플레이스 / Marketplace | `#/marketplace` | Direct entry | Review marketplace transactions and how they enter billing. |

## 데이터 수집 / Data collection

In the signed-in service administrator console, open **Costs → Manage connections**. When both destinations are available, **Add connection** opens S02 from the list. Search the 21 services by name or collection method. Select the provider. If one account is approved, check its masked identifier. If there are several, choose one explicitly. Check the UTC boundary dates and interval, then select **Connect and start collection** for a staged source or **Resume collection** for a paused one. The dates omit the exact boundary times. **Queued** means the worker has work pending. Look for the verified delivery before using costs. **Manage collection** opens receipt details and controls. A changed or missing account requires a fresh choice. Use **Set up AWS export** only for an AWS export. **Practice with demo data** is a separate sample action. An entry in the directory does not establish permission, availability or billing eligibility.

If an AWS or OCI account asks you to check its profile and credentials, have the installation administrator verify the named profile under the collector’s operating system account. Confirm the approved account and region before retrying. If automatic checks have stopped, open the account details to see the cause.

The installation administrator can search **Scheduled accounts** by service, masked account or status. **Manage** opens the exact account. The list distinguishes the last verified delivery from the next planned check. AWS export setups appear separately and have their own identifiers. A missing worker, failed access check or unapproved account requires administrator attention. Expand **Administrator checklist** and choose the purpose and copy it to share privately. Copying neither sends a request nor creates an approval. Verify workspace, source, dates and potential charges before authorizing. Approval can start collection. Keep credentials outside the console.

In the operations demo, the scheduled sample and practice catalog have separate histories. The demo catalog only simulates collection. Expand a service name for fields, file size and demo cost. Choose **Set up** to work on that service. Storage settings are below the catalog.

Choose **Continue setup** for an unfinished row. The wizard reloads the setup and shows read-only details for masked access. **View details** opens the account and delivery information, including timestamps and versions. The list keeps holds and refusals visible. Use **Received inputs** for file history or **Automatic collection** for the schedule when available.

Open **More** for **Registered sources**, support, security, diagnostics, **Monthly settlement** and **Invoice automation**. Scroll the row on a narrow screen. Direct registration links open the evidence alone. Switching between the list, registration and settlement retains the settlement selection in this screen. Leaving the screen can discard unsaved inputs. Invoice tools appear according to their own availability checks. Private account setup, portfolio views and local inspection keep separate navigation. See [the journey design](../features/HYB-574/design.md).

Administrators can open **Automatic collection** at `#/onboarding?schedule=1`. Choose a service and billing account to check the last successful delivery, retry or pause that account. The cost and monthly billing links on the same row retain the connection. For server-managed credentials, the operator can [configure file rotation](../features/HYB-538/focus-onboarding.md#rotating-credentials) without entering secrets in the console. A connection waiting for its first file has no verified cost yet. In the scheduled cost explorer, choose the provider, billing account, UTC collection window and billing month with currency. The end date is exclusive. The monthly input view retains these selections and excludes estimates, usage-only reports and unassigned periods. The UTC dates can differ from the provider’s billing calendar. Check the [provider rules and examples](../features/HYB-538/provider-contracts.md) before comparing month totals. Verified supplier costs remain provisional until close. The demo worker fills four months from November 2025 through February 2026 for two accounts per provider. The 50,002-row stress test stops collection for the selected account and leaves monthly costs unchanged. Resume collection to continue. See [provider permissions and scheduled collection](../features/HYB-538/focus-onboarding.md#scheduled-collection) for the installation steps and exclusions.

| Screen | Menu label | Route | Parent or audience | Task and availability |
| --- | --- | --- | --- | --- |
| [S01](../../apps/console/src/modules/onboarding/screens.json) | 연결 관리 / Manage connections | `#/connections` | Direct entry | In **Registered connections**, the UTC start is inclusive and the end is exclusive. Open registrations show the currently readable months. Select the connection ID for details. Page controls appear above 25 results. Choose **Help → Administrator guide → Connections** and expand **Odoo 19 setup** for roles, installation, commands, approval and copyable examples. [Read the runbook](install-and-build.md#erp-connect). Source connections and permissions remain separate. |
| [S02](../../apps/console/src/modules/onboarding/screens.json) · [spec](../../docs/ui/screens/S02/spec.md) | 연결 추가 / Add connection | `#/onboarding` | S01 | Set up a new cloud billing source step by step and hand it over for activation. |
| [S03](../../apps/console/src/modules/sources/screens.json) · [spec](../../docs/ui/screens/S03/spec.md) | 수집 내역 / Received inputs | `#/imports` | Direct entry | Check received source files, quarantined files and whether each period is complete. |
| [S05](../../apps/console/src/modules/sources/screens.json) | 증빙 / Evidence | `#/evidence` | S03 | Find the original source files and preserved evidence behind collected data. |

## 리포트 / Reports

| Screen | Menu label | Route | Parent or audience | Task and availability |
| --- | --- | --- | --- | --- |
| [R01](../../apps/console/src/modules/analytics/screens.json) | 리포트 / Reports | `#/reports` | Direct entry | See cost, charge, margin and the FX difference by month, customer and provider, with final and provisional figures kept apart. |
| [R02](../../apps/console/src/modules/history/screens.json) | 이력·감사 / History and audit | `#/history` | R01 | Find who changed which billing records, when, and with what result. |

## 관리 설정 / Administration

The demo MSP operator can open **All operations tools** for the same customer, contract, allocation, shared cost, monthly settlement and invoice views. The operations shortcut retains the month, customer, provider, billing account and business service. **Open separate exercise** switches to the independent training records. **MSP ledger** returns to the portfolio data.

In **Reconciliation** (`#/reconciliation?practice=1&portfolio=msp&view=erp`), choose the month. Check direct and shared costs against assigned cost, or margin plus cost against calculated charges. **Cross-check** compares charges with issued amounts. **Odoo entries** includes manual invoices in the issued total. An absent or unmatched receipt needs investigation. Posting requires a matching Odoo confirmation. Selecting a different month never issues a document.

On a configured Mirae demo, **MSP invoices → Invoice schedules and Odoo** and **Manage connections → More → Invoice automation → Invoice schedules and Odoo** share the same schedule. Search for an individual contract or choose all contracts. Review exceptions before requesting approval. The second administrator can review the pending rule in **Approval inbox → Invoice schedule approvals**. General approvals have a separate count. The first can filter Odoo results by customer, contract, invoice, entry or status.

In **Manual invoices**, review the count and total for the whole month, regardless of the invoice list filters. Select **Request transfer** beside the intended month. A second administrator reviews **Approval inbox → Odoo transfer approval**. Once finance posts each draft, match its reference in **Odoo results** or **Reconciliation → Odoo entries**. The latter retains the detailed search, status and available page during a refresh of the same selection. **Clear filters** resets the detail controls only.

On the enabled local demo, use **Costs → Manage connections → More → Invoice automation** to compare the issued invoice number and posted Odoo entry number. The finance reviewer posts the draft in Odoo.

For service administrators, **Manage connections → More → Invoice automation → Manage settings** opens [monthly issuance and Odoo settings](install-and-build.md#manage-the-schedule-in-connections). Select the contract and dates, check the connection and request approval. Another authorized operator reviews the same settings. Use **Help → Administrator guide → Connections** for Odoo setup.


| Screen | Menu label | Route | Parent or audience | Task and availability |
| --- | --- | --- | --- | --- |
| [M01](../../apps/console/src/modules/identity/screens.json) | 사용자·접근 / Users and access | `#/users` | Direct entry | Create users, manage invitations and revoke access. |
| [M02](../../apps/console/src/modules/identity/screens.json) · [spec](../../docs/ui/screens/M02/spec.md) | 로그인 방식 / Sign-in methods | `#/authentication` | M01 | Configure identity providers and the sign-in rules users must meet. |
| [M03](../../apps/console/src/modules/identity/screens.json) | 역할·권한 부여 / Roles and grants | `#/access` | M01 | Assign roles and delegations and see the access each user actually has. |
| [M04](../../apps/console/src/modules/identity/screens.json) | 서비스 계정 / Service accounts | `#/service-accounts` | M01 | Manage the service accounts that other systems use, and their credentials. |
| [P02](../../apps/console/src/modules/administration/screens.json) | 연동 / Integrations | `#/integrations` | Direct entry | Manage API clients, modules and delivery channels for this workspace. |
| [P01](../../apps/console/src/modules/administration/screens.json) | 설치·운영 / Installation and operations | `#/installation` | Direct entry | Check the installation plan and diagnostics, and request support for this installation. |
| [P03](../../apps/console/src/modules/administration/screens.json) | 복구 / Recovery | `#/recovery` | P01 | Check backups, isolation and reconciliation before recovery or migration, and resume interrupted runs. |
| [P04](../../apps/console/src/modules/administration/screens.json) | 데이터 보존 / Data retention | `#/retention` | P01 | Manage evidence holds, retention and deletion requests. |
| [P05](../../apps/console/src/modules/administration/screens.json) | 릴리스 증빙 / Release evidence | `#/release-evidence` | P01 | See which environments are supported and the evidence recorded for each release. |
| [P06](../../apps/console/src/modules/administration/screens.json) | 데모 데이터 / Demo data | `#/demo` | P01 | **Page pending** → S03. Run prepared demo scenarios on sample data and review their results. |
| [P07](../../apps/console/src/modules/administration/screens.json) | 라이선스 / Licenses | `#/licenses` | P01 | Check licence entitlements, offline activation and third-party notices. |

## Outside the service sidebar

| Screen | Menu label | Route | Parent or audience | Task and availability |
| --- | --- | --- | --- | --- |
| [A01](../../apps/console/src/modules/assistant/screens.json) | AI 업무 Assistant / AI work assistant | `#/assistant` | admin | **Page pending** → S04. Ask the assistant to plan work, then review its proposed steps and results. |
| [M05](../../apps/console/src/modules/identity/screens.json) | 내 보안·로그인·알림 / My security and notifications | `#/my-security` | admin+portal | Manage your own sign-in methods, recovery options, sessions and notifications. |
| [U03](../../apps/console/src/modules/operations/screens.json) | 내 작업·알림함 / My work and notifications | `#/tasks` | admin+portal | **Page pending** → B09 `pending`. See the tasks assigned to you and the notifications sent to you. |
| [C01](../../apps/console/src/modules/customer-portal/screens.json) | 내 정산 홈 / My settlement home | `#/portal/overview` | portal | See current charges, usage and notices for your organization. Search by number or billing month when several current invoices are available. Open invoice history to keep the selected issued invoice in view. |
| [C02](../../apps/console/src/modules/customer-portal/screens.json) | 내 문서·사용량 / My documents and usage | `#/portal/documents` | portal | Find your invoices and statements, check their details and usage, and download them. Filter multiple invoices by invoice number or billing month. When the displayed invoice falls outside the results, select a match or clear the search to restore download actions. An unavailable link shows no invoice or download. Use Back to invoice history to recover. |
| [C03](../../apps/console/src/modules/customer-portal/screens.json) | 내 문의·답변 / My cases and replies | `#/portal/cases` | portal | Ask a billing question, follow the replies and see how it was resolved. |
| [L01](../../apps/console/src/modules/identity/screens.json) | 로그인 / Sign in | `#/login` | prelogin | Sign in to your workspace and confirm your identity with a second factor. |
| [L02](../../apps/console/src/modules/identity/screens.json) | 최초 등록·초대 수락 / Activation and invitations | `#/activate` | prelogin | Accept an invitation or activate a new workspace and set up how you sign in. |
| [L03](../../apps/console/src/modules/identity/screens.json) | 계정 복구·긴급 접근 / Recovery and emergency access | `#/recover` | prelogin | Regain access after losing a sign-in method, or use approved emergency access. |

Source snapshot [1be2e7a6](https://github.com/myblueton-sw/hybrid_billing/tree/1be2e7a6f51c8a25784eeb04063d5858545fd959) · [HYB-539](https://linear.app/myblueton/issue/HYB-539). Runtime behavior remains UNVERIFIED.

### File and portfolio cost filters

In **Cost explorer**, choose a provider, account, business service or customer. Multiple values within a field include any match. Choosing another field narrows the same set. **Cost analysis** uses those assigned costs for trends, changes, forecast inputs, AI, GPU and tags. Account search inside the selector only filters options. The customer list has separate controls for status and manager.

In the private console, use **Add account → FOCUS services → Open another FOCUS file**. Choose a CSV or CSV.gz and open **Cost explorer** or **Cost analysis**. Select a provider, masked billing account and currency. Searching for a service filters each month in the analysis. Follow a month to see its matching lines in the explorer. The account, month and search carry over. This preview stays in the tab. Use **Connections → Monthly settlement** for the separate contract check and explicit save of a supported internal file.

### MSP billing from scheduled demo deliveries

The demo account button requests the current login for the selected identity, even if the server restarted after loading the page. While the first portfolio is being validated, the console waits and repeats only the portfolio read for up to two minutes.

For the primary demo tenant with the scheduler enabled, open Automatic collection and choose an account and month. Follow **MSP allocations** in the scheduled cost explorer. MSP, enterprise, group and personal portfolio menus use the same four months of collected data. The billing account filter selects a provider account such as aws-02. Each allocation ID belongs to one such account. The scheduler verifies daily entries and aggregates them by billing account and month. Synthetic subaccounts and customer tags link demo service usage to contracts. Conflicting ownership blocks allocation. Direct cost follows metered consumption. Shared costs are distributed within each billing account and service in proportion to usage by default. Usage-only reports and estimates stay outside the billable total.

In the [portfolio header](../../apps/console/src/app/Portfolio.tsx), open **Cost basis** to compare **Monthly source cost** (full access only) with **Assigned cost in scope**. The account count covers distinct billed accounts, not allocation lines. A provider or account filter narrows the assigned cost. List search affects matching rows. Expand **Cost basis** for exclusions. Each profile simulates a different assignment of the same quantities and costs. The [Cost explorer CSV](../../apps/console/src/app/PortfolioSources.tsx) separates billing account and allocation ID. Neither estimates nor usage-only inputs increase billed cost.

In enterprise and group views the assigned amount includes the internal share. Never add that share to the assigned cost. Earlier approvals on unrelated sample costs do not authorize this source. February remains a preview. Other tenants and standalone fixtures can have different totals.

Select an allocation ID or account in Automatic collection, Cost explorer, Cost allocation, or a customer's Monthly settlement lines. In Invoices, open the customer and select an invoice number. On a wide screen, select another row to compare records beside the list. On a narrow screen, close the full-screen detail to return to the row. Switching records clears unsubmitted edits. Expand **Usage and source details** for the available meter or source evidence. [Cost breakdowns](../../apps/console/src/app/PortfolioEvidence.tsx) show direct and shared costs when supplied, separately from customer charges. In an open month, choose **Edit allocation** in Cost allocation to change the assignment.

When Cost explorer filters narrow a group, enterprise or personal view to one billing account, its cost and usage appear together. Expand **Tags** or **Source details** for evidence. Multiple usage lines keep their own units and billed costs. Use **All providers** to return to the comparison list. Excluded records keep the list view.

In **Monthly settlement**, **Not settled** describes an open month. **Allocated cost** combines direct and assigned shared cost. **Calculated charges** include the applicable contractual markup before issue. Filters limit the amounts shown. The invoice heading counts matching invoices, even when several share one contract. In enterprise **Service mapping**, choose **Reassign team** to review the proposed assignment.

A single matching result shows labelled values across the page. When only one allocation, billing line or invoice matches, its breakdown opens in place. Editing and corrections still require an explicit action. A customer can have several contracts and invoices. Open the customer to compare documents, then filter by invoice number for a single breakdown. If only the last page has one row, the comparison table stays in place.

Changing the display language keeps the current month, filters and selected record. If you close the detail first, it stays closed when you switch languages.

In Cost allocation, choose an allocation to change its customer, service or contract while the month is open. Open **Allocation details**, select the allocation and choose **Edit markup and policy**. The customer, contract and business service stay fixed through preview and confirmation. To price another contract, close the editor and select its allocation. In Cost explorer, **View cost allocation** opens service totals, while **View allocation details** opens the selected item. Set the monthly markup for the selected contract (0–100% in whole percentage points). For shared costs, choose a scope and select usage, equal shares or inheritance. The first applicable rule wins in this order — service within a contract, contract, customer, business service across customers, monthly default. Inheritance removes the selected override. For a given provider account, product and unit, usage assigns actual consumption as weight and equal shares assigns average consumption. All weights are normalized together. Other customers in the same pool may see different amounts even when their rules stay the same. Direct costs stay fixed. Remainders are assigned in descending fractional order with stable ties. Check the effective rule, the number of other customers affected and the service, contract, customer and monthly charges before saving. These totals include allocations outside the list filters. **Revert changes** discards the draft. **Save changes** requires confirmation and keeps the month open. Each charge includes markup on direct and allocated shared cost, rounded half up to cents per line. Compare customer and service totals before markup. After settlement, inspect the meters, markup and shared costs in invoice details. In Monthly settlement, open **Whole-month actions** to confirm the whole month, close it, then issue demo invoices. To inspect one contract, open a customer and select an allocation ID. Follow the invoice number on an issued line to open its exact document. Confirm the customer, contract, allocation ID and invoice number before recording an inquiry or requesting a correction. Pending adjustments do not change the billed total. List filters narrow the view only. Each allocation generates one invoice. No invoice is sent and no payment is taken. Missing or changed source deliveries prevent settlement and issue. Existing demo files are retained separately.

### Customer invoice review in the scheduled MSP demo

After issuing, select **Publish to portal** for the sample recipient. In a separate browser session, open the customer portal as Arbor Bay Retail. Choose an invoice to see the contract, provider, product, metered usage, allocated shared units and applicable policy. Download the CSV for that version. The customer sees billed charges. Supplier costs and margins remain internal.

Use **My inquiries** or the invoice form to submit an inquiry or a correction request. In **Customer inquiries**, the administrator can answer or mark a correction for review and open the matching invoice. Enter the signed adjustment and request approval. A separate invoice reviewer approves and reissues. Until then the published amount remains unchanged. Approval publishes the replacement and completes open correction requests for that original. Invoice history retains both versions and their downloads. Superseded documents are read-only. The demo supports one reissue per invoice and accepts inquiries on the replacement. No email or payment is sent.

All four profiles show **Cost analysis** directly below Home. For scheduled MSP costs the AI tab counts explicit GPU training, inference, retrieval workloads and provider AI classifications first. It reports other costs mapped to the AI business service separately. The share uses filtered cost as its denominator. Usage groups combine category, provider, service, SKU and unit. The service table and category breakdown show the same cost from two perspectives. GPU and vector costs without confirmed AI use remain outside the AI total. The GPU tab includes unconfirmed use and shows supplier billed hours by allocation ID.

In the MSP sidebar, Home stays visible. Customers, Costs and Billing expand to show their pages. Menu search shows matching pages directly. In the operator sidebar, Costs shows the explorer, allocation and service setup. Expand More cost tools for infrastructure, commitments, marketplace, connections, history and reconciliation.

Open **Cost basis** beside a demo page title for source totals and scope. On **Home**, compare the selected month's cost with the previous month and check calculated charges and margin in the MSP view. **Customers** shows the full customer when you open a result. **Contracts** also breaks the total down by contract, including markup, cost, charges and margin. In **Invoices**, select a document number for its issued amount and underlying cost. Expand **Calculation** for the breakdown. Pending corrections are separate from applied adjustments.
