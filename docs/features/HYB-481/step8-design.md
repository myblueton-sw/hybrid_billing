---
type: Design
title: HYB-481 step 8, demo user grants for the first goal path
description: Inventories which sample user can run each command of the first-goal path from FOCUS upload to charge approval, and designs a sample-only start step that provisions the missing capabilities through the existing two-person commands, so one person can walk the path by switching between the sample users without weakening any four-eyes rule.
status: stable
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, demo, permissions, sample-seed]
sources:
  - resource: step3-design.md
  - resource: step5a-design.md
  - resource: design.md
---

# 1. Facts

Read on 2026-12-06 in `/private/tmp/hyb4818` (main `453fbb0c`), rebased on main `78f2d004`, which adds the step 6 preview and the step 5b-2 billing setup screens.

- **How the sample start seeds users.** `Start` with `Seed == SeedSample` (`apps/api/server/seed.go:98-136`) creates `sample-admin`, `sample-admin-2` and `sample-admin-3` as accepted administrators and invites `sample-member` as a member. `hb-api` uses the sample seed by default (`apps/api/cmd/hb-api/main.go:37`).
- **How sample users get passwords.** No password is stored. `seedLinks` (`seed.go:223-234`) writes one single-use set-password link per login to `activation.txt` in the data directory. The member's invitation is accepted only when that link is redeemed, so the member is not an effective workspace member during the start.
- **Seeded rights.** Direct gate grants per user, written through fixed call sites (`seed.go`, `intakecmds.go`, `normalizecmds.go`, `reconcilecmds.go`, `fxcommands.go`, `candidateseed.go`, `approvalseed.go`, ...). Approval administrators are `sample-admin` and `sample-admin-2` (`approvalseed.go:89`).
- **Capability registries.** Input authority, pricing authority and the financial request and decision permissions exist only on a sample start (`grantauthority.go:31-33`). Their grants are made only by an approved two-person proposal (console ceiling, then a human grant under it) and are applied at `grantauthorityfacts.go:123-145`. A grant lasts at most 24 hours (`server.go:469-498`). The sample seed provisions none of them; tests provision them in helpers such as `provisionInputCapability`, `provisionPricingCapability` and `chargeWorld`.
- **The charge stage policy.** The seeded charge policy (revision 1) requires only `input` and `result` evidence. A FOCUS (v10) candidate needs revision 2 with `attribution,input,mapping,result,rule`; otherwise `financial_charge.request` answers `prerequisite_failed` (`step5a-design.md`, section 4).

## Inventory on main, sample start

| # | Path step | Command or read | Right needed | Who holds it today |
| --- | --- | --- | --- | --- |
| 0 | FOCUS mapping declare, adoption proposal | `normalization.mapping_declare`, `normalization.mapping_adopt_propose` | `declare_mappings`, `adopt_mappings` | admin, admin2 |
| 0 | Adoption approval (another person) | `normalization.mapping_adopt_approve` | `adopt_mappings` | admin, admin2 |
| 1 | FOCUS upload | `POST /api/v1/intake/uploads` | `import_sources` | admin, admin2 |
| 1 | Publication | `intake.publish` | `publish_inputs` | admin, admin2 |
| 2 | Counted normalize run | `normalization.run` | `run_normalization` | admin, admin2 |
| 3 | Prepare | `input.prepare` | `run_reconciliation` | admin, admin2 |
| 3 | Confirm (not the preparer) | `input.confirm_publish` | `confirm_input` on `synthetic_input_evidence` (input authority) | **nobody** |
| 4 | Customer, profile, attribution | `organization.party_create`, `organization.billing_profile_create`, `relationship.attribute_account` | `administer_installation` | admin, admin2, admin3 |
| 4 | Activation (not the proposer) | `relationship.activate` | `administer_installation` | admin, admin2, admin3 |
| 5 | Policy and binding prepare and propose | `pricing_policy.prepare`, `.propose`, `charge_binding.prepare`, `.propose` | `view_cost` on pricing evidence, `propose_pricing_policy` | **nobody** |
| 5 | Policy and binding approval (not the proposer) | `pricing_policy.approve`, `charge_binding.approve` | `approve_pricing_policy` | **nobody** |
| 5 | Link the run | `charge_link.record` | `use_pricing_policy` | **nobody** |
| 6 | Capture | `pricing_policy.capture` | `use_pricing_policy` | **nobody** |
| 7 | Request | `financial_charge.request` | `request_approval` on `charge_approval` and a charge policy covering v10 evidence | **nobody**; policy revision 1 refuses v10 |
| 7 | Approval (not the author or requester) | `financial_charge.approve` | `approve` on `charge_approval`, an approval limit, approval administrator | **nobody** |
| 5 | Billing setup screen (step 5b-2) | `pricing_template.*`, `pricing_policy.*`, `charge_binding.*` including `.inspect`, `charge_link.record` | the pricing rights above; `.inspect` needs `view_cost` on pricing evidence | **nobody** |
| 8 | Preview | `GET /api/v1/financial-charges/{id}/preview` | `view` on `approval_review` field `approval_evidence` and `view_cost` on `charge_candidate` | admin, admin2, admin3 |
| 9 | FX records | FX reads | the FX rights | admin, admin2 |

The preview needs both the approval read right and the candidate `view_cost` right (`financialpreview.go:131`); the sample seed already gives both to the three administrators (`approvalseed.go`, `candidateseed.go`). The billing setup screen calls `pricing_template.*` and the `.inspect` reads, which use the same pricing capabilities (`pricingtemplatecommands.go:169`).

# 2. Decision

## A demo flag, sample only

- `Config.DemoGrants` (`server.go`). `New` refuses it with `ErrConfig` unless `Seed == SeedSample`.
- `hb-api` sets it exactly when the seed is `sample`, as it already does for `ReconcileSample` (`main.go:76`). A start with `-seed none` never sets it.
- The step `demo-grants` (`seed.go`) is inside the sample branch of `Start`, after the approval seed and before the password links. `seedDemoGrants` (`demogrants.go`) also returns at once unless the seed is sample and the flag is set.
- The flag defaults to off in `Config`, so tests that build a sample server directly keep today's sample state.

## Reuse the existing users and commands

- **No new users and no new secrets.** The demo uses the four sample logins, whose passwords the owner sets through the existing single-use links in `activation.txt`.
- **The member is not used.** `seedMember` only invites it, and nothing accepts the invitation during the start, so the grant authorities refuse it as a recipient (observed: `input_authority.propose_human` answered `permission_denied`). Its roles go to `sample-admin-2`.
- **Every capability goes through the real two-person commands.** `demoRun` opens a real console session for the acting login (`openSession`, as sign-in does) and runs the command through `execute`, the same function the HTTP handler uses. It therefore passes the same session, trust-hold, step-up, command permission, financial boundary and registry checks as a console call. The session is dropped afterwards without an access-history entry (`rollbackOpened`). The proposer and the approver of each proposal are always different people, and for each human grant the approver is not its recipient. This holds per grant, not per person: `sample-admin-2` approves the capability ceilings and later receives human grants under some of them, and `sample-admin-3` approves those grants.
- **Locking.** `execute` no longer takes the domain lock itself; the two HTTP callers use `lockedExecute`, which takes the lock and calls `execute`. The seed already holds the lock inside `Change`. `commands.Execute` stays in `execute` only (`TestSourceStepUpRules`). Only CSRF is not exercised, because it belongs to the HTTP request.
- **No new grant call site.** The grants come from `grantauthorityfacts.go Apply AddGrant`, already in `TestGrantChangesHaveFixedCallSites`. The grant guard list is unchanged. The session guard `TestOnlySignInOpensSessions` was missed here and is corrected by HYB-482: `demogrants.go` may open exactly one session. `demoRun` checks the sample seed and demo grants before `openSession` and defers `rollbackOpened`, and the guard pins the call sites of `demoRun` and `demoTwoPerson` (demogrants.go only) and `seedDemoGrants` (seed.go only).
- **One module call.** No command adds an approval administrator, so `seedApprovals` adds `sample-admin-3` through `approvals.Propose` by `sample-admin` and `approvals.Confirm` by `sample-admin-2`, only when `DemoGrants` is set. It sits in `seedApprovals` because `TestIntegrationActorsAndEffectsAreConfined` allows `approvals.Confirm` only there; the guard is unchanged.

## What is provisioned

| Capability | Recipient | Proposer | Approver |
| --- | --- | --- | --- |
| Input confirm (ceiling, then grant) | sample-admin-2 | sample-admin | sample-admin-2 (ceiling), sample-admin-3 (grant) |
| Pricing inspect, propose, use | sample-admin-2 | sample-admin | sample-admin-2 (ceiling), sample-admin-3 (grant) |
| Pricing inspect (to read proposals on the approval screens), pricing approve | sample-admin-3 | sample-admin | sample-admin-2 |
| Charge request permission | sample-admin-3 | sample-admin | sample-admin-2 |
| Approval administrator | sample-admin-3 | sample-admin | sample-admin-2 |
| Charge policy revision 2 (`attribution,input,mapping,result,rule`, one approval, 24 hours) | stage `charge` | sample-admin | sample-admin-2 |
| Charge decision permission | sample-admin | sample-admin-2 | sample-admin-3 |
| Charge approval limit, 10000 USD, one day | sample-admin | sample-admin-2 | sample-admin-3 |

- Grants run from the start time for 24 hours, the registries' maximum. Restarting the sample server provisions them again.
- If any provisioning command is refused, the start fails (`errDemoGrant`), like any other seed step.
- When provisioning succeeds, the start logs one line, `demo grants active for sample users` with `hours=24`, through the server logger. It names no user, login or secret.
- **Decision (root, 2026-12-06):** the demo approval limit is 10000 USD, on sample starts only.

## Who does what on screens

| # | Step | Login |
| --- | --- | --- |
| 0 | Declare the FOCUS mapping and propose its adoption | admin@example.invalid |
| 0 | Approve the adoption | admin2@example.invalid |
| 1 | Upload the FOCUS file | admin@example.invalid |
| 1 | Publish it | admin2@example.invalid |
| 2 | Run the counted normalization | admin@example.invalid |
| 3 | `input.prepare` | admin@example.invalid |
| 3 | Confirm the input review | admin2@example.invalid |
| 4 | Create the customer and billing profile, attribute the account (O01) | admin@example.invalid |
| 4 | Activate the attribution (O02) | admin2@example.invalid |
| 5 | Prepare and propose the pricing policy and the charge binding | admin2@example.invalid |
| 5 | Approve the pricing policy and the charge binding | admin3@example.invalid |
| 5 | Link the run to the binding | admin2@example.invalid |
| 6 | Capture the candidate | admin2@example.invalid |
| 7 | Request charge approval | admin3@example.invalid |
| 7 | Approve the charge | admin@example.invalid |
| 8 | Preview before issuance | any of the three administrators |
| 9 | FX records | admin@example.invalid or admin2@example.invalid |

The four-eyes points stay with different people: preparer and confirmer, attribution proposer and activator, pricing proposer and approver, binding proposer and approver, and candidate author, requester and charge approver.

# 3. Production protection

- `-seed none` never sets the flag, and `New` refuses the flag without the sample seed.
- The step is only in the sample branch of `Start`, and `seedDemoGrants` checks both the seed and the flag.
- The grant authorities themselves exist only on a sample start.
- Nothing is weakened: no command, permission, registry rule or guard changes. The domain lock moved from `execute` into `lockedExecute` for its two callers without a change in behavior.

# 4. Tests

`apps/api/server/demogrants_test.go`:

- `TestDemoUsersHoldExactlyTheirPathRights`: for each login, the demo rights it holds equal the table, the administrators keep the base rights the path needs, the three administrators hold both preview rights, and the approval administrators are the three administrators.
- `TestASampleStartWithoutDemoGrantsHoldsNoneOfThem`: the default sample start (flag off) gives no demo right to anyone, keeps two approval administrators and the existing seed revision count.
- `TestANonSampleStartProvisionsNoDemoGrants`: `New` refuses the flag with `-seed none`; on a `none` start, forcing the flag and running the step adds no grant.
- `TestDemoUsersWalkTheFocusPathWithFourEyes`: the FOCUS fixture walks steps 0 to 8 with only the demo users, and each four-eyes point refuses the same person. Approval and preview are checked for admission only (open items).
- `TestDemoProvisioningKeepsFourEyes`: the provisioning helper refuses a proposer approving their own ceiling or decision permission.
- `TestARestartWithDemoGrantsProvisionsTheSameRightsAgain`: after the clock passes the 24-hour validity, a restart on the same data directory provisions the grants again, every login holds the same rights, and the start logs the demo line once without any login.

## Hand mutants

Eleven mutants of the sample-only gate and the provisioning checks, each restored. Nine are killed: the `New` check, the seed check, the flag check, an always-running step, a removed step, a missing approval administrator, an approval administrator added on every sample start, the pricing approver without inspect, and M6 and M7 together.

Two survive alone:

- **M6** removes the check that the deciding command left the record `applied` or `confirmed` (`demoTwoPerson`).
- **M7** removes the check that a provisioning command returned no refusal (`demoRun`).

Each survives alone because the other catches the faults the tests produce. Under M6, a refused self-approval still fails at the refusal check in `demoRun`. Under M7, a refused command returns no state, so the state check in `demoTwoPerson` rejects it. With both removed, `TestDemoProvisioningKeepsFourEyes` fails. Both checks are kept as layered fail-closed checks.

# 5. Open items

- **FOCUS charge approval stops at sealing, so the preview of a FOCUS charge is unavailable.** Approving a FOCUS (v10) charge passes the permission boundary but answers `evidence_stale`: sealing reads synthetic source packets only (`preservationseal.go:56`, `p.charges.sources`), and FOCUS runs have none. The preview of the pending request then answers `prerequisite_failed charge_not_current`. Both are product gaps outside step 8, not grants; the walk test checks only that the approver and preview readers are admitted.
- **Member login.** It holds no demo right; making it a demo actor would need its invitation accepted during the start.
- **Console hint.** No console change was made. The who-does-what table lives here.
