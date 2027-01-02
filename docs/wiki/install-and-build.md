---
type: Runbook
title: Build Hybrid Billing and run the local demo
description: Build the Go API and React console from a clean checkout, load synthetic usage and inspect a monthly bill run.
status: draft
ticket: HYB-577
updated: 2027-01-02
sources:
  - resource: ../../go.mod
  - resource: ../../apps/api/cmd/hb-api/main.go
  - resource: ../../apps/api/cmd/hb-demo-load/main.go
  - resource: ../../apps/console/package.json
  - resource: ../../apps/console/proxy-config.ts
---

# Build Hybrid Billing and run the local demo

Use this guide to start a private demo on your computer. You will load four months of sample usage, compare providers and open a customer bill. You need Git, Go 1.25 or later, Node.js 22.12 or later, npm and a browser. The first install needs access to the package registry. This path runs without Docker, a cloud account or a database server.

Keep the sample on loopback. Use only synthetic data. Choose a new private directory outside the checkout for the API. It can contain activation links, local exports and journals. Keep these files out of Git and screenshots.

## 1. Get the source and check the tools

```sh
git clone https://github.com/myblueton-sw/hybrid_billing.git
cd hybrid_billing
git rev-parse --short HEAD
go version
node --version
npm --version
```

Start each terminal in the repository root, next to `go.mod`. If you already have a checkout, use a clean working copy for your first run. Use the API, sample loader and console from the same revision.

## 2. Build both components

```sh
go build ./apps/api/cmd/hb-api ./apps/api/cmd/hb-demo-load
cd apps/console
npm ci --ignore-scripts --no-audit --no-fund --prefer-offline
npm run build
cd ../..
```

The Go command compiles both packages into the build cache. The next steps use `go run`. For standalone binaries, run `go build -o ../hb-api ./apps/api/cmd/hb-api` and `go build -o ../hb-demo-load ./apps/api/cmd/hb-demo-load` from the root. On Windows, give each output an `.exe` suffix.

`npm ci` replaces the console's dependency directory using the committed lockfile. The build checks TypeScript and creates `apps/console/dist/`. A warning about large chunks can appear on a successful build. Check the exit status and the final Vite build message.

## 3. Start the API in terminal one

Choose a data path that does not yet exist. The command below uses a sibling of the checkout. Give each demo its own path.

```sh
go run ./apps/api/cmd/hb-api -seed sample -listen 127.0.0.1:8820 -console-origin http://127.0.0.1:8831 -data ../hb-demo-local
```

Wait for the log entry with `"msg":"listening"` and `"seed":"sample"`. Leave the process running. The API port must match the [console proxy](../../apps/console/proxy-config.ts).

## 4. Load sample data in terminal two

```sh
go run ./apps/api/cmd/hb-demo-load -api http://127.0.0.1:8820 -origin http://127.0.0.1:8831
```

Wait for **done demo data**. The loader creates sample customers, provider accounts, contract inputs and a bill run. It leaves charges waiting for review. Dates follow the start of the demo, so your months may differ from the [screenshots](../../README.md#review-a-customer-bill).

## 5. Start the console in terminal two

From the root, choose the commands for your shell. Keep this process running alongside the API.

**macOS or Linux**

```sh
cd apps/console
npm run dev -- --port 8831 --strictPort
```

**Windows PowerShell**

```powershell
Set-Location apps/console
npm run dev -- --port 8831 --strictPort
```

Vite sends the source reader and console requests to the authenticated local API on port 8820 by default. If the API listens on another loopback port, set `HB_API_PORT` to that port before starting Vite. Use `HB_GATED=0` only for a separately configured development reader. The separate Python and Docker [FOCUS storage workflow](../ops/installation/local-focus-path.md) is optional for this demo.

Open the console in [English](http://127.0.0.1:8831/?service=api&lang=en#/home?lang=en), [Korean](http://127.0.0.1:8831/?service=api&lang=ko#/home?lang=ko) or [Arabic](http://127.0.0.1:8831/?service=api&lang=ar#/home?lang=ar). Under **Demo accounts**, select the first administrator, `admin@example.invalid`. The sample service supplies the sign-in details.

## 6. Check the result

The first demo administrator opens the MSP portfolio. Choose **February 2026** and open the **Customer**, **Provider**, **Billing account** and **Business service** filters. Check several values in a filter to include any of them. The other filters narrow that selection. Type in an open filter to find a value and check the box to include it. **Reset** clears the selection. The chart compares monthly costs across the four sample months.

In the original Mirae dataset, choose customers C0013 and C0016, providers AWS and Google Cloud, and accounts C0013-aws and C0016-gcp. The two costs total USD 1,065.70. Follow the selection to allocation and monthly settlement to compare supplier costs with customer charges. Closing a month covers all customers in that month.

**All operations tools** opens the operational screens. In **Meters and asset history** at `#/meters`, open the demo assets and select `vm-checkout` for a host move or `host-east` for energy readings. The synthetic measurements are for review only. They do not approve usage or create a charge. For the invoice workflow on a local sample installation, add `-demo-issuance` to the API startup command in step 3. Use a demo invoice to record an inquiry and open **Inquiries and corrections** to filter by topic or status.

The following views use the separate sample bill run loaded in step 4.

| Open | What to look for |
| --- | --- |
| **Home** | The open month, customer charges, costs, margin and approvals awaiting review |
| **Costs → Cost explorer** | Four months of usage across four providers and nine accounts with all periods selected |
| **Billing → Bill runs** | Four customers in the open month. Select **Demo Fintech** to inspect the contract and charge |
| **Billing → Approvals** | Pending requests from the sample load. You can inspect the demo without approving them |

## Stop or troubleshoot

Stop the console and API with **Ctrl+C** in each terminal. Sample credentials and grants can change on restart. Treat the demo as disposable. For a fresh run, use a new data path and repeat steps 3–5. Preserve any existing directory you still need.

| Symptom | Action |
| --- | --- |
| Port 8831 is busy | Choose a free console port and use it for the API origin, loader origin, Vite port and browser URL. |
| API port 8820 is busy | Use a free port consistently in the API listener, loader URL and the local `goApi` value in the console proxy. Restart Vite. Keep machine-specific overrides out of commits. |
| Browser cannot sign in | Check that the API is listening, the URL contains `service=api` and the browser uses exactly the configured scheme, host and port. |
| No costs appear | Check the loader's final message. Check that Vite and the running API use the same port for API traffic. Remove any `HB_GATED=0` override, restart Vite, then choose all periods and all providers. |
| Data path rejected | Give the API a new path under a private, writable parent. Let the API create the directory. |
| Installation or build fails | Check the tool versions, run npm from `apps/console` and verify that the lockfile and source come from the same revision. |

## Verification scope

**PASS** on [94dd6c9f](https://github.com/myblueton-sw/hybrid_billing/tree/94dd6c9f5a93d834778a87429ae85dd2029fe8a6) with macOS arm64, Go 1.25.7, Node.js 26.7.0 and npm 11.19.0. A clean checkout passed the Go build, locked npm install and console build. The sample API, loader and Vite development server ran on alternate loopback ports with the proxy pointed at that API. Chromium displayed the loaded workspace, 3,169 rows in Cost explorer and the four-customer bill run.

**UNVERIFIED** on Windows and Linux for this revision. Production installation, external providers, customer delivery and payments are outside this demo.

## Scheduled invoices

Use one fresh private data directory per synthetic run. From the repository root, start the isolated host with the following command. Choose USD, KRW, AED or SAR for the sample contract. KRW uses whole units. The other currencies use two decimal places.

```sh
go run ./apps/api/cmd/hb-api --seed sample --data ./private-run --invoice-evidence-dir ./private-input --sample-invoice-currency KRW --invoice-scheduler --portal-publication @sample-reissues
```

This mode excludes persistent demo state, the USD reconciliation fixture, replay, external readers and demo issuance. It cannot issue statutory invoices or submit to a tax service or ERP. The scheduler is off by default. Never use real customer records or credentials here.

1. Configure self issuance in Contracts. Obtain charge approval and supply a private file named `charge-<request>.json` in the evidence directory. Use the [canonical envelope](../../apps/api/server/invoice_evidence.go) with Request, positive Revision and Bundle in Go JSON field order. Keep files within 1 MiB and owner-only on Unix. The [integration fixture](../../apps/api/server/invoicetaxissue_test.go) shows how to bind the source and jurisdiction. No tax rates are supplied by the scheduler.
2. Run `invoice_tax.freeze` against the charge request with action `prepare`, charge_digest and revision as a separate authorized preparer. The original decision maker confirms with action `confirm` and expected_digest from preparation. Submit and independently approve the matching self invoice.
3. Send `bill_run.schedule_issue` against the open cycle with contract, document, document_digest, issue_at in RFC 3339 UTC and the usual request ID, expected revision and rationale. Choose a future instant within five minutes and within current authentication validity. Retain the returned job. Each draft allows one queued job. The in-memory queue holds 256 jobs. Restart discards pending work.
4. Check the scheduled_invoice result and the private `<job>.json` receipt under the data directory for Number, Draft, DraftDigest and SnapshotDigest. A write failure or existing receipt returns reconcile. Never retry issuance to recreate a receipt. Expired sessions, changed evidence, lost permissions or delays over 30 seconds prevent issue. Reconcile any uncertain result against the issued document before further action. A worker panic places the server on hold. Complete the issue stage separately with `bill_run.issue_complete`.
5. The publication administrator separately supplies a current document.read grant in `sample-reissues.json` under the data directory. Bind scheduled_snapshot to the workspace, customer, draft, draft digest, invoice number, issuer, currency, period and snapshot digest as DownloadRevision. Only document.download with csv permits the download. The [browser test](../../apps/api/server/invoice_scheduler_test.go) includes the exact grant construction. Issued amounts always come from the stored snapshot.

## Local account signup

Use a trusted machine for this optional single-administrator trial. Any local process can claim the first account before you do. Keep the API and console on loopback and do not forward either port. Use a new, nonexistent data path under a private directory. From the repository root, run the following with the normal console on port 8831 and its API proxy on 8820.

```sh
go run ./apps/api/cmd/hb-api -seed none -local-signup -listen 127.0.0.1:8820 -console-origin http://127.0.0.1:8831 -data ../hb-local-trial
```

Within one hour, open the [service landing](http://127.0.0.1:8831/?service=api&lang=en) and choose **Create account**. Only the first signup can succeed. Use a unique trial password. No activation file is issued. To test the collector, supply the worker options below at startup. Never use production data in this trial.

The account exists in memory until the API stops. A new trial requires a different directory. The old directory remains on disk and cannot be reused for enrollment. Existing installations retain their own access rules. This mode excludes inbound connector listeners, paired AWS accounts and external readers.

## Scheduled provider collection

For a worker that needs all 21 providers, run `python -m pip install -r tools/focus-provider-requirements.txt` and `python -m pip check` in its private Python environment. Use that interpreter for the worker. The base console dependencies alone do not include every SDK. Installation does not grant access. For an AWS or OCI identity hold, check the profile and session under the worker account. For a permission hold, verify the read grant on the approved export. See [provider checks](../features/HYB-538/qualification.md).

To verify provider collection independently, follow [scheduled collection setup](../features/HYB-538/focus-onboarding.md#scheduled-collection) with the worker environment and both server options. Open **Manage connections → Add connection**, choose the service and verify the exact account and window. If the worker is unavailable, enable it on the host and refresh. For pending approval, follow the provider checklist and provision the approved identity privately. Check the first verified delivery and a subsequent unattended check. Sample deliveries cannot validate a production grant.

To let the administrator start collection in the console, add `--manual-start` to the server approval command for a new source. For example, use `python tools/focus_approve.py --data DATA --connection azure--ops --approve --manual-start` after provisioning the worker identity. Replace DATA with the private service data directory. Use a fresh alias that has never been scheduled. In **Add connection**, select Microsoft Azure, verify the masked account and date range and choose **Connect and start collection**. Without the flag, newly approved sources retain automatic startup. Never enter credentials in the console.

### Primary AWS account in the private console

Use an existing installation with an approved AWS export and read profile. Keep the same operating system user and private data directory. Replace ACCOUNT with the paired twelve-digit account, PROFILE with the approved profile name, DATA with the absolute path to the user's `.hybrid-billing-aws/console` directory, and all executable and script placeholders with absolute paths.

1. Build the [reader](../../apps/api/cmd/hb-aws-connect/main.go) with `go build -o READER ./apps/api/cmd/hb-aws-connect`. Use a compatible private console build. Stop duplicate reader and workspace processes first.
2. Run `python tools/owner_collect.py --reader READER --account ACCOUNT --profile PROFILE` in the foreground. Append `--months YYYY-MM,YYYY-MM` for earlier available exports. The current and preceding UTC months are requested by default. The [supervisor](../../tools/owner_collect.py) retries exited children after 30 seconds. For startup after reboot, register it with the host service manager. No startup job is installed automatically.
3. Keep the private API's origin and loopback settings. Start it with `--seed none --data DATA --aws-cost-account ACCOUNT --focus-python PYTHON --focus-schedule SCHEDULE`, where SCHEDULE points to `tools/focus_schedule.py`. Keep the approved worker interpreter and the private console proxy configuration.
4. After a verified delivery from the updated reader, run `python tools/focus_approve.py --data DATA --connection aws--primary --paired --primary-console --approve` once. Enter the paired account when prompted. Check the collection status and compare the row count and currency in Cost explorer. A stale receipt, changed export or missing file blocks a new verified result. Resolve the source issue before approving any change of identity.
5. The shared worker reads current raw parts. Verified history comes from the signed summaries in [Monthly settlement](menus.md#personal-monthly-settlement). A missing export provides no allocation basis for that month.

## Monthly scheduling

For the isolated invoice host above, add `--invoice-plan-dir` with an existing owner-only directory outside ephemeral data. Keep that directory fixed and backed up across restarts. Put one private file named `plan-<contract>.json` there per participating contract. Use this field order and the exact identifiers from the approved draft.

```json
{"Workspace":"sample","Contract":"sample-contract-01","Currency":"KRW","Zone":"Asia/Seoul","Day":31,"Hour":9,"Minute":30}
```

The service uses the following month after the approved billing period. Day 31 clips to the last valid day. The contract currency fixes the zone. Omit issue_at from bill_run.schedule_issue to calculate the time. Submit within five minutes of the scheduled instant with a current authorized session. Later on that same local day the server selects the next second. Explicit times must meet the same constraints. Changes to the plan before execution, missing approval, expired authority and crossing midnight stop dispatch. A missed day needs separate manual review. In interactive mode each exact draft needs fresh authorization. A restart drops armed jobs. This version does not support unattended service accounts.

Manual and timed original issuance in this mode share exclusive claim files by workspace, contract and period. Keep the directory on a filesystem supporting exclusive creation. Never rotate, clear or replace it to retry. Closing an already issued document reuses the snapshot. Reconcile uncertain claims against the authoritative ledger and operator receipt. Keep unknown cases on hold. Only after independently establishing non-issuance may an installation administrator and finance reviewer stop all writers, record their audit decision and archive that claim. A proven issue permanently consumes the period.

## Unattended monthly issuance

Enable `--unattended-invoices` together with the scheduler, evidence and plan directories on the isolated sample host. Keep both directories private. Windows is disabled pending equivalent ownership checks. This feature handles approved original self-issued invoices only. Prepare and approve each period's charge, tax evidence and draft as usual. It does not file tax documents or close the cycle.

### Manage the schedule in Connections

On an enabled service host, open **Manage connections → More → Invoice automation → Manage settings**. Two different human operators need direct closing and issue rights for the customer, issuer, contract and applicable month. Select an approved original in an open period. Confirm the customer, issuer, currency and time zone. Set the last billing month and the local day and time in the following month. A missing calendar day moves to the last day. The host checks only on the scheduled local date.

For USD schedules in **Manage settings**, leave UTC selected or choose **America/Los_Angeles** for a Pacific operating clock. Both operators should check the time zone before approval. The scheduler selects the previous billing month by that local clock. ERP Connect uses the local issue date in Odoo. Existing UTC policies keep their time zone. The manual scheduler and host-managed files retain their configured regional zone. If a selected hour is missing or repeated during a clock change in any scheduled month, choose a different local time.

For Odoo, install or upgrade the [companion](../../integrations/odoo/hb_connect/__manifest__.py) to 19.0.1.3.0. Complete the [ERP Connect host setup](#erp-connect) first. Keep the API key on the service host. Match the displayed host and database, connection ID, company, customer, product, sales tax and rounding mode to the binding. Choose **Send draft after issue** to enable delivery. Saving only the connection leaves automatic delivery off. Enter a reason and check the connection. A check expires after five minutes. Correct mismatched IDs, rate or rounding before retrying.

Submit the proposal. The other operator opens the same settings, checks the saved values and connection independently, enters a reason and approves. A finance reviewer separately approves posting inside Odoo. Revoke the policy before editing it. After a restart, submit and approve again for eligible periods. Preserve unresolved outbox records for reconciliation. Never replace an outstanding delivery with a new submission.

For **Invoice schedules and Odoo** in the metered Mirae MSP demo, enable persistent sample data, the FOCUS scheduler and `-demo-issuance`. Install the updated Odoo 19 companion in the dedicated local USD database `hyb538msp`. Set the server's `HB_MSP_ODOO_ORIGIN` to an HTTPS origin on 127.0.0.1 with a port, `HB_MSP_ODOO_CA` to the private CA certificate path and `HB_MSP_ODOO_TOKEN` to the dedicated service credential. Supply `HB_MSP_ODOO_MAPPING` as a JSON object with positive integer IDs for Company, Product and Tax and a Customers object mapping C0001 through C1000 to distinct Odoo partner IDs. Use the same identifiers on restart.

Configure the Odoo service binding as in [ERP Connect](#erp-connect), using sample-workspace, Mirae, USD, connection msp and Customer 0 as a placeholder. Add a top-level Customers map from partner ID strings to the corresponding C-prefixed customer codes. Use a zero-percent demo sales tax and aggregate delivery. Before binding, select a dedicated zero-rate tax group or a neutral group label. A group named for another rate can mislead the reviewer even when the tax amount is zero. Preserve the private `msp-odoo` directory beside the portfolio ledger. Uncertain submissions use the same key for status checks. Reconcile failed records before considering another submission.

The first sample administrator proposes the default or a contract override. The second opens Approval inbox and reviews the schedule separately from general requests. The Manage connections shortcut remains available. A contract override replaces the default until removed. The day is in the following UTC month and clips to its last day. Approval includes overdue locked periods within the selected range. Every eligible allocation retains its own invoice and its own Odoo draft. Finance approves each draft in Odoo. Refresh the results to see the posted entry. Renew expired demo permissions before further processing. No automatic month close or publication occurs.

For completed manual batches, keep the original ledger and its matching Odoo database together. In **Manual invoices**, request one month at a time. Only fully issued, locked batches with uncorrected manual invoices qualify. The second administrator checks the month, count and USD total before approving. Finance posts in Odoo using the same steps as for scheduled documents. A transfer creates no new billing invoices and does not change the schedule. Never delete the attempt files to retry a transfer.

For a single scheduled invoice in the persistent sample workspace, start the API with the existing sample data directory, `-demo-issuance` and `-demo-odoo-month YYYY-MM`. Use the previous calendar month in Asia/Seoul. Omit the separate invoice scheduler, unattended, plan and evidence flags. This opt-in uses only the Korean lab contract `demo-odoo-kr` for KRW 15, including KRW 1 tax. The host requires a private `demo-odoo-YYYY-MM` directory inside its data directory. Preserve the files after the run to prevent repeated issuance.

Use a dedicated local Odoo 19 lab with the companion configured for the sample workspace, issuer `sample-le-seller`, KRW, per-line rounding and 10% included tax. Set the server's `HB_ODOO_ORIGIN` to the lab HTTPS endpoint on 127.0.0.1 with an explicit port, `HB_ODOO_DATABASE` to `hyb566kr`, and supply `HB_ODOO_CA` and `HB_ODOO_TOKEN` privately. Set `HB_DEMO_ODOO_MAPPING` to a JSON object with `Connection` set to `regional-kr` and positive integer IDs for `Company`, `Customer`, `Product` and `Tax` matching the Odoo service binding.

In the demo's operations tools, open **Manage connections → More → Invoice automation → Manage settings**. Use the two sample administrators for proposal and approval. Schedule a future time in the current Seoul month. Once issued, check the draft in Odoo and use a separate finance account to approve and post it. Choose **Refresh status** in the billing dialog to read the latest stored result. The host polls Odoo for the original entry. Refresh can resume a stopped status check after a delivery attempt. The completed schedule does not renew or close any MSP month.

For a disposable local Odoo test, set `HB_ODOO_DRAFT_ONLY=1` on the [regional verification runner](../../integrations/odoo/regional_check.py) and supply private screenshot directories in `HB_SETTINGS_BROWSER` and `HB_COUNTRY_QA_OUTPUT`. This mode checks the scheduled invoice, CSV and a single Odoo draft after recovery. The runner normally approves and posts the test invoice when the flag is absent. The flag applies only to this test, and the temporary schedule ends with the test process.

The service owns the private `settings-<contract>.json` file. Keep each contract in one mode. The console treats existing host-managed files as read-only.

### Host-managed alternative

In the plan directory create an owner-only `auto-<contract>.json` beside the corresponding monthly plan. Use the exact field order below, replacing all sample values including the approved configuration digest. Use `"Route":null` for issuance alone.

```json
{"Workspace":"sample-workspace","Contract":"sample-contract-01","Customer":"sample-customer","Issuer":"sample-le-seller","Currency":"USD","Configuration":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","Operator":"sample-admin","First":"2026-10","Last":"2027-09","Route":{"Scope":{"Workspace":"sample-workspace","Entity":"sample-le-seller","Connection":"one","Provider":"odoo19","Currency":"USD","Company":1,"Customer":2,"Product":3,"Tax":4},"Origin":"https://erp.example.invalid","Database":"example","Aggregate":true}}
```

For delivery, first follow [ERP Connect](#erp-connect) through the mapping check. Use companion version 19.0.1.3.0 and supply the same connection environment to the API host. Verify that the ERP partner belongs to this customer and that the [regional delivery settings](#regional-odoo-setup) match the approved rounding method. Skip manual submission.

1. Using the authenticated command interface, target an open cycle containing the contract. Send `bill_run.automation` with a fresh request, revision, rationale and body `{"contract":"sample-contract-01","action":"inspect"}`. Independently check the plan and policy against the returned `policy_digest`.
2. The named operator sends `accept` with the same contract and the additional `policy_digest` field. A different closing operator checks the files and sends `confirm` with the same digest. Both need current direct closing rights. The operator also needs issue authority for the relevant month and scope. Use `revoke` with the enrolled digest to stop future work. In-flight requests may still finish.
3. No login is needed on the due day. The worker checks the preceding billing month in the configured zone from the scheduled minute through local midnight. First and Last are inclusive billing months. Missing approval, changed evidence, an ambiguous draft or invalid permissions prevent issuance. Reapprove after a restart. Reconcile missed days manually.
4. Preserve claim, receipt, outbox and attempt files. The claim is the durable intent marker before issue. A monthly job missing its matching `complete-<job>.json` receipt requires reconciliation. After issue, ERP Connect attempts submission once. Check the draft in Odoo and have a separate finance reviewer select **Approve and post**. Status checks compare currency and totals and poll up to 1,440 times at one-minute intervals per process. After restart and renewed approval, recovered entries only query status. For a missing receipt, uncertainty or mismatch, stop and compare the issued snapshot, original key and Odoo record with finance. Never retry under a new key.

## ERP Connect

Open **Help → Administrator guide → Connections** and expand **Odoo 19 setup**. On narrow screens open the administrator guide from the account menu. The setup instructions stay collapsed until selected. Expand each example and use **Copy JSON**. The guide does not make requests to Odoo.

Build with `go build ./apps/api/cmd/hb-erp-connect`. Run `hb-erp-connect list` to see installed adapters. Odoo 19 is the first. This operator tool is independent of the customer portal and the source collection menu. Use the [monthly worker](#unattended-monthly-issuance) for automatic delivery.

Install [hb_connect](../../integrations/odoo/hb_connect/__manifest__.py) with Accounting in a disposable Odoo 19 database first. The installation needs the [Odoo JSON-2 API](https://www.odoo.com/documentation/19.0/developer/reference/external_api.html) and custom add-on support. Use a dedicated company sales journal with manual delivery, no EDI or automatic sending. Give a dedicated internal user only the Hybrid Billing submission role and access to that company. A different finance user needs invoice posting rights and Hybrid Billing posting approval. Never issue integration credentials for the finance user.

An installation administrator sets the Odoo system parameter `hb_connect.user.<service user ID>` to the following shape. Replace all synthetic identifiers. Check the sales tax group label against the rate. The example uses an exclusive percentage tax, one sale product and one customer owned by the same company. Use the actual company currency precision.

```json
{"Scope":{"Workspace":"sample","Entity":"seller","Connection":"books","Provider":"odoo19","Currency":"USD","Company":1,"Customer":2,"Product":3,"Tax":4},"Journal":5,"Rate":"10","TaxGroup":6}
```

Provide HB_ODOO_ORIGIN as an installation-controlled HTTPS origin without a trailing slash and HB_ODOO_DATABASE as the database name. Inject HB_ODOO_TOKEN at runtime from the credential store. HB_ODOO_CA optionally points to a trusted PEM bundle for private TLS. The adapter refuses redirects. Never supply credentials on the command line, in the request body or in the repository.

1. Pass the nested Scope object alone to `hb-erp-connect check` on standard input. A mapping_checked result means only those records matched.
2. After billing approval, pass the following canonical JSON to `hb-erp-connect submit` on standard input. Preserve field order. Replace the example with the approved data. Use the original stable submission key. This creates a draft only.

```json
{"Scope":{"Workspace":"sample","Entity":"seller","Connection":"books","Provider":"odoo19","Currency":"USD","Company":1,"Customer":2,"Product":3,"Tax":4},"Invoice":{"Key":"sample-2026-11","Date":"2026-12-01","Net":"10.00","Tax":"1.00","Gross":"11.00"}}
```

3. The separate reviewer checks the invoice in Odoo and selects **Approve and post**. The linked draft rejects ordinary posting. Changed financial details require reconciliation. Existing Odoo correction workflows remain separate.
4. Supply the identical submission to `hb-erp-connect status` to retrieve draft or posted state and the posted number. Exit 2 indicates an uncertain exchange. Even a precision mismatch rejected by the ERP may produce that result. Stop writes and reconcile by key. Never create a replacement key to retry. No automatic posting, payment, filing or email operation is provided.

### Regional Odoo setup

Use the tax record for the intended sale and verify the actual Odoo settings with finance. The examples below are synthetic tests on Odoo 19 local charts. They are not tax recommendations. The integration does not perform statutory filing or electronic delivery.

| Test chart | Sales tax | Odoo parameter additions | Approved route fields |
| --- | --- | --- | --- |
| United States, USD | Synthetic 8.25%, excluded | `"PerLine":true` | `"Aggregate":false,"PerLine":true` |
| South Korea, KRW | 10% TI, included | `"PriceIncluded":true,"PerLine":true` | `"Aggregate":false,"PerLine":true` |
| UAE, AED | 5% DU, excluded | `"PerLine":true` | `"Aggregate":false,"PerLine":true` |
| Saudi Arabia, SAR | 15%, excluded | Neither option | `"Aggregate":true` |

The US test uses a Delaware-incorporated seller with a San Francisco operating address and a San Francisco service customer. The disposable US company uses the generic chart and a dedicated test tax. Neither incorporation nor the schedule time zone selects the tax rate. Verify the approved tax evidence and actual Odoo mapping independently.

Use JSON booleans. Set the Odoo parameters alongside Journal and Rate. Set the route fields after Database. Omitted Odoo options default to false. A tax-inclusive mapping uses the approved gross as the unit price. The default uses net. Verify that the tax record matches the selected mode.

For item rounding, enable per-line rounding in Odoo and set PerLine on both sides. This preserves up to 100 approved lines with one mapped product and percentage tax. More than 100 lines are refused. Multi-row KRW requires this mode. For manual delivery, append `Lines` after Gross inside Invoice. Each element has Net, Tax and Gross strings in that order with the exact currency precision. Supply the identical payload to status. Automatic delivery generates these fields from the approved rows.

Use aggregation only if the approved single-line calculation matches. In the Dubai fixture, 9.76 and 4.52 yielded taxes of 0.49 and 0.23. Multiplying their combined 14.28 by 5% would produce 0.71 after rounding, one minor unit below the approved 0.72. Stop on any difference. Preserve the original claim and submission key for reconciliation. Do not edit approved amounts or switch modes on an existing draft. Complete or reconcile outstanding drafts before changing a mapping. Reauthorize changed policies.
