---
type: Design
title: HYB-484 demo data preload for screen review
description: Adds hb-demo-load, a standard-library Go command that signs in the three demo administrators of a running local sample start and drives the public API through cloud setup, FOCUS ingestion, customer setup, pricing and a charge awaiting approval, so every service screen can be reviewed with real records.
status: draft
ticket: HYB-484
updated: 2026-12-07
tags: [HYB-484, demo, seed, screen-review]
sources:
  - resource: ../../../apps/api/cmd/hb-demo-load/main.go
  - resource: ../../../apps/api/cmd/hb-demo-load/client.go
  - resource: ../../../apps/api/cmd/hb-demo-load/steps.go
  - resource: ../../../apps/api/cmd/hb-demo-load/flow.go
  - resource: ../../../apps/api/cmd/hb-demo-load/charge.go
  - resource: ../../../apps/api/cmd/hb-demo-load/main_test.go
  - resource: ../../../apps/api/server/demosignin.go
  - resource: ../../../apps/api/server/relplans.go
  - resource: ../../../apps/api/server/candidatecapture.go
  - resource: ../HYB-483/design.md
  - resource: ../HYB-481/demo-walkthrough.md
---

# HYB-484 demo data preload

**Owner request (2026-12-07).** A running local demo should look as if a cloud were connected and data flowed, so every service screen can be reviewed with records in `sample-workspace`. The records must come from the public API with real sessions and real commands. Hard-coded screen data and server shortcuts are not allowed.

# 1. Command

```sh
go run ./apps/api/cmd/hb-demo-load -api http://127.0.0.1:8820
```

Run it from the repository root against a running `hb-api` sample start (HYB-481 walkthrough section 2).

| Flag | Default | Meaning |
| --- | --- | --- |
| `-api` | `http://127.0.0.1:8820` | API address. Only `http` with a loopback host is accepted. |
| `-fixture` | `tests/fixtures/focus/demo-1.2-2027-01.csv` | FOCUS 1.2 file with one account, one currency and one billing month. |
| `-origin` | empty | Console origin the API allows. When empty, the loader tries `127.0.0.1:8831`, then the default Vite origins, until the API accepts one. |
| `-approve` | off | Approve the charge as admin, so the pre-issuance preview opens. |

- **Runtime.** Go only. The command uses the standard library and runs on any OS that runs `hb-api`.
- **Output.** One line per step. Each line starts with `ok`, `skip`, `stop` or `done`. It never prints passwords, cookies or CSRF tokens.
- **Exit status.** 0 when loaded or already loaded; 1 with a message when a step fails.

# 2. Sign-in

1. `GET /api/v1/auth/demo` returns the workspace and the per-start passwords (HYB-483).
2. For each of `admin`, `admin2` and `admin3`, the loader calls `GET /api/v1/auth/csrf`, then `POST /api/v1/auth/login`. It keeps a separate cookie jar and CSRF token per user.
3. Before each command, it reads the current revision from `GET /api/v1/identity/users`. If a command answers `revision_conflict`, it reads the revision again and retries at most twice, with a new idempotency key each time.
4. If a command answers `reauthentication_required`, the loader calls `POST /api/v1/me/reauthenticate` with the same demo password and sends the command once more.

# 3. Steps

IDs are derived from the fixture month, for example `focus-2027-01`.

| # | Step | User | Commands | Result |
| --- | --- | --- | --- | --- |
| 1 | Cloud setup, full | admin | `onboarding.setup_start`, then seven `onboarding.setup_answer` calls: direct, standalone, account ID, account scope, billed, existing bucket, SSE-S3 | `setup-1` "Demo billed export", outcome `aws.billed` |
| 2 | Cloud setup, in progress | admin | `onboarding.setup_start`, then answers resell and transfer | `setup-2` "Demo reseller, in progress", waiting at `aws.kind` |
| 3 | Mapping | admin, admin2 | `normalization.mapping_declare` and `mapping_adopt_propose` (admin); `mapping_adopt_approve` (admin2) | `sample-provider-01` `focus-1.2-export` revision 1 adopted |
| 4 | Upload | admin | `POST /api/v1/intake/uploads`, with the file as the raw body and the walkthrough table 4.1 row 1c fields in the query | Sealed artifact, `focus-exact` |
| 5 | Publication | admin2 | `intake.source_publish` | Manifest 1 |
| 6 | Normalization run | admin | `normalization.normalization_run` | `focus-2027-01` closed, counted |
| 7 | Input review | admin, admin2 | `input.prepare` (admin), `input.confirm_publish` (admin2) | `focus-2027-01-review` eligible |
| 8 | Customer | admin | `organization.party_create`, `organization.billing_profile_create`, `relationship.attribute_account` from today (UTC) | `demo-customer`, `demo-profile`, and an attribution plan for `demo-account` |
| 9 | Attribution activation | admin2 | `relationship.activate` | **Skipped**; see section 4 |
| 10 | Charge binding | admin2, admin3 | `charge_binding.prepare` and `propose` (admin2); `approve` (admin3) | `focus-2027-01-binding` approved |
| 11 | Pricing policy | admin2, admin3 | `pricing_policy.prepare` and `propose` (admin2); `approve` (admin3) | `focus-2027-01-policy`, pass-through, FOCUS rating profile, approved |
| 12 | Run link | admin2 | `charge_link.record` | Run linked to the binding |
| 13 | Charge | admin2, admin3 | `pricing_policy.capture` (admin2); `financial_charge.request` (admin3) | `focus-2027-01-candidate` captured; `focus-2027-01-charge` pending in the approval inbox |
| 14 | Approval, with `-approve` only | admin | `financial_charge.approve`, then the preview read | Approved; the preview reads `preview_not_issued` |

- **Four eyes.** The proposer and the approver of each step are different people, as in `TestDemoUsersWalkTheFocusPathWithFourEyes`.
- **Synthetic values.** The setup account ID `111122223333` goes in `values`, not in a label. Labels, customer names and account names are synthetic.
- **Date rule.** The fixture month must start after today (UTC), because pricing starts after the current day. For the January 2027 file, that means 2026-12-31 or earlier. Otherwise the loader stops before any network call and tells you to shift the dates in a copy of the file.
- **Fixture values.** The loader reads the account, currency and month from the file. It also computes the stated total exactly, by summing `BilledCost` with integers. It refuses a file with more than one account, currency or month.

# 4. Gaps found (server unchanged)

- **Attribution activation.** The started API has no plan impact function (`relplans.go:82-86`), so `relationship.activate` always answers `prerequisite_failed`. The server test sets `plans.impact` directly. The loader tries the activation, then reports `skip` and leaves the plan proposed. O02 therefore shows a plan awaiting activation, not an active one.
- **One pending and one approved charge together.** Capture refuses a second live candidate for the same contract and period with `revision_conflict` (`candidatecapture.go:328-333`). One fixture month therefore gives one charge: pending by default, or approved with `-approve`.
- **Confirmed input review list.** `GET /api/v1/input-reviews` answers 403 for admin and admin2 on a demo start, because it needs `view_cost` on input authority. The B08 picker then shows its denied state, and the review must be entered by ID. This was observed, not changed.

# 5. Idempotence

Before loading, the loader checks for the run `focus-<month>` and for setups with either demo label. If any exists, it prints `stop already loaded: …` and exits 0. A second run on the same start changes nothing. To load again, start `hb-api` with a new data directory.

# 6. Verification

Run on 2026-12-07 (macbook_pro, macOS, Go toolchain from `go.mod`):

- `go build ./...`, `go vet ./apps/api/cmd/...` and `gofmt -l apps/api/cmd/hb-demo-load`: clean.
- `go test -count=1 ./apps/api/cmd/hb-demo-load`: pass. The tests start the real server in-process on a loopback port, with a clock fixed to 2026-12-15. They run the loader over HTTP, read back the setups, the artifact, the counted run, the candidate and the pending approval, and check that a second run stops. A second test runs with `-approve` and reads the preview. Other tests cover the loopback check, the fixture parser and the date refusal. `TestSourceRules` checks the comment, line-count and import rules for this package.
- **End-to-end run.** `hb-api` was built and started on `127.0.0.1:8877`, with a fresh `-data` directory in the worktree and `-console-origin http://127.0.0.1:8831`. The loader ran every step in section 3 except step 9 (skipped) and step 14 (not requested). HTTP reads then showed two setups, the sealed artifact, run `focus-2027-01` counted, the candidate, the pending request, and the preview answering `charge_not_current` before approval. A second loader run printed `stop already loaded` and exited 0. A non-loopback `-api` was refused. The server was stopped and the data directory deleted.
- **Not run.** The console, and owner screen acceptance.

# 7. Removals

None.
