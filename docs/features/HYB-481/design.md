---
type: Design
title: Console commands for customers, billing profiles and cloud account attribution
description: Designs HYB-481 step 2a, server commands, paged reads and a journal that let an installation administrator create legal entities, internal units and billing profiles and attribute a cloud account to a customer through the existing two-person relationship plan, without changing the sample seed.
status: draft
ticket: HYB-481
updated: 2026-12-06
---

# 1. Facts

Read on main `74ce5ca0`; the change is rebased on `99a3e791`, which carries step 1.

- **Only the seed writes organizations.** The seed calls `PutParty`, `PutBillingProfile` and relationship `Draft`, `AddChunk`, `Seal` and `Activate` (`apps/api/server/orgseed.go:81-125`). Display names are a static map (`orgseed.go:10-29`).
- **Organizations live in memory, without a journal** (`modules/organizations/registry.go:18-42`).
  - A sample start seeds them again each time (`seed.go:107`).
  - An installation without the seed has a workspace but no parties (`seed.go:93`, `:135`), so the contracts journal it replays can name no party.
- **The module's rules** (`modules/organizations/registry.go:107-257`):
  - A party's kind and parent never change. An internal unit hangs under an active legal entity.
  - A billing profile never changes after creation; only its state may become `suspended`.
  - The external path needs legal-entity issuer, buyer and payer, with the issuer different from the payer. The chargeback path stays inside one legal entity.
- **Relationship changes already need two people.**
  - `relationship.propose` seals a one-member plan.
  - `relationship.activate` refuses the proposer (`relplans.go:353-475`, `authoredBy`).
  - Both need `administer_installation` in the boot workspace (`relplans.go:313-328`, `:488-509`).
  - Propose refuses a member that is neither a party nor already in a timeline (`relplans.go:232-251`). So a new cloud account cannot be attributed today.
- **Plans and activations are not journaled.** A restart loses them.
- **The FOCUS subset target** (HYB-481 step 1) reads `BillingAccountId` and `SubAccountId` as text. `normalization_run` takes the account as its intake `scope`.

# 2. Decision

## Commands

All commands use the existing command framework:
- installation kind;
- the right `administer_installation`, the same right as `relationship.*`;
- a rationale;
- the session's workspace, which must be the boot workspace;
- refusal of an API client and of any actor who is not a person.

No new right is added. Splitting organization rights is deferred until a second role needs it.

| Command | Fields | People |
| --- | --- | --- |
| `organization.party_create` | `id`, `kind` (`legal_entity`, `internal_unit`), `parent` (units only), `name` | one |
| `organization.billing_profile_create` | `id`, `name`, `path`, `issuer`, `buyer`, `payer`, `recipient`, `currency` | one |
| `relationship.attribute_account` | `member` (account id), `target` (customer legal entity), `from`, optional `base` | proposes; a second person runs the existing `relationship.activate` |

## Why creation needs one person and attribution two

- **Creation has no billing effect.**
  - A new party or profile changes no amount.
  - A profile is used only when a contract revision names it, and contract changes already go through their own two-person approval.
  - So a single administrator creates parties and profiles, as the seed does.
- **Attribution has a billing effect.** Attributing an account decides which customer's charges its costs feed. It therefore reuses the two-person relationship plan unchanged.
- **Profiles cannot be changed.** No command changes a profile's issuer, payer or currency, because the module refuses any change to a stored profile.
  - A different issuer, payer or currency means a new profile.
  - The new profile takes effect only through a contract revision, which needs two people.
  - Suspension and party edits are deferred: no screen needs them in step 2b.

## Attribution

- The account id is the value `normalization_run` uses as `scope`: `SubAccountId` when the export has one, otherwise `BillingAccountId`. It must be a valid relationship id.
- `attribute_account` builds the same plan as `relationship.propose` with kind `payer`, action `set` and target a customer legal entity. Two differences:
  - the member must be new: not a party, and not a member or target of any timeline in the active revision;
  - an account that already exists uses `relationship.propose`, which keeps its typo guard.
- Placing the account under an internal unit (`hierarchy`) or a view group afterwards uses `relationship.propose` once the account exists.

## Journal

- A new append journal, `data/organizations/journal`. Its first record is the format `organizations/1`; a start refuses a journal whose first record is missing or names another format. Every later entry carries workspace, actor and reason, and exactly one of:
  - a party and its name;
  - a profile and its name;
  - an activated relationship plan: base revision, digest and full timelines.
- **Writing: journal first, then apply.**
  1. The command validates fully without changing anything. Activation also asks the relationships module whether the sealed plan would activate (`Admissible`, the same checks as `Activate` without the commit).
  2. The entry is encoded and checked against the line bound (`appendjournal.MaxLine` less a 512-byte frame). An oversized entry is refused (`invalid_request` for a party or profile, `prerequisite_failed` for an activation) and the journal stays usable.
  3. The entry is appended. A full journal refuses with `dependency_unavailable` and stays usable for reads; any other append failure marks the journal failed.
  4. Only then is the party, profile or activation applied in memory and the name stored.
  5. If the apply fails after a successful append, the journal is marked failed. The record stays the source of truth: the next start replays it.
  - While the journal is failed, every organization command and activation answers `dependency_unavailable` until restart. So nothing is served, bound by a contract or used by billing unless it is journaled.
- **Replay at start.**
  - It runs after the sample seed (or after the workspace on a start without the seed) and before the contracts journal.
  - It refuses an entry with no actor or reason, or one outside the boot workspace.
  - It applies each entry with the module calls the commands use. Plans replay through `Draft`, `AddChunk`, `Seal` and `Activate` with the recorded base, and must reproduce the recorded digest.
  - Any failure stops the start with `ErrConfig`.
- **Seeds are unchanged.** Seed writes are not journaled, so a sample start rebuilds the same base before replay.
- **Size.** The journal bound is a constant of 64 MiB, because no capacity setting has been decided.
  - A party or profile entry is a few hundred bytes; a one-member plan is under 1 KiB; a view-group plan grows with its members, up to the line bound of about 1 MiB.
  - When the journal is full, writes answer `dependency_unavailable` and the log records `organizations_journal_full`. Reads, existing contracts and billing keep working.
  - The operator stops the server, keeps a copy of `data/organizations/`, and raises the bound in a release; compaction into a snapshot is a later ticket. The operator must not edit or truncate the journal, because the next start verifies every record and refuses a broken one.

## Tenant boundary

- Every write and read takes the workspace from the session and requires the boot workspace, as `relationship.*` does.
- Parties, profiles, names and plans are keyed by workspace in the module and in the journal.
- A command target outside the boot workspace answers `not_found` (403 in the command framework, like every unknown target). A read for another workspace returns only the session workspace's rows.
- Names are operator-entered tenant data. They are stored only in the journal and returned only by reads, and are never logged.
- A console name replaces the fixed sample name for the same id; otherwise the sample name stays.
- Organization search (`q` on `/organizations` and `/organizations/targets`) matches console names as well as the fixed sample names.
- Residual: service queries and the issuance setup context still show only the fixed sample names (`servicequery_choices.go`, `servicequery_accounts.go`, `financialissuancesetupcontext.go`).

## Reads

Both reads need `administer_installation`, like `GET /api/v1/organizations`, and both are additive:

- `GET /api/v1/organizations/parties?after=&limit=` gives id, name, kind, parent and state.
- `GET /api/v1/organizations/billing-profiles?after=&limit=` gives the profile fields and name.

Both are ordered by id, `limit` is at most 100 (default 50), and `next` is the last id when more rows exist. The OpenAPI document lists them in `x-reads`. The commands appear through their definitions.

# 3. Refusals

| Case | Answer |
| --- | --- |
| API client, assistant or another workspace | `permission_denied` (403) |
| Name empty, over 120 bytes or with control characters; malformed id, kind or currency | `invalid_request` with the field |
| A unit without an active legal-entity parent; a legal entity with a parent | `invalid_request` `parent` |
| Id already used by a party, a profile, or a relationship member or target | `invalid_stage` (the framework names fields only for `invalid_request`) |
| A profile party that is unknown, inactive, from another workspace, of the wrong kind, or equal to the issuer | `invalid_request` naming `issuer`, `buyer`, `payer` or `recipient` |
| Chargeback between legal entities; a chargeback with a payer or recipient | `invalid_request` `buyer`, `payer` or `recipient` |
| Attribution of a known member | `invalid_request` `member` |
| Attribution to a target that is not an active legal entity | `invalid_request` `target` |
| Attribution start date in the past | `invalid_request` `from` |
| The proposer activating | `prerequisite_failed`, unchanged |
| Journal failed or full | `dependency_unavailable` |
| Entry over the line bound | `invalid_request` (party, profile) or `prerequisite_failed` (activation); the journal stays usable |
| A journal without the known format record, or a record that no longer applies, holds no single change, has no actor or reason, names another workspace, or replays to another digest | the start stops with `ErrConfig` |

# 4. Steps and tests

One change of about 1,100 lines:

- `apps/api/server/orgcmds.go`
- `orgjournal.go`
- `orgread.go`
- `modules/relationships/plan.go`: an `Admissible` check that `Activate` shares; it changes no activation state and only refreshes the plan's diagnostic violations
- small edits to `relplans.go`, `organizations.go`, `groupdrafts.go`, `seed.go`, `admin.go`, `boundary.go`, `openapi.go` and `trusthold.go`
- tests

The tests cover:

- each command and refusal;
- a second workspace's session, refused;
- the two-person attribution with the proposer refused;
- a restart that replays parties, profiles, names and the activated plan;
- a failed journal that stops writes;
- the hold table, the guard set and the seed tests unchanged.

If the change exceeds about 1,200 lines, it splits:

- 2a-i: the journal and the party and profile commands;
- 2a-ii: attribution and plan journaling.

# 5. Review

- The tenant, permission and public-contract review is after implementation, as the coordinator asked. Under `design-first.md` that is a recorded departure, not a compliant pre-code review.
- Open for the owner: whether party suspension and profile suspension need commands, and whether they need one person or two.

# 6. Step 2a review outcome

Change review of `af6810fc` returned **CHANGES REQUIRED**.

| Finding | Severity | Fix |
| --- | --- | --- |
| C1: commands and activation applied in memory before the journal append, so a failed append left a live party, profile or attribution that a restart lost | blocking | Journal first, then apply (section 2, Journal). Activation uses the new `relationships.Registry.Admissible`, which changes no activation state, before the append (`modules/relationships/plan.go`). Tests: `TestAFailedAppendLeavesNothingLive`, `TestAFailedApplyAfterAppendStopsWritesAndTheJournalWins`, `TestAnOversizedEntryIsRefusedAndTheBookStaysUsable`, `TestAdmissibleAnswersAsActivateWithoutActivating`. |
| `orgLabel` preferred the static sample name | P3 | The stored console name wins; the sample name is the fallback (`TestAConsoleNameReplacesTheSampleName`). |
| Replay accepted entries without actor or reason, or from another workspace | P3 | Refused at start (`TestABrokenOrganizationJournalStopsTheStart`, `TestReplayRefusesAnotherExistingWorkspace`). |
| No journal format record | P3 | First record `organizations/1`; a missing or unknown format stops the start. |
| 64 MiB bound undocumented | P3 | Section 2, Size. |

The corrected change is amended into the same single commit and returns for a bounded re-review of these findings.
