---
type: Design
title: HYB-480 step 0, path rights on a non-sample installation
description: Designs option (a) for HYB-480 step 0, so that the FOCUS owner path is reachable on a --seed none installation through four-eyes flows. It covers a one-time second-governor bootstrap, a two-person path-rights grant authority, input authority on non-sample installations, Hold rows, faults, tests and acceptance criteria.
status: draft
ticket: HYB-480
updated: 2026-12-06
tags: [HYB-480, permissions, bootstrap, intake, normalize, input-review]
sources:
  - resource: design.md
---

# HYB-480 step 0: path rights on a non-sample installation

Parent design: [design.md](design.md), section 6 step 0. Read on `b6e89016`. Line numbers for changed files refer to branch `feat/HYB-480-step0` at `3dab0704`. Root chose option (a) on 2026-12-06 ([design.md](design.md) section 7.2). Sections 2 onward are the design for independent security and tenant review; no code beyond `3dab0704` is written before that review passes.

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

- A test can replace the checker's scanner through `s.chargeProducer.files` (`approvalnormalized.go:97`, built in `candidateseed.go:22-30`), without any production setting. Production admission of unscanned files stays in step 1.

## 1.5 Mechanisms this design reuses

- **Grant authority framework.** `serverGrantAuthority` wraps the generic two-person registry (`modules/internal/grantauthority/registry.go`). A domain declares a version, a grant prefix and a fixed capability list (`modules/pricingauthority/registry.go:8-9`). The registry refuses a recipient who proposes their own human grant (`registry.go:92`), and refuses an approver who is the proposer or the recipient (`registry.go:192`, `:291`). The validity limit is `MaxGrantValidity` (`shape.go:61`). Both governors must hold `administer_installation` (`grantauthority.go:77-90`, `grantauthorityfacts.go:16-40`). A human grant must sit inside an applied console ceiling of the same capability (`grantauthorityfacts.go:43-97`). The grant is written at the already allowed site `grantauthorityfacts.go Apply AddGrant` (`grantauthorityfacts.go:121-140`, `revocations_test.go:136`), with faults `<prefix>before-grant`, `after-grant` and `lookup`.
- **Sample-only construction.** `newServerGrantAuthority` refuses every domain unless `Seed == SeedSample` (`grantauthority.go:31-33`), and `server.go:469-500` constructs all domains only under the sample seed.
- **Commands.** `grantAuthorityDefinitions` maps a domain to a namespace with `propose_console`, `propose_human`, `approve`, `reject`, `withdraw` and `inspect`, all under `administer_installation` (`inputauthoritycommands.go:131-177`).
- **One-person reduction.** `access.revoke_delegation` lets one administrator end access directly through `s.changes.Revoke`. Accesschange then numbers, ledgers and replays the revocation (`revocations.go:136-151`, `access.go:279`). Grants are ended at the allowed site `revocations.go grantEffects RevokeGrant` (`revocations.go:118-119`).
- **Increase ledger pattern.** An identity increase commits `increase_intent`, applies the change, then commits `increase_confirmed` or `increase_aborted` (`increases.go:58`, `modules/decisionledger/identity.go:13-29`, `:86-93`). Replay ignores an intent that was not confirmed (`identityledger.go:78-81`). The accepted `Increase` values are a closed list (`identity.go:86-90`).
- **Hold table.** Each mutating command has a row: an increase is refused during a trust hold, and a reduction or a withdrawal is allowed (`trusthold.go:35`, `:146-150`, `:174-179`). Reads are allowed by name (`trusthold.go:473-489`).
- **Proposal stores.** Every namespace with propose, request or withdraw verbs must be listed in a proposal store (`bulk_cover_test.go:177-196`, `inputauthorityimpact.go:18`).
- **Gate.** An installation action needs an active human subject with a direct grant plus a console-client grant of the same action (`modules/auth/decide.go:258-266`). The member's role is not checked.
- **Process memory.** Grants, identities and authority registries live in process memory. A restart wipes identities and grants, and re-arms activation through a new link in the `--data` activation file (`seed.go:82-95`, `iam01_test.go:257-273`). Only the decision ledger persists in `--data` (`modules/decisionledger/types.go:19`). This applies to every existing grant and is not changed here.
- **Command lock.** Every command runs under the server's domain write lock (`commands.go:224-228`).

# 2. Overview of option (a)

The design has four parts. Each part uses existing mechanisms where they exist:

1. **Activation (kept from `3dab0704`, extended).** The first administrator A keeps the intake and normalize path rights and also receives `run_reconciliation`, so that A can prepare the input review (2.1).
2. **Second governor (section 3).** A one-time, in-band nomination by the sole governor and acceptance by an invited administrator gives exactly one more person `administer_installation`.
3. **Path rights authority (section 4).** A new grant-authority domain `path_authority` grants a fixed list of seven path rights to a named person. It needs two governors who differ from each other and from the recipient. Grants last at most 30 days. One governor can revoke any of them, and the recipient can revoke their own human grant. Revoking a ceiling also ends every human grant under it.
4. **Input authority on non-sample installations (section 5).** Only `input_authority` and `path_authority` are constructed on non-sample installations. Every other grant authority stays sample-only.

## 2.1 Activation set

| Set | Rights | Where |
| --- | --- | --- |
| Intake (kept) | `import_sources`, `verify_extractions`, `publish_inputs` | `intakecmds.go:445` |
| Normalize (kept) | `declare_mappings`, `adopt_mappings`, `run_normalization` | `normalizecmds.go:529` |
| Reconcile (new) | `run_reconciliation` | `reconcilecmds.go`: `grantReconcile(user, rights, now)`, with the sample seed passing `gate.ReconcileRights()` unchanged; fault `reconcile-grant` |

Reason for the extension: A can receive a path right later only from two governors other than A. A minimal installation has one other governor (section 6), so A must hold the preparing right from activation. `explain_differences` and `approve_reconciliation_changes` are not granted.

# 3. Second governor (bootstrap gap)

## 3.1 Candidates

| | C1: in-band nomination and acceptance | C2: operator co-governor link |
| --- | --- | --- |
| Route | The sole governor A nominates an invited, active, human administrator-role member G with `governor_bootstrap.nominate`. G accepts from G's own signed-in session with `governor_bootstrap.accept`. | At start, the operator asks for a second one-time link in the `--data` activation file (`seed.go:82-95`). G redeems it like the first activation. |
| Trust root | Two different signed-in humans in the boundary: A's session plus G's own session, password, step-up and MFA where the policy has it (`stepup.go:44`, `:62-80`). Across restarts the bound rests on `--data` access like activation, because a restart re-arms activation (C3). | Filesystem access to `--data`, the same root as the first activation |
| Visibility | Console, command log, decision ledger | Start log only. The file is outside the console. |
| New surface | 3 commands, 1 proposal store, 3 Hold rows, 1 ledger `Increase` value | A start flag, file lifecycle, link purpose and platform-specific file handling (`.agents/rules/platform-independence.md`) |
| Bound over time | Once per activation epoch, and only while exactly one governor exists. A restart wipes all identities and starts a new epoch, so a new nomination needs a fresh activation, which itself needs `--data` access. | Can be minted at any start while one governor exists, without a fresh activation; nothing in band records who decided |

**Recommendation: C1.** Over restarts, both candidates rest on `--data` access. Within an epoch, C1 also needs two distinct people acting in band, is audited in the ledger, and adds no new file-based trust channel.

## 3.2 C1 rules

- **Seed.** Every `governor_bootstrap.*` command answers `unsupported_capability` under the sample seed. The sample seed already has three governors.
- **Lock.** Nominate, accept, withdraw and decline each run entirely under the domain write lock (`commands.go:224-228`). The window state, the pending nomination and the holder count are read and changed only under that lock.
- **Nominate** (`governor_bootstrap.nominate`, target: the nominee's user ID, rationale required):
  - The actor holds `administer_installation` (permission) and is the only effective holder in the workspace. Holders are counted with `InstallationGrants(AdministerInstallation)` (`boundedfacts.go:111`).
  - The nominee is a human, active user with an effective administrator-role membership of the session's workspace, is not the actor, and holds no `administer_installation`.
  - The window is open: no accepted nomination exists in this activation epoch, and no pending nomination exists. A second nomination answers `invalid_stage`.
  - No trust hold is active and the ledger does not block increases.
  - The nomination expires 1 hour after it is made. It records the nominator, the nominee, a digest over (workspace, nominator, nominee, membership version, user epoch, grant generation), and the time.
- **Accept** (`governor_bootstrap.accept`, target: the nomination, field `digest`, by the nominee only):
  - Under one domain lock, in this order: recheck that the nominator is still the only holder, that the nominee is still eligible, that the digest and expiry still match, that the window is still open, and that there is no trust hold and no ledger block (`accessrequests.go:262`). Then commit the intent, grant, commit the confirmation, and close the window.
  - Any other actor answers `permission_denied`. A changed fact answers `approval_stale` and ends the nomination. A trust hold or a ledger block answers `dependency_unavailable` and leaves the nomination pending.
  - MFA is required at acceptance in addition to step-up (root decision 2).
  - Effect:
    1. Commit `increase_intent` with the new `Increase` value `co_governor`, target the nominee, `RequestedBy` the nominator and `ApprovedBy` the nominee.
    2. Call `grantInstallation(nominee, now)`. This writes `installation-<nominee>` with 30 days' validity through the existing site `seed.go grantInstallation AddGrant` and updates the holder directory (`seed.go:309-328`).
    3. Commit `increase_confirmed`, then close the window for the activation epoch.
  - The nominee gets no trust, bulk, integration or path rights.
- **Withdraw** (`governor_bootstrap.withdraw`, by the nominator) and **decline** (`governor_bootstrap.decline`, by the nominee) end a pending nomination.
- **Logs:** `governor_nominated`, `governor_accepted` and `governor_nomination_ended`, carrying user IDs and the nomination ID only. Logins and emails are never logged.
- **Revocation:** the same as for the first administrator's installation grant. It expires after 30 days. It also ends when the user is suspended, departs or loses membership, because the gate needs an active human (`decide.go:258-262`). Installation grants stay protected from access requests (`ledger.go:138-139`), unchanged.

## 3.3 What C1 relaxes and how it is bounded

- **Relaxed rule.** Today `administer_installation` reaches a person only through the seed or activation (`seed.go:252`, `signin.go:516`). C1 adds one more way: one governor's decision plus the recipient's own consent, instead of two independent governors. No two-governor route can exist while only one governor exists, so the relaxation is the bootstrap itself.
- **Bounds:**
  1. Open only while exactly one effective holder exists, rechecked at acceptance.
  2. Used at most once per activation epoch. The first acceptance closes the window, even if a holder later leaves. A restart wipes identities and re-arms activation, so a new epoch needs `--data` access, the same root as the first activation.
  3. One pending nomination at a time, expiring after 1 hour.
  4. The nominee must already have been invited as an administrator and have set their own password. Acceptance needs the nominee's own session, step-up and MFA.
  5. Refused during a trust hold and when the ledger blocks increases.
  6. Every step is logged, and the grant is ledgered as an increase intent and its confirmation.
  7. Refused under the sample seed.
- **Earlier epochs.** A confirmed `co_governor` record from an earlier epoch stays in the persisted ledger. It grants nothing and does not close the window of a new epoch: replay treats it as identity-neutral (C4), and the users it names no longer exist after the restart. It is history only.
- **Second relaxation (input authority, R1).** `newServerGrantAuthority` refuses every domain on a non-sample seed (`grantauthority.go:31-33`). This design deliberately admits `inputGrantAuthority` and `pathGrantAuthority` there. The guard test `TestInputAuthorityHTTPUnseededUnsupported` is replaced by the stricter `TestGrantAuthoritiesOnANonSampleInstallation` (section 5).
- **Guard test changes.** No existing guard is weakened. `TestGrantChangesHaveFixedCallSites` stays unedited because `grantInstallation` is reused. The new guard `TestInstallationGrantCallersAreFixed` pins the callers of `grantInstallation` to `seedInstallationGrants`, `activate` and the accept handler. This is stricter than today, where any function may call it.
- **Ledger contract change (C4).** `co_governor` extends the closed, journaled `Increase` enum in `modules/decisionledger/identity.go:86-90`. This is a public and replay contract change:
  - Existing records keep their bytes.
  - Replay gets an explicit `co_governor` case in `identityledger.go:78-90` that changes no identity state. A replay test proves the result is identical with and without the record.
  - An older binary validates `Increase` against the closed list. It cannot read a ledger that contains a `co_governor` line and will treat the ledger as unreadable. Downgrading after a co-governor acceptance is therefore unsupported. This must be stated in the release notes.
- **Residual.** On a fresh installation, four eyes are only as strong as the identity of the invited person. A could invite a second account of their own. This is recorded, not solved.

# 4. Path rights authority

- **Domain:**
  - New package `modules/pathauthority`, a thin wrapper like `pricingauthority`.
  - `Domain{Version: "path-authority-v1", GrantPrefix: "path-grant-", Capabilities: [import_sources, verify_extractions, publish_inputs, declare_mappings, adopt_mappings, run_normalization, run_reconciliation]}`.
  - Server domain `pathGrantAuthority = 12`, fault prefix `path-authority-`, namespace `path_authority`.
- **Terms.** `pathAuthorityTerms(workspace, capability)` maps each capability to the action of the same name, `Kind: InstallationKind`, the full scope of the session's workspace and any period. Any other capability answers `invalid`. `retire_sources`, `replace_normalized_runs`, `administer_source_roles`, `explain_differences` and `approve_reconciliation_changes` are not capabilities.
- **Flow (two-person, per capability):**
  1. Governor P proposes a console ceiling, and governor Q (Q ≠ P) approves. The approval writes `path-grant-<digest>` for the console client.
  2. P proposes the human grant for recipient R inside that ceiling. Q approves, with P, Q and R all different (`registry.go:92`, `:192`). The approval writes `path-grant-<digest>` for subject R.
  - The recipient must be an active human member of the workspace (`grantauthorityfacts.go:74-77`). The member's role is not required.
- **Limits.** `Lifetime` 1 hour, `MaxGrantValidity` 30 days (`installationGrants`, `directory.go:12`), `Capacity` 1000. The human grant's window must lie inside the ceiling's window (`grantauthorityfacts.go:87`).
- **Ledger.** Proposals and decisions stay in the authority registry and can be read with `path_authority.inspect`, as for `input_authority`. Revocations are ledgered (below).
- **Ceiling is an issuance precondition, not the runtime gate (B1).** At run time the gate accepts any direct console-client grant of the action (`modules/auth/decide.go:263-265`). Activation writes console grants `intake-<right>-console`, `normalize-<right>-console` and `reconcile-run_reconciliation-console` for all seven rights (30 days, `intakecmds.go:447-466`, `normalizecmds.go:531-551`). Revoking a `path_authority` ceiling alone would therefore not cut off a recipient. The two-person ceiling only bounds which human grants may be issued.
- **Revocation.**
  - `path_authority.revoke`, target `path-grant-<digest>`, rationale required. The target must be a grant known to this domain's bindings.
  - **Governor revoke.** Any governor may revoke a ceiling or a human grant.
  - **Self-revoke (C2).** A person without `administer_installation` may revoke only a human grant whose subject is the session user, checked by subject match. Self-revoke never applies to a ceiling and gives no administer right. The command's permission check admits either a governor or this exact subject match; nothing else.
  - **Mechanism.** It calls `s.changes.Revoke(accesschange.Revocation{Workspace, Target: {Kind: TargetGrant, ID, Version}, RequestedBy: actor}, grantEffects(...))`. The pattern is the request-approval revoke (`accessrequests.go:342-343`). `Revocation.valid()` needs only the workspace, a target ID, a grant or delegation kind, and `RequestedBy` (`modules/accesschange/revocations.go:30-32`). An empty `ApprovedBy`, `Request` and `RequestDigest` is accepted for `TargetGrant`, and `ledger.go` `revocationShaped` needs only the target, revocation and requester (`modules/decisionledger/record.go:110-113`). Accesschange numbers and ledgers the revocation against the target.
  - **Cascade (B1, condition 1).** Revoking a ceiling also ends, in the same revocation, the `path_authority` human grants issued under that ceiling. The set comes from the path authority's own bindings: `path-grant-` IDs it issued, with the same workspace, the same capability, `Kind` human and `CeilingID` equal to the revoked ceiling, and still active. Grants are never selected by gate action. The activation grants (`intake-<right>-<A>`, `normalize-<right>-<A>`, `reconcile-run_reconciliation-<A>`) and the activation console grants are therefore never touched. `grantEffects(g, cascade...)` (`revocations.go:118-119`) takes the ceiling plus those human grants and ends each with the single existing `RevokeGrant` call inside `grantEffects`. No new call site is added; `revocations.go` joins the allowed files. The cascaded grant IDs are part of the in-band record:
    - `accesschange.Denied` gains `EndedGrants` and passes it to `Entry` and `RevocationView`.
    - The ledger line gains the additive `ended_grants` field (`omitempty`), so existing lines keep their bytes. It is allowed only on `revoke_grant` lines.
    - The IDs are also logged with the revocation ID (`path_ceiling_cascade`).
    - Each cascaded grant shows `revoked` in `path_authority.inspect` through `Lookup`.
  - **Replay (condition 3).** Path grants are installation actions, so they are `protectedGrant` (`ledger.go:138-139`). Replay of their revocation answers `ReplayProtected` and re-applies nothing (`ledger.go:164-165`). This has no effect today, because grants are process memory and are absent after a restart.
  - **Mid-cascade failure (condition 3).** Grants are ended one by one inside the deny step. If one fails after others have ended, `Deny` returns the error: the command fails and no revocation record is written, so the revocation shows as failed. Access is already reduced for the grants that ended, and `inspect` shows each of them `revoked`. A fault point `path-cascade` between grants proves this in a test.
  - **Other ends.** Expiry after 30 days and the user's suspension or departure also end the effect.
- **Tenant.** Workspace from the session only (`governorCaller`, `grantauthority.go:77-80`). A grant or proposal of another workspace answers `not_found`, the same as a missing one. No client-supplied workspace is read.
- **Proposal store.** `path_authority_proposals`, rechecked, tallied like `inputAuthorityTally` (`inputauthorityimpact.go:18`).

# 5. Input authority on non-sample installations

- **Construction.** `server.go` constructs `s.inputAuthority` (limits unchanged: 1 hour lifetime, 24 hours maximum validity) and `s.pathAuthority` on every seed. Every other grant authority stays inside the `SeedSample` branch. `newServerGrantAuthority` admits a non-sample seed only for `inputGrantAuthority` and `pathGrantAuthority` (`grantauthority.go:31-33`).
- **Grant of `confirm_input`.** As today: a console ceiling for capability `confirm`, then a human grant for recipient R. Proposer and approver are two different governors, and neither is R. Demo grants stay sample-only (`demogrants.go:46`).
- **Replaced guard.** `TestInputAuthorityHTTPUnseededUnsupported` (`inputauthority_http_edges_test.go:116`) is replaced by `TestGrantAuthoritiesOnANonSampleInstallation`, which is stricter:
  - every one of the nine other grant-authority namespaces answers `501 unsupported_capability` for all six verbs, with no change to the counter or grants, and each of their server fields is nil;
  - with one governor, `input_authority` and `path_authority` approvals by the proposer, by a non-governor and by the recipient are refused, and no grant changes;
  - no `confirm_input` grant exists after activation;
  - demo grants never apply on `SeedNone`.

# 6. Owner path and minimum people

The owner path needs **three people** on a non-sample installation. A grant to B needs two governors other than B, and the first administrator A can receive nothing from fewer than two other governors.

| Person | Gets | Through |
| --- | --- | --- |
| A, first administrator | governor, path intake, normalize and `run_reconciliation` | activation (2.1) |
| G, second governor | governor only | nominated by A, accepted by G (3.2) |
| B, operator | `publish_inputs`, `adopt_mappings`, optionally `run_normalization`; `confirm_input` | `path_authority` and `input_authority`, proposed by A and approved by G |

Path: activate A → invite G and B as administrators → A nominates G, G accepts → A proposes and G approves the console ceilings and B's human grants → A uploads, B publishes → A declares a mapping, A proposes adoption, B approves → a run is opened → A prepares the input review, B confirms. B's rights need 6 two-person approvals by G (three ceilings and three human grants), plus 2 more if B also runs normalization.

On `SeedNone` an upload is refused `scan_not_run` until step 1 (1.4). The step 0 end-to-end test installs the synthetic scanner through the test seam in 1.4 and says so. No production setting changes.

# 7. Hold rows

| Command | Rule | Reason |
| --- | --- | --- |
| `governor_bootstrap.nominate` | refuse | adds or restores access |
| `governor_bootstrap.accept` | refuse | adds or restores access |
| `governor_bootstrap.withdraw`, `decline` | allow | withdraws or ends a pending proposal |
| `path_authority.propose_console`, `propose_human`, `approve` | refuse | adds or restores access |
| `path_authority.reject`, `withdraw` | allow | withdraws or ends a pending proposal |
| `path_authority.revoke`, including self-revoke | allow | reduces access |
| `path_authority.inspect` | allowed read | listed with `input_authority.inspect` (`trusthold.go:489`) |

A Hold-table test asserts each row during a trust hold.

# 8. Faults and rollback

- **Activation:** each set is granted independently. A failure is logged (`intake`, `normalize` or `reconcile grants failed at activation`) and activation completes. Tested per set (`bootstraprights_test.go`).
- **Accept:**
  - If the `increase_intent` commit fails, the command answers `dependency_unavailable` and nothing is granted.
  - If `grantInstallation` fails (fault `grant`, `seed.go:310`), `increase_aborted` is committed, the command answers `dependency_unavailable`, and the nomination stays pending and the window open until expiry.
  - If the grant is written but `increase_confirmed` fails, the grant stays, the window closes, and the command answers `dependency_unavailable` with the error logged. Replay already ignores an unconfirmed intent (`identityledger.go:78-81`). The new `co_governor` value gets an explicit replay case that changes no identity state.
- **Path and input authority:** the existing registry faults `path-authority-before-grant`, `after-grant` and `lookup` behave like the input authority ones. An unknown effect stays visible as `unknown` in `inspect`, and a lookup reconciles it.
- **Revoke:** follows accesschange (`revocations.go:145`). A failed ledger commit refuses the reduction visibly. In a cascade, the ceiling and the human grants end in one effect. A failure ends the revocation as failed, with the grants already ended listed in the log.

# 9. Acceptance criteria

- [ ] On `--seed none`, activation gives A the seven activation rights in 2.1 and nothing else new. The sample seed's grants keep their IDs, terms and validity.
- [ ] A can nominate exactly one administrator-role member while A is the only governor. Only the nominee can accept, from their own session. A second nomination, a second acceptance, nominating a member-role user, and accepting after expiry, after a fact change or during a trust hold are all refused. After acceptance G holds only `administer_installation`.
- [ ] `path_authority` grants each of the seven capabilities only with two governors different from each other and from the recipient. Any other capability is refused. Validity is at most 30 days. Revocation by one governor, or self-revoke by the recipient of their own human grant, ends the right at once. Revoking a ceiling ends every human grant of that capability, and the recipient is refused even though the activation console grant is still active.
- [ ] `input_authority` works on `--seed none` with two governors. Every other grant authority answers `501` there.
- [ ] The three-person owner path in section 6 completes end to end on `SeedNone`. The uploader cannot publish their own upload, and the proposer cannot approve their own adoption, path grant or input authority grant.
- [ ] `TestGrantChangesHaveFixedCallSites` and `TestIntegrationActorsAndEffectsAreConfined` pass unedited. The proposal-store, Hold-table and source-rule tests pass.

# 10. Allowed files for implementation

- **Server, existing:** `apps/api/server/{signin,intakecmds,normalizecmds,reconcilecmds,grantauthority,grantauthoritydomain,grantauthorityfacts,inputauthoritycommands,inputauthorityimpact,server,admin,trusthold,increases,identityledger,revocations}.go`.
- **Server, new:** `apps/api/server/governorbootstrap.go`, `apps/api/server/pathauthority.go`.
- **Modules:**
  - `modules/pathauthority/` (new).
  - `modules/decisionledger/{identity,record,types,ledger,batch}.go`: the `co_governor` `Increase` value and the additive `ended_grants` field. Existing line bytes are unchanged.
  - `modules/accesschange/{types,revocations}.go`: the additive `EndedGrants`.
- **OpenAPI:** the generated command list where the new commands appear.
- **Tests:** `bootstraprights_test.go` and new `*_test.go` files. `inputauthority_http_edges_test.go`, only to replace the test named in section 5.
- **Docs:** `docs/features/HYB-480/`.

# 11. Tests

All on `SeedNone` unless named. Synthetic logins only.

- **Activation:** extend `TestSeedNoneActivationGrantsTheFOCUSPathRightsToTheFirstAdministrator` with `run_reconciliation`. A reconcile-grant fault test. The sample-seed grant test also covers `reconcile-*`.
- **Governor bootstrap.** Positive: nominate, then accept, then G passes `governor()`. Negative:
  - a non-governor nominates;
  - two governors already exist;
  - the nominee is the nominator, a member-role user, a suspended user, or already a governor;
  - a second pending nomination;
  - an acceptance by A or by a third person;
  - a stale digest, expiry, or the nominator suspended before acceptance;
  - a second use after G departs;
  - a trust hold or blocked ledger;
  - faults at the intent, the grant and the confirmation;
  - a concurrent nominate and accept, and two concurrent accepts: exactly one governor is added and the window closes once;
  - a trust hold that starts between nominate and accept;
  - every `governor_bootstrap.*` command under the sample seed answers `unsupported_capability`;
  - MFA missing at acceptance.
- **Ledger replay:** identity state is identical with and without a `co_governor` record, and a confirmed `co_governor` record from an earlier epoch does not close the window after a restart.
- **Path authority, per capability (7).** Positive: console ceiling, then human grant, then the right works for the recipient through its real command. Negative:
  - proposer = approver, approver = recipient, recipient proposes;
  - a non-governor proposes or approves;
  - an unknown capability, and each excluded right;
  - validity over 30 days, or outside the ceiling;
  - another workspace's target is `not_found` and matches a missing one;
  - after revocation by a governor and by the recipient, the right is refused;
  - **cascade (B1):** after A revokes the ceiling, B's human grant is closed and B's real command is refused, while `intake-<right>-console` from activation is still active;
  - **cascade scope:** A's activation person grants and all activation console grants survive the cascade, and a human grant under another ceiling of the same capability survives;
  - **cascade record:** the ledgered revocation line carries `ended_grants` with exactly the cascaded IDs;
  - **mid-cascade fault:** the command fails, no revocation is recorded, and the grants already ended show `revoked` in `inspect`;
  - self-revoke of the recipient's own human grant works;
  - the recipient revoking a ceiling is refused;
  - the recipient revoking another person's grant is refused.
- **Input authority:** `TestGrantAuthoritiesOnANonSampleInstallation` (section 5), plus a two-governor `confirm_input` grant on `SeedNone`.
- **End to end:** `TestSeedNoneOwnerPathThreePeople` runs section 6 with the synthetic scanner seam. It covers the negatives: an ungranted person; uploader publishes; proposer adopts; preparer confirms.
- **Guards:** `TestInstallationGrantCallersAreFixed` (new); Hold rows for every new command, including self-revoke; the proposal-store test; `TestSourceRules`.
- **Mutants:** at least 6. Drop the sole-holder check; drop the nominee-role check; let the window reopen; drop the recipient-distinct check (one approval site at a time); widen the capability list; drop the non-sample construction guard for one other domain.

# 12. Residuals

- Grants and registries are process memory. After a restart, activation and every step in section 6 are needed again (1.5). This is an existing residual and is not changed here.
- Four eyes on a fresh installation is limited by the identity of invited people (3.3).
- On `SeedNone`, upload depends on step 1's `intake_admit_unscanned` (Q2 b).
- B needs 6 to 8 two-person approvals. Bundling capabilities is deferred until a user needs it.
- **Sole counter-check.** On the three-person path, B is the only counter-check for upload and publish, mapping proposal and adoption, and input prepare and confirm. G only approves grants. A colluding A and B, or a B who approves without checking, passes every operating check.
- **Expiry order (R4).** If A's 30-day installation grant expires first, G is the only holder and the window is closed until a restart. G cannot nominate, and no new grant can be issued, because every grant needs two governors. Recovery needs a restart and a new activation.

# 13. Root decisions (2026-12-06)

1. `run_reconciliation` at activation: accepted.
2. MFA at acceptance: required.
3. `co_governor` in `modules/decisionledger`: yes, as a recorded contract change (3.3, C4).
4. Recipient self-revoke: yes, only of their own human grant (section 4, C2).

# 14. Review

- The code in `3dab0704` was written before an independent design review. This departure is recorded.
- This revision (sections 2 to 13) needs an independent security and tenant design review before any further code. That review also covers `3dab0704`.
- **Round 1** (review of `11acab86`): FAIL, with one blocker. The table below shows where each finding was folded in. A bounded re-review of these corrections is required.

| Finding | Folded into |
| --- | --- |
| B1: ceiling revocation does not cut off the recipient | Section 4, ceiling is an issuance precondition and cascade revocation; sections 8, 9, 11 |
| C1: accept atomicity, nominate lock, sample refusal | 3.2 seed and lock rules; 3.3 bound 7; section 11 concurrency, hold and sample tests |
| C2: bounded self-revoke | Section 4, self-revoke; section 7; section 11 negative tests |
| C3: restart and epoch | 1.5 process memory; 3.1 table and recommendation; 3.2; 3.3 bound 2 and earlier epochs |
| C4: ledger enum contract change | 3.3 ledger contract change; section 11 replay test |
| C5: design.md section 7.2 wording | design.md section 7.2 |
| R1: input authority relaxation | 3.3, second relaxation |
| R2: self-revoke Hold row | Section 7 |
| R4: expiry order | Section 12 |
| Sole counter-check | Section 12 |

- **Round 2** (re-review of `31763ee9`): PASS WITH CONDITIONS. Folded in:

| Condition | Folded into |
| --- | --- |
| 1: cascade set from the authority's bindings, under the revoked ceiling only | Section 4, cascade; section 11, cascade scope test |
| 2: cascaded IDs in the ledgered record | Section 4, `EndedGrants` and `ended_grants`; section 11, cascade record test |
| 3: replay and mid-cascade failure | Section 4, replay and mid-cascade failure; section 11, fault test |
| 4: revoke pattern and `Revocation.valid()` | Section 4, mechanism |

- **Code review** (independent, read-only, of `824f1a05` plus the working tree, 2026-12-06): PASS WITH CONDITIONS. No privilege escalation, four-eyes bypass, tenant leak or trust-hold bypass was found. Condition 1: a mid-cascade fault left the ceiling ended, its human grants open and the retry refused. It was fixed by the cascade order in section 15. A bounded re-review resolved it with no blocking finding. Nits kept as recorded residuals:
  - the order of the nomination ID check reveals whether a nomination is pending;
  - `Resolve` tells a known path grant from an unknown one within the workspace;
  - the HTTP 501 loop omits `financial_permission` and `erp_final_permission` (their nil fields are asserted);
  - the nomination digest leaves out the grant generation (the live rechecks compensate);
  - the excluded-rights test uses invented names;
  - the owner path does not exercise "preparer confirms";
  - other-workspace targets answer `permission_denied`, not `not_found`;
  - if the ceiling's own revocation fails after every child has ended, only the failure log lists the children, and the retry records an empty `ended_grants`.
- Not run by the reviewer: the race detector, a downgrade, the section 11 mutants.

# 15. Implementation notes and deviations

The implementation follows sections 2 to 12, with these recorded deviations. Each one needs a decision by root or the reviewer.

- **MFA at acceptance (decision 2) cannot be enforced yet.** `stepUpCheck` refuses any policy that requires MFA with `prerequisite_failed`, because no MFA factor exists (`apps/api/server/stepup.go:86-88`). Acceptance therefore uses password step-up only, through `stepUpRoute`. The MFA requirement stays open until a factor exists.
- **Acceptance is an HTTP route, not a command.** The nominee holds no grant, so the command gate (`modules/commands/execute.go:320-334`) refuses any `governor_bootstrap.accept` command before its handler runs. Accept and decline are one self-service handler, `respondGovernor` in `governorbootstrap.go`. It follows the `endSelfSessions` pattern: domain write lock, own session, step-up, then the rechecks. Root approved mounting it on 2026-12-06: `boundary.go` registers `POST /api/v1/me/governor/respond`, `stepup.go` lists it as a step-up route, and `trusthold.go` gives it the route Hold row `decline_only` (accept refused in the handler, decline allowed). The route-table tests count 12 routes.
- **Refusal codes of the handler.** `invalid_stage` and `approval_stale` are not in the server's module error table (`errors.go:79-95`), so the handler maps them itself (422 and 409). A nominee whose roster read is refused, for example after a demotion, gets `approval_stale` and the nomination ends.
- **Self-revoke commands.** A command's permission is static, so self-revoke is one command per capability, `path_authority.release_<action>`, with that action as its permission. The handler admits only a human grant whose recipient and gate subject are the session user and whose capability matches the command.
- **`co_governor` ledger fields.** An identity intent cannot carry `ApprovedBy` (`noRequest`). The intent records the nominator as `RequestedBy` and the nominee as `Target`, with the membership version as `TargetVersion`. Replay skips the record completely, so it adds no replay note.
- **Inspect shows the current grant status for path grants only.** The registry's recorded status is fixed at approval. `path_authority.inspect` adds `grant_status` from the live grant, so a cascaded or released grant shows `revoked`. Other domains are unchanged.
- **Cascade order and mid-cascade fault (code review condition, 2026-12-06).** `grantEffects` ends the cascaded human grants first and the ceiling last. `path-cascade` fires before each cascaded grant. A failure therefore leaves the ceiling open, no `revoke_grant` line is written, and `path_ceiling_cascade_failed` logs the ended and remaining grant IDs. A retry of `path_authority.revoke` re-selects the still-open grants, ends them and the ceiling, and records only those in `ended_grants`. `TestPathCascadeFaultKeepsTheCeilingForARetry` covers it.
- **Files outside section 10:**
  - `apps/api/server/ledger.go`: `ledgerAdapter.Commit` passes `EndedGrants` to the decision ledger.
  - `apps/api/server/trust_hold_test.go`: the expected Hold lists and the count (404 to 419) gain the new commands.
  - `apps/api/server/inputauthority_http_edges_test.go`: the replaced test, as in section 5.
  - `apps/api/server/boundary.go`, `stepup.go`, `stepup_test.go`: the respond route mount and its route-table counts.
- **`grantReconcile` signature.** It is `grantReconcile(user, now, rights...)`. With no rights it grants `gate.ReconcileRights()`, so the sample seed and an existing test are unchanged.
- **`s.inputReviews` on non-sample installations.** It leaves the sample-only branch in `server.go`, because `input.prepare` and `input.confirm_publish` need it on the owner path.
- **Carried residuals:** MFA at acceptance (decision 2) until an MFA factor exists; the `co_governor` downgrade incompatibility goes into the release notes (3.3); the section 11 mutants were not run.
- **Tests added after the first implementation pass:** `TestGovernorAcceptanceAfterTheNominatorIsSuspended` covers the nominator suspended before acceptance. A fault between the intent and the grant is covered by the `grant` fault in `TestGovernorAcceptanceFaults`, which records `increase_aborted` and leaves the window open.
