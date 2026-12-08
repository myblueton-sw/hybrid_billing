---
type: ImplementationPlan
title: HYB-480 step 1d, connection registration and the reader job
description: Records step 1d of HYB-480. A cloud setup that reached its recipe registers a FOCUS export connection with derived grain, window, domain, lateness and replacement limit; overlapping scopes are refused; a journaled reader job inside hb-api polls 15 s first, then hourly, stops after 7 days without delivery, and registers each complete single-file delivery into intake as a connection upload whose stated fact is the manifest row count and which carries the computed_totals evaluation marker. Tested only with synthetic local and S3 stubs.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, focus, onboarding, intake, connectors, security]
sources:
  - resource: design.md
  - resource: redesign.md
  - resource: step1a.md
  - resource: step1b.md
  - resource: ../HYB-485/design.md
  - resource: ../../../modules/focusconn/store.go
  - resource: ../../../modules/focusconn/schedule.go
  - resource: ../../../apps/api/server/focusconncmds.go
  - resource: ../../../apps/api/server/focusconnjob.go
  - resource: ../../../apps/api/server/focusconnreads.go
---

# HYB-480 step 1d: connection registration and the reader job

Branch `feat/HYB-480-1d-registration`, from `origin/main` at `46f3bde5` (steps 1a and 1b merged). It covers the server side of [design.md](design.md) step 4 for AWS only (read path 4.1, intake entry 4.4 item 3, idempotency 4.5) and the polling bounds of [redesign.md](redesign.md) section 3 item 3. No console screen is built; step 1e reads what this step records.

## 1. Decisions (root, 2026-12-07)

Made under the owner's standing delegation, conservative and changeable; also recorded in design.md section 7.3.

- **Q7 applied.** The stated fact of a connection-registered file is the manifest row count; amounts are computed; nobody types a total. The file carries the evaluation marker `computed_totals`. A new marker value was needed: `unscanned` covers only unscanned files, and with a scanner configured (the sample seed's synthetic scanner, or a later real one under Q2 (a)) a connection file would otherwise carry no marker at all. `unscanned` is still added when no scan ran. Gate G-E1 (design 5.8) keeps marked runs out of issuance.
- **Q4 / D05 option (c).** One active connection per account scope per workspace and cloud. Refusal reasons: `overlap_same_account` (the same account ID) and `overlap_organization_scope` (an organization scope beside an account scope, because organization membership is not known before data). Two organization scopes on different management accounts do not overlap. Option (a) `overlapping` remains the fallback for overlaps found in data; it is not built here.
- **Derived registration fields**, shown read-only and never asked: grain `month`; one domain `aws:<scope>:<account>`; window start = registration month (server clock), end open; lateness 604,800 s; replacement limit 10.
- **InvoiceId.** Mapping it would need a target field in `packages/contracts/focus/1.2.json` and change the pinned digest `Digest12`, so it stays in the ignorable catalog. Residual (section 7).

## 2. Registration

`onboarding.connection_register`, target = setup ID, field `expected` (the setup's `seq`).

| Check | Refusal |
| --- | --- |
| console client and a human session | `permission_denied` |
| setup exists in the session workspace (another workspace's setup is the same as a missing one) | `permission_denied` (403, the command framework's not-found answer) |
| setup open, `seq` = `expected` | `invalid_stage`, `approval_stale` |
| cloud `aws` and the current evaluation ends in a recipe outcome | `invalid_stage` |
| `aws_account_id` value present | `prerequisite_failed` `account_missing` |
| no overlap (section 1) | `prerequisite_failed` `overlap_same_account` or `overlap_organization_scope` |
| at most 100 connections per workspace | `prerequisite_failed` `connection_limit` |

Permission and step-up follow the setup commands: `administer_installation`, mutating, so step-up applies; the trust hold refuses it (`reasonChange`), as it refuses `onboarding.connection_check`. `trust_hold_test.go` now counts 413 commands.

The record (`modules/focusconn`): workspace, `conn-<n>`, setup and its `seq`, cloud, label, intake provider, account, scope, source version `focus-1.2-export`, target `focus-1.2-subset`, the derived fields, registrant and time. The intake provider is `sample-provider-01` on a sample seed (the demo's synthetic stand-in for AWS) and `aws` otherwise; under Q1 "not now" an `aws` mapping cannot be declared, so on a non-sample seed deliveries are read and journaled but held `mapping_not_adopted`.

The result carries the credential reference `cred-<16 hex>` of the connection. The operator then runs `hb-api focus-read init --workspace <ws> --connection conn-<n> ...` (step1b.md section 3) to create the connection file the job reads.

## 3. Reader job

- **Flags.** `--focus-secrets-dir` and `--focus-downloads-dir` turn the job on; `--focus-source-dir` reads a local bucket copy instead of S3. The start is refused, as for `focus-read`, when the directories are inside a Git work tree, inside or equal to `--data` or each other, not owner-only, or given alone.
- **Transport.** Local directory: `focusread.Dir`. S3: `focusread.S3` with the installation key from `<secrets>/installation/aws.json` (80-day warning, 90-day refusal) and the egress-guarded client; exercised only by an `httptest` stub.
- **Schedule (server clock).** First check 15 s after registration; every 15 s for 30 minutes; then hourly; stopped ("needs attention") 7 days after the latest of registration, last check now and last registered delivery. `onboarding.connection_check` ("check now") requests an immediate check and restarts the quick phase and the 7-day window; it needs the reader configured. The worker ticks every 5 s through the existing `every` helper; no new wall-clock call.
- **Periods.** The current month and the previous one, never before the window start.
- **Outcome of a complete delivery** (`focusconn.Store.Plan`): more than one data file → `held multiple_files`; zero rows → `held no_rows`; the same `executionId` already registered → `duplicate`; a lower revision than the registered one → `superseded`; the same file digest as the registered revision → `duplicate`; more than 1 + replacement limit revisions → `held replacement_limit`; else registration.
- **Registration.** The adopted mapping revision of the connection's provider is looked up (`held mapping_not_adopted` when none). The downloaded file is checked by the same checker as an upload, its digest must equal the reader's, and `storeChecked` registers it with uploader `{conn-<n>, connection}`, document `aws:<export>:<period>`, revision = the reader's revision, sender `AWS Data Exports`, recipient the workspace, original number = the execution ID, `stated_rows` = the file's rows. A refusal is recorded as `refused` with its first reason. During a trust hold nothing is registered (`held trust_hold`).
- **Journal.** `<data>/focusconn/journal.jsonl`: registrations, check-now requests and checks. A check is journaled when it registers, or when its state, outcome, reason, execution or revision differs from the last journaled check of that period; duplicates are never journaled. In memory each connection keeps its last 50 checks and every registered revision. Replay validates every op; a failed journal write stops connections (`dependency_unavailable`).
- **Not complete.** `partial` (reason: first file problem or `row_count`), `awaiting`, `denied` and `failed` (`not_configured`, `installation_key`, `manifest_changed`, `read_failed`) are recorded without intake.

## 4. Intake changes (`modules/intake`)

- `Spec.StatedRows` (`omitempty`, in the fingerprint only when non-zero). When set: original, holds rows, `Totals = caller_computed`, no stated totals, uploader kind `connection` (or replay in a replay registry), parties present, `Rows` equal to it, and the marker `computed_totals` present. The marker is valid only with `StatedRows`.
- A connection upload without a collection link was refused; it is now admitted only with `StatedRows`, because its governance is the connection record, not a connector collection. Pushes and collection uploads are unchanged.
- Server `storeChecked` takes the `stated_rows` path only from the job's own field map; the upload command and the trust push cannot name that field. Computed sums use the source version's decimal profile (`normalizedCharges.sumRecords`), and intake still checks them against the staged rows at seal.
- **Publish.** A sealed connection artifact cannot be published by the person who registered its connection (`self_approval_denied`), so the existing second-person rule still means a second person. Publish is otherwise unchanged.

## 5. Reads (for step 1e)

`GET /api/v1/onboarding/connections?after=&limit=` and `GET /api/v1/onboarding/connections/{id}`, with the setup read admission (Administrator role and one of eight named rights). Fields: derived registration fields, `window.end` null, `domain_count`, `status` (`waiting_for_first_export`, `receiving_data`, `needs_attention`), `stopped`, `last_checked_at`, `next_check_at` (null when stopped or no reader), `last_check`, `latest_delivery`, `reader_configured`, the credential reference and `account_last4`; the detail adds `checks` and `deliveries`. A foreign or unknown ID is 404. No external ID, role, bucket, region or full account is returned. OpenAPI documents both as additive `x-reads` entries. `/api/focus-connections` itself (HYB-485 design 7.5, residual R8) is left to step 1e, which can now map these fields instead of inventing them.

## 6. Tenant binding

- Connection, journal records and checks carry the session's workspace; the job takes the workspace from the record, never from a file or request. Downloads and secrets paths are `<dir>/<workspace>/<connection>`.
- Intake artifacts are registered in the connection's workspace. Command `Resolve` and the store answer another workspace's setup or connection as missing (test `TestFocusConnectionsAreBoundToTheirWorkspace`).

## 7. Residuals

- **Single data file only.** Intake treats two artifacts of one document revision with different digests as a conflict, so a multi-file delivery is held `multiple_files`. Supporting it needs a per-file document scheme that cannot leave stale files counted; separate step.
- **InvoiceId** is not mapped (section 1); Q7's invoice reconciliation cannot key on it yet.
- **Row scope check** (design 5.5, `BillingAccountId`/`SubAccountId` against the connection's account) is not done; neither is option (a) `overlapping` for overlaps found in data.
- **No retire.** A registration cannot be retired or replaced yet; a wrong one blocks its account until a retire command is designed.
- **No proxy flag** for the server job; S3 is reached directly through the guarded client.
- **Egress approval** (design 5.4, two-person destinations) is not wired for the job's hosts.
- **Real AWS** is UNVERIFIED: synthetic local and `httptest` stubs only. Real providers stay unadmitted (Q1).
- **Gate G-E1** stays: issuance on any non-sample seed needs refusal site 6.
- `intake_manifest_published` still logs the scope (design 1.5); masking it is outside this step.
- A stale `.lock` from a crashed read makes checks `failed read_failed` until removed (step1b.md).
- `docs/ui/screen-binding-register.md` and the console command list are not updated; no screen uses the commands yet.

## 8. Verification

Machine `macbook_pro`, darwin/arm64, base `46f3bde5`. Synthetic data only.

- `gofmt -l apps modules`: clean. `go vet` on `apps/...` and the touched modules, `go build ./...`: PASS.
- `go test -count=1 ./modules/focusconn ./modules/intake/... ./modules/focusread ./modules/onboarding/... ./modules/evidencelink/... ./modules/normalize/... ./modules/normalizeinputs/... ./apps/api/cmd/... ./apps/api/demoload/...`: PASS.
- `go test -count=1 -timeout 25m ./apps/api/server -run 'Focus|Delivery|Duplicates|HeldDeliveries|Unadopted|CheckNow|NoSecret|S3Transport|Setup|Onboarding|Intake|Hold|SourceRules|OpenAPI|Boundary|TestOneServerClock|TestTestWorldsCloseTheirFiles|Demo'`: PASS (343 s).
- The full server suite was not run.

## 9. Review needed

Independent change review: tenant (workspace binding, not-found equivalence), security (secrets, logs, directories), financial and dba (the `StatedRows` contract, `computed_totals`, the relaxed collection-link rule, computed sums), public contract (two commands, two reads, three flags, the `execution_id` and `manifest_sha256` fields added to `hb-api focus-read` output). Design review of this step was not held before code; that is a departure under `design-first.md` and must be recorded as such.
