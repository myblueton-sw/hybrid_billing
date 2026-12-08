---
type: Design
title: HYB-484 demo data preload for screen review
description: Adds a demo loader that signs in the three demo administrators of a local sample start and drives the public API through cloud setup, FOCUS ingestion, customer setup, pricing and a charge awaiting approval, started from the console header ("Generate demo data") or from the hb-demo-load command, so every service screen can be reviewed with real records.
status: draft
ticket: HYB-484
updated: 2026-12-07
tags: [HYB-484, demo, seed, screen-review]
sources:
  - resource: ../../../apps/api/demoload/run.go
  - resource: ../../../apps/api/demoload/client.go
  - resource: ../../../apps/api/demoload/steps.go
  - resource: ../../../apps/api/demoload/flow.go
  - resource: ../../../apps/api/demoload/charge.go
  - resource: ../../../apps/api/cmd/hb-demo-load/main.go
  - resource: ../../../apps/api/cmd/hb-demo-load/main_test.go
  - resource: ../../../apps/api/server/demoload.go
  - resource: ../../../apps/api/server/demoload_test.go
  - resource: ../../../apps/api/server/trusthold.go
  - resource: ../../../apps/api/server/stepup.go
  - resource: ../../../apps/console/src/app/DemoData.tsx
  - resource: ../../../apps/console/src/service/demo-load.ts
  - resource: ../../screen-binding-register.md
  - resource: ../../../apps/api/server/demosignin.go
  - resource: ../../../apps/api/server/relplans.go
  - resource: ../../../apps/api/server/candidatecapture.go
  - resource: ../HYB-483/design.md
  - resource: ../HYB-481/demo-walkthrough.md
  - resource: ../../../apps/api/demoload/connection.go
  - resource: ../../../apps/api/server/demofocus.go
  - resource: ../HYB-480/step1f.md
---

# HYB-484 demo data preload

**Owner request (2026-12-07).** A running local demo should look as if a cloud were connected and data flowed, so every service screen can be reviewed with records in `sample-workspace`. The records must come from the public API with real sessions and real commands. Hard-coded screen data and server shortcuts are not allowed.

**Follow-up (2026-12-07).** The owner asked for a "Generate demo data" action in the console header instead of the command. Both now use the same loader package, `apps/api/demoload` (standard library only, no import of `apps/api/server`).

# 1. Starting the load

## 1.1 From the console header

On a sample start with demo grants, a signed-in administrator of `sample-workspace` sees **Generate demo data** (데모 데이터 생성, إنشاء بيانات العرض التجريبي) before the session cluster in the service header.

- **Shown only when** `GET /api/v1/auth/demo` answers for the session's workspace and `GET /api/v1/demo/load` answers. On every other start both answer 404 and the action is absent.
- **Click.** The console posts `POST /api/v1/demo/load`, then reads `GET /api/v1/demo/load` every second while the state is `running`.
- **Status.** A status line with `role="status"` says how many steps are done, then "Demo data is ready" or "Demo data could not be generated". The button is disabled while running and after done.
- **After done.** A **Reload screen** button reloads the current screen, and a **Steps** disclosure lists every step line. Step lines are the loader's English log text, shown left to right in all languages.
- **After failure.** The steps are listed, and the button is enabled again to retry.

## 1.2 Server endpoint

| Route | Answer |
| --- | --- |
| `POST /api/v1/demo/load` | 202 with `{state, steps}`. Starts the loader once, in a background goroutine. While running or after `done`, it answers the current state and starts nothing. After `failed`, it starts again. |
| `GET /api/v1/demo/load` | 200 with `{state: idle | running | done | failed, steps: [{status, text}]}` and `Cache-Control: no-store`. |

- **Gate.** Only when `demoSignIn()` is true (sample seed and demo grants). Otherwise 404 `unsupported_command`, the same as an unknown path. Both routes need the console client header, a signed-in session and its CSRF token (`self`). The caller must be an administrator of `sample-workspace`; others get 403 `permission_denied`. There is no step-up, because the route itself changes nothing. Each command the loader sends passes its own step-up, permission and four-eyes checks.
- **In-process transport.** The loader calls `s.Handler()` through an `http.RoundTripper` that serves each request with `httptest.NewRecorder`, with no network. Requests carry the bound loopback host and `cfg.Origins[0]` as `Origin`. The passwords come from `GET /api/v1/auth/demo`, which reads `s.demo`.
- **Locks.** The POST handler holds the domain lock only for the session check and releases it before starting the goroutine. The job state has its own mutex and is never held while a request runs. Each loader request takes the domain lock itself through the normal handlers, so there is no nested locking. The sign-in limiter and derivation slots apply as for any sign-in; the loader signs in three times.
- **Shutdown.** The goroutine is counted in `s.workers`, so `Close` waits for it. A start after `Close` has begun answers `dependency_unavailable`, and the transport refuses requests once `stop` is closed.
- **Output.** Up to 64 step lines. The logs record `demo_load_started` and `demo_load_finished` with the state and, on the connection path, `demo_focus_export_written` (connection, object count, rows) beside the reader job's own lines. Passwords, cookies and CSRF tokens never appear in the job output or the logs; a server test checks this.
- **Guard tables.** `postRoutes` lists the route without step-up. `holdRoutes` gives it `holdPerCommand`: during a trust hold, each change the loader makes is a command or an upload, which the command table already allows or refuses. The route counts in `TestPostRoutesAreClassified` and `TestHoldTableIsExplicitAndComplete` go from 11 to 12.
- **Connection path (HYB-480 step 1f).** When the start runs the FOCUS reader job, the console load ingests through a registered connection instead of an upload (section 3, steps 4a to 4d). The server gives the loader a delivery function that writes the synthetic export into the reader's source directory and a pause that waits on the server's stop signal. Without a reader job, the loader reports `skip connection: <reason>; the sample file is uploaded by hand instead` and runs step 4. Directory derivation and refusals: [step1f.md](../HYB-480/step1f.md).
- **Date.** "Today" is the server clock (`s.clock()`). The built-in file is moved to the first month after today (section 3), so the action works on any date.
- **Retry after a failure.** A POST after `failed` starts a new run. If that run finds the records of the earlier run (`already loaded`), the job ends `failed` with "demo data was partly loaded by an earlier run; restart the demo server with a new data directory", never `done`. A first run that finds records loaded from the command line ends `done`, with the `stop already loaded` line.
- **Closing.** `Close` sets a closing flag under the job mutex before it waits for `s.workers`. A start checks the flag and calls `s.workers.Add` under the same mutex, so no worker is added after `Close` begins waiting; such a start answers `dependency_unavailable`.
- **Locks for the session check.** The routes read the session under the domain read lock, as the other session reads (`readInputReviews`) do. The start log names the starting user, never a cookie or token.

## 1.3 Command line

```sh
go run ./apps/api/cmd/hb-demo-load -api http://127.0.0.1:8820
```

Run it from the repository root against a running `hb-api` sample start (HYB-481 walkthrough section 2).

| Flag | Default | Meaning |
| --- | --- | --- |
| `-api` | `http://127.0.0.1:8820` | API address. Only `http` with a loopback host is accepted. |
| `-fixture` | empty | FOCUS 1.2 file with one account, one currency and one billing month. When empty, the loader uses its built-in copy of `tests/fixtures/focus/demo-1.2-2027-01.csv`, moved in memory to the first month after today; a test checks that the embedded bytes equal the tested file. A file given here is used as it is. |
| `-origin` | empty | Console origin the API allows. When empty, the loader tries `127.0.0.1:8831`, then the default Vite origins, until the API accepts one. |
| `-approve` | off | Approve the charge as admin, so the pre-issuance preview opens. |

- **Runtime.** Go only. The loader uses the standard library and runs on any OS that runs `hb-api`.
- **Output.** One line per step. Each line starts with `ok`, `skip`, `stop` or `done`. It never prints passwords, cookies or CSRF tokens.
- **Exit status.** 0 when loaded or already loaded; 1 with a message when a step fails.

# 2. Sign-in

1. `GET /api/v1/auth/demo` returns the workspace and the per-start passwords (HYB-483).
2. For each of `admin`, `admin2` and `admin3`, the loader calls `GET /api/v1/auth/csrf`, then `POST /api/v1/auth/login`. It keeps a separate cookie jar and CSRF token per user.
3. Before each command, it reads the current revision from `GET /api/v1/identity/users`. If a command answers `revision_conflict`, it reads the revision again and retries at most twice, with a new idempotency key each time.
4. If a command answers `reauthentication_required`, the loader calls `POST /api/v1/me/reauthenticate` with the same demo password and sends the command once more.

# 3. Steps

IDs are derived from the fixture month, for example `focus-2027-01` when the load runs in December 2026. The table uses that month.

| # | Step | User | Commands | Result |
| --- | --- | --- | --- | --- |
| 1 | Cloud setup, full | admin | `onboarding.setup_start`, then seven `onboarding.setup_answer` calls: direct, standalone, account ID, account scope, billed, existing bucket, SSE-S3 | `setup-1` "Demo billed export", outcome `aws.billed` |
| 2 | Cloud setup, in progress | admin | `onboarding.setup_start`, then answers resell and transfer | `setup-2` "Demo reseller, in progress", waiting at `aws.kind` |
| 3 | Mapping | admin, admin2 | `normalization.mapping_declare` and `mapping_adopt_propose` (admin); `mapping_adopt_approve` (admin2) | `sample-provider-01` `focus-1.2-export` revision 1 adopted |
| 4a | Connection | admin | `onboarding.connection_register` on `setup-1` | `conn-1`, account scope `111122223333`, window from the registration month |
| 4b | Export | server | Writes `hb-demo/demo-export/metadata/BILLING_PERIOD=<month>/demo-export-Manifest.json` and one `.csv.gz` data file, built in memory from the moved file with `BillingAccountId` set to `111122223333`, and the connection file in the secrets directory | Manifest `rowCount` 3 |
| 4c | Check now | admin | `onboarding.connection_check`, then `GET /api/v1/onboarding/connections/conn-1` every 200 ms, at most 150 reads | Delivery revision 1 registered by the connection, 3 rows, status `receiving_data` |
| 4d | Fallback upload, only without a reader job (always for the command line) | admin | `POST /api/v1/intake/uploads`, with the file as the raw body and the walkthrough table 4.1 row 1c fields in the query | Sealed artifact, `focus-exact` |
| 5 | Publication | admin2 | `intake.source_publish`; on the connection path admin registered the connection, so admin2 is the second person | Manifest 1 |
| 6 | Normalization run | admin | `normalization.normalization_run` | `focus-2027-01` closed, counted |
| 7 | Input review | admin, admin2 | `input.prepare` (admin), `input.confirm_publish` (admin2) | `focus-2027-01-review` eligible |
| 8 | Customer | admin | `organization.party_create`, `organization.billing_profile_create`, `relationship.attribute_account` from today (UTC) | `demo-customer`, `demo-profile`, and an attribution plan for `demo-account` |
| 9 | Attribution activation | admin2 | `relationship.activate` | **Skipped**; see section 4 |
| 10 | Charge binding | admin2, admin3 | `charge_binding.prepare` and `propose` (admin2); `approve` (admin3) | `focus-2027-01-binding` approved |
| 11 | Pricing policy | admin2, admin3 | `pricing_policy.prepare` and `propose` (admin2); `approve` (admin3) | `focus-2027-01-policy`, pass-through, FOCUS rating profile, approved |
| 12 | Run link | admin2 | `charge_link.record` | Run linked to the binding |
| 13 | Charge | admin2, admin3 | `pricing_policy.capture` (admin2); `financial_charge.request` (admin3) | `focus-2027-01-candidate` captured; `focus-2027-01-charge` pending in the approval inbox |
| 14 | Approval, with `-approve` only (the console never approves) | admin | `financial_charge.approve`, then the preview read | Approved; the preview reads `preview_not_issued` |

- **Four eyes.** The proposer and the approver of each step are different people, as in `TestDemoUsersWalkTheFocusPathWithFourEyes`.
- **Synthetic values.** The setup account ID `111122223333` goes in `values`, not in a label. Labels, customer names and account names are synthetic.
- **Date rule.** Pricing must start after the current UTC day. The built-in file is therefore moved, in memory only, to the first month that starts after today: every `T00:00:00Z` date in it moves by the same number of months, so the billing period, charge period, binding and policy dates and the IDs follow. Examples: on 2027-03-15 it loads April 2027; on 2027-01-31, February 2027; on 2027-12-10, January 2028. A file given with `-fixture` is not moved: if its month does not start after today, the loader stops before any network call and asks for a later month.
- **Account.** On the connection path every row's `BillingAccountId` becomes the setup account `111122223333`, so the binding, run and charge name that account. The upload path keeps `synthetic-account-a`.
- **Fixture values.** The loader reads the account, currency and month from the file. It also computes the stated total exactly, by summing `BilledCost` with integers. It refuses a file with more than one account, currency or month.

# 4. Gaps found (server unchanged)

- **Attribution activation.** The started API has no plan impact function (`relplans.go:82-86`), so `relationship.activate` always answers `prerequisite_failed`. The server test sets `plans.impact` directly. The loader tries the activation, then reports `skip` and leaves the plan proposed. O02 therefore shows a plan awaiting activation, not an active one.
- **One pending and one approved charge together.** Capture refuses a second live candidate for the same contract and period with `revision_conflict` (`candidatecapture.go:328-333`). One fixture month therefore gives one charge: pending by default, or approved with `-approve`.
- **Confirmed input review list.** `GET /api/v1/input-reviews` answers 403 for admin and admin2 on a demo start, because it needs `view_cost` on input authority. The B08 picker then shows its denied state, and the review must be entered by ID. This was observed, not changed.

# 5. Idempotence

Before loading, the loader checks for the run `focus-<month>` and for setups with either demo label. If any exists, it prints `stop already loaded: …` and exits 0. A second run on the same start changes nothing. To load again, start `hb-api` with a new data directory. The console job adds its own guard: after `done`, a second POST starts nothing. On the connection path the guard runs before registration, so a second run registers no second connection and writes no export; a restart on the same data directory replays the connection journal, and the load stops at `already loaded`.

# 6. Verification

Run on 2026-12-07 (macbook_pro, macOS, Go toolchain from `go.mod`):

- `go build ./...`, `go vet ./apps/api/cmd/...` and `gofmt -l apps/api/cmd/hb-demo-load`: clean.
- `go test -count=1 ./apps/api/cmd/hb-demo-load`: pass. The tests start the real server in-process on a loopback port, with a clock fixed to 2026-12-15. They run the loader over HTTP, read back the setups, the artifact, the counted run, the candidate and the pending approval, and check that a second run stops. A second test runs with `-approve` and reads the preview. Other tests cover the loopback check, the fixture parser and the date refusal. `TestSourceRules` checks the comment, line-count and import rules for this package.
- **End-to-end run.** `hb-api` was built and started on `127.0.0.1:8877`, with a fresh `-data` directory in the worktree and `-console-origin http://127.0.0.1:8831`. The loader ran every step in section 3 except step 9 (skipped) and step 14 (not requested). HTTP reads then showed two setups, the sealed artifact, run `focus-2027-01` counted, the candidate, the pending request, and the preview answering `charge_not_current` before approval. A second loader run printed `stop already loaded` and exited 0. A non-loopback `-api` was refused. The server was stopped and the data directory deleted.
- **Not run.** The console, and owner screen acceptance.

**Header action follow-up, run on 2026-12-07 (same machine):**

- `go build ./...`, `go vet ./apps/api/...` and `gofmt -l apps/api`: clean.
- `go test -count=1 ./apps/api/demoload ./apps/api/cmd/hb-demo-load`: pass.
- `go test -race -count=1 -run 'DemoLoad|DemoSignIn' ./apps/api/server`: pass, after the finish log was moved before the state change.
- Targeted server run, `go test -count=1 -timeout 25m ./apps/api/server -run 'Demo|Hold|StepUp|SourceRules|Boundary|OpenAPI|TestOnlySignInOpensSessions|TestProposalStoresCoverEveryProposingNamespace|TestOneServerClock|TestIntegrationActorsAndEffectsAreConfined|TestGrantChangesHaveFixedCallSites|TestTestWorldsCloseTheirFiles|PostRoutes'`: pass. The new tests cover the demo-only gate (404 on a sample start without demo grants and on a `none` start), session, CSRF, client header and administrator checks, a load to `done` with the setups and the candidate in place, a second POST that starts nothing, and no password, cookie or CSRF token in the job output or the logs.
- Console, from `apps/console` after `npm ci --ignore-scripts`: `npx tsc --noEmit` clean; `npm test` 2082 tests, 2077 pass, 0 fail, 5 skipped. The new `demo-load.test.ts` covers the parser and the call; `demo-data-render.test.tsx` covers the idle, running, done, failed and unreachable states in en, ko and ar.
- **Security review correction (2026-12-07).** The independent review of `28f651cc..8bed5aa1` passed with conditions. The correction does four things. The header hides the action on any non-view first answer, including 401, 403 and 404. A retry that finds a partial earlier load ends `failed`. The built-in file moves to the first month after today. Starting a run is ordered against `Close`, and the start log names the user. Checks run: `go test -race -count=1 -run 'DemoLoad|DemoSignIn|PostRoutesAreClassified|HoldTableIsExplicitAndComplete' ./apps/api/server` passed. `go test ./apps/api/demoload ./apps/api/cmd/hb-demo-load` passed, with month-shift cases for mid-month, the last day of a month and the December-to-January rollover. `npx tsc --noEmit` was clean. `npm test` ran 2083 tests: 2078 passed, 0 failed, 5 skipped.
- **Not run.** A rendered browser check of the header at desktop and mobile widths, Korean and Arabic native review of the new copy, and owner screen acceptance.

**Connection path, HYB-480 step 1f (2026-12-07, same machine).** Verification is recorded in [step1f.md](../HYB-480/step1f.md) section 6.

# 7. Removals

None.
