---
type: ImplementationPlan
title: HYB-480 step 1f, the demo loader drives a FOCUS connection end to end
description: Records step 1f of HYB-480. On a sample start with demo grants, the console demo load registers a FOCUS connection from the finished cloud setup, writes a synthetic AWS Data Exports delivery into the reader's local source directory, triggers Check now, waits for the connection to register the delivery, and publishes and normalizes that artifact instead of uploading the sample file by hand. Without the three focus flags the server derives owner-only directories next to the data directory; when that is refused the loader falls back to the upload and says why. Synthetic data only.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, HYB-484, focus, demo, onboarding, intake]
sources:
  - resource: step1b.md
  - resource: step1d.md
  - resource: ../HYB-484/design.md
  - resource: ../HYB-481/demo-walkthrough.md
  - resource: ../../../apps/api/demoload/connection.go
  - resource: ../../../apps/api/demoload/flow.go
  - resource: ../../../apps/api/demoload/run.go
  - resource: ../../../apps/api/server/demofocus.go
  - resource: ../../../apps/api/server/demoload.go
  - resource: ../../../apps/api/server/focusconnjob.go
---

# HYB-480 step 1f: the demo loader drives a connection

Branch `feat/HYB-480-1f-demo`, from `origin/main` at `a14dde24` (steps 1a, 1b and 1d merged). Owner request (2026-12-07): demo data should look as if a cloud were really connected. Before this step the loader uploaded the sample FOCUS file by hand; now the console load goes through the step 1d connection and reader job.

## 1. Flow

On the console load ([HYB-484 design](../HYB-484/design.md) section 3), after the two cloud setups and the mapping adoption:

1. **Register.** admin sends `onboarding.connection_register` on `setup-1` with its `seq`. Result `conn-1`, account scope `111122223333`, provider `sample-provider-01`.
2. **Export.** The loader builds the delivery in memory from the embedded `demo-1.2-2027-01.csv`, moved to the first month after today (unchanged rule) and with every `BillingAccountId` set to `111122223333`: one gzip CSV at `hb-demo/demo-export/data/BILLING_PERIOD=<month>/<execution>/demo-export-00001.csv.gz` and the manifest `hb-demo/demo-export/metadata/BILLING_PERIOD=<month>/demo-export-Manifest.json` with `executionId` `<month start>-hb-demo-0001`, `exportArn` on the synthetic account, one `dataFiles` URI in bucket `synthetic-export-bucket` and `additionalInfo.rowCount` = the file's data rows (3). The server's delivery function then:
   - checks that the connection exists in `sample-workspace`, names the same account and has provider `sample-provider-01`, else refuses;
   - runs `focusread.Init` for the connection (synthetic role ARN `arn:aws:iam::111122223333:role/hb-demo-focus-reader`, bucket, `us-east-1`, prefix `hb-demo`, export `demo-export`), which writes `<secrets>/sample-workspace/conn-1.json`, the external ID index and the installation log key: the only secrets-directory content the local transport needs;
   - refuses any object key outside `hb-demo/demo-export/` or not in clean form, refuses symbolic links under the source directory, and writes the data file before the manifest (temporary file, mode 0600, renamed into place; directories 0700).
3. **Check now.** admin sends `onboarding.connection_check`. On the sample seed, a Check now also reads the month after the current one (section 3).
4. **Wait.** The loader reads `GET /api/v1/onboarding/connections/conn-1` every 200 ms, at most 150 times, until `latest_delivery` names the demo month. The pause waits on the server's stop signal (`sleepFor`), so shutdown ends it. A check for the demo month that ends `held`, `refused`, `partial`, `denied` or `failed` stops the load with that outcome and reason.
5. **Publish and normalize.** admin2 publishes (admin registered the connection, so admin2 is the second person), admin runs `focus-<month>` against that manifest with the loader's exact total as `expected`, and the remaining steps are unchanged. The run carries the `computed_totals` marker; on the sample seed it is counted.

The command line loader (`hb-demo-load`) has no access to the server's directories, so it keeps the hand upload and prints `skip connection: this loader reaches no FOCUS reader job; the sample file is uploaded by hand instead`.

## 2. Directory decision (root, 2026-12-07)

The reader job needs `--focus-secrets-dir`, `--focus-downloads-dir` and `--focus-source-dir`.

- **Given flags win.** When any of the three is given, nothing is derived and step 1d's rules apply unchanged. On a sample start with given flags, the console load still uses them: it writes the synthetic export under `hb-demo/demo-export/` in the operator's source directory and `focusread.Init` creates or merges `sample-workspace/conn-<n>.json` (and the external ID index and log key) in the operator's secrets directory. This happens on the sample seed only.
- **Derived on a demo start.** On a sample start with demo grants and none of the three flags, `Start` derives `<data>-focus/secrets`, `<data>-focus/downloads` and `<data>-focus/source`, where `<data>` is the absolute `--data` path. If the parent of `<data>` is inside a Git work tree, nothing is created. Otherwise missing directories are created with mode 0700, and every one of the four (root and the three children), new or reused, must then be a real directory (not a symbolic link), owned by the running user, with no group or other permission bits; any other state is refused. The same `focusread.CheckDirs` refusals as for the flags (design 5.1) then apply: not in a Git work tree, not inside or equal to `--data` or each other, Unix only. The log records `demo_focus_dirs_derived` with the root.
- **Writes under source.** The export is written component by component: each directory under the source directory is checked with `Lstat` and must be a real directory (created 0700 when missing); a symbolic link, or a target that is not a regular file, refuses the export. Files are written to a temporary file (0600) and renamed into place.
- **Refused derivation falls back.** If a directory cannot be created or a check fails, the start continues without the reader job, the log records `demo_focus_dirs_refused` with the reason, and the console load reports `skip connection: <reason>; the sample file is uploaded by hand instead`. The typical case is the default `--data .hb-api` run from the repository root: the derived directories would be inside the work tree, so none is created there. The walkthrough therefore asks for a data directory outside the repository.
- **Why siblings, not flags only.** It keeps the owner's demo start a single command and never puts reader files inside `--data` or the repository. Non-sample starts and sample starts without demo grants derive nothing.
- **Cleanup.** `<data>-focus/` is not removed by the server. Delete it with the data directory; a reused one is harmless because the export is deterministic and the reader then answers `unchanged` for the same execution.

## 3. Reader change on the sample seed

`Periods` reads the previous and current month. Demo data is dated in the next month so pricing can start after today, so on the sample seed a Check now on a `sample-provider-01` connection also reads the next month, first. Polls, other providers and non-sample seeds are unchanged.

## 4. Idempotence and tenant

- A second POST after `done` starts nothing. A later loader run (after a restart on the same data) stops at `already loaded` before registration, so no second connection or export is made; the connection journal replays as in step 1d.
- The delivery function takes the workspace from the server (`sample-workspace`), never from the loader, and only for a connection that store holds in that workspace. Tests check that every connection and connection artifact is in `sample-workspace`.

## 5. Residuals

- `hb-demo-load` keeps the hand upload; the connection path is console only.
- `<data>-focus/` is left on disk after the data directory is deleted.
- The next-month read on Check now is a sample-seed accommodation for future-dated demo data; it is not a real AWS behavior.
- The loader waits by polling (at most about 30 s). With the worker running, the nudge from Check now answers within one tick.
- Windows: derivation is refused (no ACL check), so the console load uploads by hand there; the empty `<data>-focus/` directories are still created before the refusal. Linux untested.
- Real AWS remains UNVERIFIED; everything here is synthetic.

## 6. Verification

Machine `macbook_pro`, darwin/arm64, base `a14dde24`. Synthetic data only.

- `gofmt -l apps modules`: clean. `go vet ./apps/... ./modules/focusconn ./modules/focusread`, `go build ./...`: PASS.
- `go test -count=1 ./apps/api/demoload ./modules/focusconn ./modules/focusread ./apps/api/cmd/...`: PASS. New demoload tests: the connection fixture keeps the exact total with the setup account; the built export reads `complete` through `focusread.Read` with rows = `rowCount` = 3; only a demo-month check that is held, refused, partial, denied or failed stops the wait.
- `go test -count=1 -timeout 25m ./apps/api/server -run 'Demo|FocusConn|Delivery|SourceRules|OpenAPI|Boundary|TestOneServerClock|TestTestWorldsCloseTheirFiles|Focus|CheckNow|Duplicates|HeldDeliveries|Unadopted|SampleCheckNow|WorkTree'`: PASS (134 s). `go test -race -count=1 ./apps/api/server -run 'TestDemoLoad|TestOnlyADemo|TestDemoExports|TestSampleCheckNow|TestADemoStart'`: PASS. New server tests: a demo start derives `<data>-focus/` (0700), the load reaches `done` through `conn-1` with a registered revision 1, 3 rows, status `receiving_data`, the manifest `rowCount` 3, one connection artifact with `computed_totals`, a counted run and only `sample-workspace`; a second POST changes nothing; a refused derivation uploads by hand with the reason; a data directory inside a Git work tree creates no directories; a reused open root, an open source directory or a linked secrets directory is refused; an export through a symbolic link under source is refused; a sample start without demo grants and a start with flags derive nothing; the delivery function refuses another connection, another account and keys outside the export; the next-month read applies only to sample Check now.
- **Manual smoke.** `hb-api` built and started on `127.0.0.1:8877` with a fresh `-data` under the session scratch directory and `-console-origin http://127.0.0.1:8878`. A stdlib HTTP client signed in as admin, posted `/api/v1/demo/load` and read it to `done`: `conn-1` registered, export written, Check now, delivery revision 1 of `aws:demo-export:2027-01` registered with 3 rows, publication, run `focus-2027-01` counted with `computed_totals`, charge pending. The connection read showed `receiving_data` and `last_delivery_at`. After a restart on the same data, the connection replayed and a new POST ended `done` at `stop already loaded`. Servers stopped and scratch data deleted.
- Not run: the full server suite, the console, owner screen acceptance.

A correction after the independent review of `14c81de6` (derived directory ownership and modes, symbolic links under source, the given-flags note) passed gofmt, vet, `go test -count=1 ./apps/api/demoload ./modules/focusread` and `go test -count=1 ./apps/api/server -run 'Demo|FocusConn|Delivery|SourceRules|TestOneServerClock|TestTestWorldsCloseTheirFiles|TestReusedDerived'`.

## 7. Review needed

Independent change review (tenant and security: derived directories and their refusals, the server writing into the source and secrets directories, workspace binding of the delivery function; public contract: the `--focus-secrets-dir` help text and the new step lines; reader behavior: the sample-only next-month read). No billing amount logic changed; the run's expected total is the loader's existing exact sum.
