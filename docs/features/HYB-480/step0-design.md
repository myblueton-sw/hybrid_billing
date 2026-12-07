---
type: Design
title: HYB-480 step 0, path rights on a non-sample installation
description: Records what the FOCUS path needs from rights on a --seed none installation, gives the first administrator the intake and normalize path rights at activation, and records with evidence why a second person cannot yet receive intake, normalize or input review rights through four-eyes flows, with the options for the owner and root.
status: draft
ticket: HYB-480
updated: 2026-12-06
tags: [HYB-480, permissions, bootstrap, intake, normalize, input-review]
sources:
  - resource: design.md
---

# HYB-480 step 0: path rights on a non-sample installation

Parent design: [design.md](design.md), section 6 step 0. Read on `b6e89016`. Line numbers for changed files refer to branch `feat/HYB-480-step0`.

# 1. Facts

## 1.1 Activation

- Activation bootstraps the first administrator and then grants installation, trust, bulk and integration rights to `s.bootUser` (`apps/api/server/signin.go:511-529`). On `--seed none` the user is `EmptyAdmin` in `EmptyWorkspace` (`seed.go:20`, `:29`, `:89`).
- Under the sample seed the bootstrap happens in the seed steps, not in `activate` (`seed.go:99-102`), so `activate` runs only on a non-sample installation.
- `grantIntake` and `grantNormalize` write, per right, one console-client grant (`intake-<right>-console`, conflict tolerated) and one person grant (`intake-<right>-<user>`), installation kind, whole workspace, 30 days (`intakecmds.go:447-466`, `normalizecmds.go:531-551`, `directory.go:12`). Before this step only the sample seed called them, with every intake and normalize right (`intakecmds.go:469`, `normalizecmds.go:553`).
- `TestGrantChangesHaveFixedCallSites` names `intakecmds.go grantIntake AddGrant` and `normalizecmds.go grantNormalize AddGrant` as allowed sites (`revocations_test.go:153-154`). Calling these functions from `activate` adds no site.

## 1.2 Access requests cannot carry the path rights

- All intake and normalize rights are installation actions (`modules/auth/types.go:212-227`).
- An access request needs a console ceiling that is **not** an installation action (`accessrequests.go:92`); the ceiling read (`access.go:114`) and the grant lookup (`access.go:237`) exclude them as well, and an installation grant is protected from request revocation (`ledger.go:138-139`).
- The proposer must already hold the right and must not be the subject (`accessrequests.go:267`). The approver must differ from both proposer and subject (`modules/accesschange/requests.go:207-210`) and must hold `administer_installation` (`accessrequests.go:58-72`). Every `access.*` command needs `administer_installation` (`access.go:277`).
- No route gives a second person `administer_installation` on a non-sample installation: `grantInstallation` is called only from the sample seed and activation (`seed.go:252`, `signin.go:516`).
- Consequence: an add request needs three people, two of whom hold `administer_installation`; a non-sample installation has one such person, so no access request of any kind can be approved there. Probe on `SeedNone` (this branch): the first administrator asking for `import_sources` for the second answers `422 invalid_request [action]`; the second administrator asking answers `403 permission_denied`.

## 1.3 Input review

- `input.prepare` needs `run_reconciliation` (`inputreviewcommands.go:188`), granted only by `grantReconcile` from the sample seed (`reconcilecmds.go:215`, `:233`). It is not in the parent design's step 0 table.
- `input.confirm_publish` needs `confirm_input` on the input authority resource (`inputreviewcommands.go:178`), granted only through the input authority grant flow.
- The input authority and the other grant authorities are constructed only under the sample seed (`server.go:469-470`). On `SeedNone` every `input_authority.*` command answers `501 unsupported_capability`, and `TestInputAuthorityHTTPUnseededUnsupported` (`inputauthority_http_edges_test.go:116`) guards exactly that.
- Even where it exists, a human grant needs a proposer, an approver and a recipient who are three different people, and both governors must hold `administer_installation` (`grantauthorityfacts.go:16-40`, `modules/inputauthority/registry_test.go:120`).

## 1.4 Uploads

- With no scanner, a non-sample installation refuses every file `scan_not_run` (`intakesettings.go:77-84`). The parent design leaves this to step 1 (Q2, section 5.8). An upload on `SeedNone` is therefore not reachable in step 0 even with rights.

# 2. Decision for this branch

Built (allowed files only):

- **Activation path rights.** `activate` also calls `grantIntake` with `import_sources`, `verify_extractions`, `publish_inputs` and `grantNormalize` with `declare_mappings`, `adopt_mappings`, `run_normalization` for `s.bootUser`, logging and continuing on failure exactly like the existing installation grants (`signin.go:530-535`). Least privilege: `retire_sources`, `replace_normalized_runs` and `administer_source_roles` are not granted (`intakecmds.go:445`, `normalizecmds.go:529`).
- **Rights as a parameter.** `grantIntake` and `grantNormalize` take the right list; the sample seed passes the full lists it used before, so sample grant IDs, terms and validity are unchanged (`intakecmds.go:447`, `:469`, `normalizecmds.go:531`, `:553`).
- **Fault point.** `grantNormalize` gains the `normalize-grant` fault, matching `intake-grant`, so a failed activation grant is testable (`normalizecmds.go:532-534`).

Not built, stopped for a decision (each needs files outside the allowed list or a change to a guard):

| Need | Blocker | Options |
| --- | --- | --- |
| Second person receives intake and normalize rights | 1.2: installation actions are excluded from requests in `access.go` and `ledger.go`, and a request needs two `administer_installation` holders plus the subject | (a) a ticketed command that grants path rights to a named administrator, proposed by one holder and approved by another, with its own Hold row; (b) admit a fixed list of path rights into access requests, changing `access.go`, `ledger.go` revocation protection and the request basis; (c) give invited administrators `administer_installation` through a two-person command, then reuse (a) or (b) |
| Second `administer_installation` holder | 1.2: none exists on `--seed none` | needed by every option above and by 1.3 |
| Input review prepare | 1.3: `run_reconciliation` is sample-only | add to the activation set (reconcile files) or to option (a) |
| Input review confirm | 1.3: input authority absent on non-sample; three people needed | construct the authority on non-sample (`server.go`) and replace the guard test with a non-sample test; owner path needs at least three people |
| Upload on non-sample | 1.4 | parent design step 1, Q2 |

The owner path in the parent design (two people: A uploads, B publishes; A declares, B adopts; A prepares, B confirms) cannot be reached with two people under the current four-eyes rules: granting B anything needs an approver other than A and B.

# 3. Tests

`apps/api/server/bootstraprights_test.go`:

- `TestSeedNoneActivationGrantsTheFOCUSPathRightsToTheFirstAdministrator`: exactly 12 path grants, console and person, installation kind, `EmptyWorkspace`, full scope, 30 days; no `retire_sources`, `replace_normalized_runs` or `administer_source_roles`; the ungranted second administrator is refused declare, upload and adoption approval; the first declares and proposes adoption, and approving the own proposal is `self_approval_denied`.
- `TestSeedNonePathRightsAreNotRequestable`: for each path right, requests by the first administrator for the second or for itself are `invalid_request`, the second's own request is `permission_denied`, and no grant changes.
- `TestSeedNonePathGrantFaultsAreLoggedAndIndependent`: a failed intake or normalize grant is logged, activation still completes, and the other set is still granted.
- `TestSampleSeedIntakeAndNormalizeGrantsAreUnchanged`: the sample seed still writes every intake and normalize right for console, `sample-admin` and `sample-admin-2`, and no activation grant.

Not tested, because unreachable on `SeedNone` (section 2): the end-to-end owner path, a self-approved access request, and an uploader publishing an own upload. The last two remain covered under the sample seed (`TestMappingCommandsNeedTheirRightsAndTwoPeople`, intake publish tests).

# 4. Review

Permission change. The independent design review required by `.agents/rules/design-first.md` was not held before this code; root delegated design and implementation together. This is a departure and is recorded as such; the security and tenant review of this branch and of section 2's options is still required.
