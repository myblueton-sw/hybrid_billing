---
type: Runbook
title: Build Hybrid Billing and run the local demo
description: Build the Go API and React console from a clean checkout, load synthetic usage and inspect a monthly bill run.
status: draft
ticket: HYB-561
updated: 2026-12-30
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
