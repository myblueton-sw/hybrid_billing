---
type: Design
title: Legal-entity pointer, dated hierarchy and account attribution
description: Keeps the immutable legal-entity pointer of a party as the only billing authority, checks every dated hierarchy entry against it, binds relationship identifiers to the workspace's parties, formalizes account-to-unit attribution with validity periods and records the open HB-02 values as installation defaults.
status: draft
ticket: HYB-171
updated: 2026-11-29
---

# Scope

HYB-171 (old HB-171) is W-02, requirement HB-02. It reconciles `modules/organizations` with `modules/relationships`. HB-168 deferred this to W-02 (`docs/features/HB-168/plan.md:35`, `:83`). HB-170 then deferred it again (`docs/features/HB-170/plan.md:30`, `:46`, `:155`). The owner directed on 2026-11-29 that every open value ships as a changeable installation default. Tenant boundaries and billing attribution are affected, so implementation needs an independent design review first and a change review after.

Planning references: HB-02 in `docs/planning/v1.16/requirements.md:37-49`, with open decisions on organization depth, shared-account attribution priority and missing mid-month history; `work-breakdown.md:50` (HB-02-D); `domain-contracts.md:18`, which keeps workspace, legal entity, group and payer distinct; `domain-contracts.md:20`, which keeps approved historical attribution immutable; `provider-profiles.md:30`, which forbids turning missing history into zero and requires member data to be checked against the membership period; and HB-257 `docs/features/HB-257/plan.md:167` for O01–O03. `requirements.md`, `work-breakdown.md` and `provider-profiles.md` exist only in the authorized local workspace and are absent from this worktree.

# 1. Facts

What exists and is enforced:

- A party is a `legal_entity` or an `internal_unit` with one `ParentID` (`modules/organizations/types.go:29-34`, `:63-69`). A legal entity has no parent. A unit's parent must be an active legal entity of the same workspace, so a unit can never sit under another unit (`registry.go:129-147`). Kind and parent cannot change after creation (`registry.go:152-154`). The organizations module therefore has a fixed depth of 2: legal entity, then unit.
- `legalEntityOf` resolves a unit to its `ParentID` (`registry.go:169-174`). `DocumentKey` uses that resolution for the issuer and the buyer (`registry.go:271-287`). Billing reads only `DocumentKey`: `apps/api/server/approvalnormalized.go:187`, `financialissuanceconfiguration.go:139` and `financialissuanceconfigurationhistory.go:65`. No billing path imports `modules/relationships`. The only importers are the organization screen, plan, draft and seed files in `apps/api/server`.
- `relationships` has five kinds (`modules/relationships/types.go:20-30`). Each exclusive kind allows one target per member per day (`validate.go:36`). Hierarchy has a cycle check and a depth check (`validate.go:116-133`, `:154-161`). A payer cannot have a payer on an overlapping day (`validate.go:146-153`). `Chain` walks the dated hierarchy up to `MaxDepth` = 32 (`registry.go:210-230`, `types.go:49`).
- The server fixes the hierarchy depth at `relationships.MaxDepth` (`apps/api/server/server.go:229-232`), so it is not a setting. All organization settings are integers set by start flags (`orgsettings.go:3-36`, `settings.go:243-251`).
- The command `relationship.propose` validates identifiers in `checkIDs` (`relplans.go:232-278`):
  - A party may be a member only of `hierarchy`, and only if it is an active internal unit (`:241`).
  - Any non-party member must already appear as a member in the active revision (`:244`), so the command cannot introduce a new account.
  - A hierarchy or payer target must be an active party, and a payer target must be a legal entity (`:256-260`).
  - Pool and view-group targets must already exist in that kind.
  - A `from` day in the past is refused (`:358`), so retroactive changes cannot be made through the command.
- The seed (`orgseed.go:52-77`) attributes accounts to units through `hierarchy` (account to unit) and through `payer` (account to legal entity). The units' hierarchy entries name the same legal entity as their `ParentID`. O01 builds account rows from these entries: the unit is the hierarchy target and the payer is the payer target (`apps/console/src/modules/organizations/pages/organizations/live-model.ts:37-41`).

What is not enforced:

- Nothing checks a unit's hierarchy target against its `ParentID`. `checkIDs` accepts any active party as the target, including a unit or legal entity that belongs to a different legal entity (`relplans.go:256-258`). The module checks no identifiers at all (`docs/features/HB-170/plan.md:30`). The O01 tree then places such a unit under the relationship parent with `source: "relationship"` and ignores `ParentID` (`orgtree.go:144-167`). The O01 entity filter uses `Chain` (`orgfilter.go:128-132`). The analysis view can therefore contradict the legal entity used for billing.
- The module's `Seal` accepts a legal entity as a hierarchy member, an unknown target and a non-party hierarchy target. The seed calls `Seal` directly and bypasses `checkIDs` (`orgseed.go:112`). The server's cycle detector for legal entities (`orgtree.go:198-248`) can only be reached through such data. This is inferred from the code.
- `Draft` creates the workspace bucket lazily without consulting `organizations` (`registry.go:64-71`), so relationship workspaces are not bound to existing workspaces.
- There is no source-account registry. Accounts are opaque non-party identifiers. `SourceAccount` from `domain-contracts.md:20` does not exist in code.

# 2. Decision

## 2.1 Pointer and dated hierarchy

Option A, chosen: `Party.ParentID` stays the separate, immutable and only authority for legal entities. Every dated hierarchy entry is checked against it.

Option B, rejected: derive the legal entity from the dated hierarchy under the rule "a unit never crosses legal entities inside an issued period". This would make `DocumentKey` depend on a day and a pinned revision, and it would need a source of issued periods. It would also change the result of three billing call sites.

Option A satisfies the stronger property: a unit never crosses legal entities at all. The issued-period rule then holds trivially. Option A changes no billing path.

Consistency rule, checked on every day of each entry of a hierarchy timeline whose member is a party:

- A legal entity is never a hierarchy member. Group structures above legal entities are out of scope.
- A unit's target is either its `ParentID` or an internal unit with the same `ParentID`. Units may nest below their own legal entity for analysis, up to the configured depth. Because every unit is checked the same way, every dated chain from a unit reaches either its own legal entity or a gap. It never reaches another legal entity.

## 2.2 Binding identifiers to parties and workspaces

`modules/relationships` gains a binding port. It does not import `organizations`. The two concurrency models stay apart (`HB-170/plan.md:26`).

```go
type NodeClass uint8 // Other (non-party), LegalEntity, Unit
type Node struct { Class NodeClass; LegalEntity string; Active bool }
type Directory interface { Node(id string) Node }
type Binder interface { Directory(workspaceID string) (Directory, error) }
func NewBoundRegistry(limits Limits, clock func() time.Time, binder Binder) (*Registry, error)
```

- `NewRegistry` stays unbound for module tests. The server always constructs `NewBoundRegistry` with an adapter over `organizations.Registry`, in `apps/api/server/relbind.go`.
- `Draft` calls `Directory(ws)`. An unknown workspace returns `ErrNotFound` and a suspended one returns `ErrState`. Pinned reads are not gated, so history stays readable.
- `Seal` runs the binding rules over the whole candidate, next to the existing rules. `Activate` runs them again before it switches, because a party may be registered between seal and activate. A failure at `Activate` returns `ErrConflict` and the plan stays sealed.
- Binding checks existence, class and legal entity. It does not check `Active`: suspending a party later must not block unrelated plans. Activity stays a command-time check on the changed timeline, as `checkIDs` does today.
- The seed goes through the same path, so the bypass closes.

Binding rules (new `Rule` values, reported as plan violations):

| Rule value | Refused when |
| --- | --- |
| `binding` | Any of these: a hierarchy target is a non-party; a legal entity is a hierarchy member; a party is a member of payer, contract pool, allocation pool or view group; a pool or view-group target is a party ID; a payer target is a non-party while the payer chain length is 1 |
| `legal_entity` | A unit's hierarchy target is neither its `ParentID` nor a unit with the same `ParentID` |

## 2.3 Account-to-unit attribution with validity periods

Data model: no new kind. Attribution is the existing `hierarchy` entry whose member is a non-party identifier (an account). Its validity period is the entry's `[from, to)`. This formalizes what the seed and O01 already do. It is inferred to be the lowest-risk choice because it adds no public enum value for a kind.

- One unit per account per day comes from the exclusive kind.
- The target is a party, either a unit or a legal entity directly.
- An account is a leaf: by the `binding` rule it is never a hierarchy target.
- Moving an account across legal entities is allowed and dated. Past settlements read their pinned revision (`HB-170/plan.md:60`), and the command already refuses past days.
- The account's payer legal entity and its hierarchy legal entity are not required to match. A CSP payer is a separate relationship (HB-02), and the requirement for MSP resale is unknown.

Commands: no new command. `relationship.propose` keeps its fields. `checkIDs` keeps its command-time activity checks and gains the `legal_entity` rule as early `InvalidRequest` on the field `target`.

Reads, additive only. `timelineRow` in `GET /api/v1/organizations` gains two fields:

- `legal_entity`: the first legal entity on `Chain` on the query day, empty if none.
- `attribution`: one of `attributed`, `gap` or `none`. `gap` means the member has an entry of that kind somewhere in the pinned revision but none on the day. `none` means it has no entry of that kind at all.

The settings read gains the rows listed in section 3. Plan violation rows may now carry `binding` and `legal_entity`. O02 copy for those two codes is added in EN, KO and AR (`apps/console/src/modules/organizations/pages/changes/live-copy.ts`, `live-model.ts:107`), under the terminology guide.

# 3. Provisional defaults

These are recorded for owner confirmation. Each is shown in the settings read with its default, minimum, maximum and source. A setting whose minimum equals its maximum is recorded but has only one implemented value. Changing it needs a specified alternative and a new ticket.

| Decision | Default value | Installation setting (flag) | Planning reference |
| --- | --- | --- | --- |
| Organization depth: ancestors on `Chain` | 32. This is today's enforced value, so no behaviour changes. Range 2–32; 2 covers account → unit → legal entity | `org_hierarchy_depth` (`--org-hierarchy-depth`), replaces the constant in `RelationshipLimits()` | HB-02 open decision, `requirements.md:49`; `work-breakdown.md:50` |
| Shared-account attribution priority | 1 unit per account per day. An overlap is refused, so no priority applies. Range 1–1 | `org_account_units_per_day` (`--org-account-units-per-day`) | HB-02, `requirements.md:49`; `HB-170/plan.md:46` |
| Missing mid-month history | 1, meaning hold. A `gap` day is reported as unattributed and must not become "none" or zero in any amount without operator confirmation. Range 1–1 | `org_missing_history_hold` (`--org-missing-history-hold`) | HB-02, `requirements.md:49`; `provider-profiles.md:30`; `HB-170/plan.md:56` |
| Payer chain length | 1, today's behaviour. Range 1–4 (the bound of 4 is inferred: AWS Billing Transfer and GCP reseller subaccounts need 2). Above 1, a payer target may be a non-party payer account whose own payer entries cover the whole interval and end at a legal entity within N steps | `org_payer_chain_length` (`--org-payer-chain-length`), new `Limits.PayerChain` | `HB-170/plan.md:121`, `:187`; `provider-profiles.md:30` |

These are startup settings. Revisions are in memory and seeded at startup, so a lower value applies to all data. Persistence must re-validate stored revisions when a value changes. That work is outside this ticket.

# 4. Invariants and refusal cases

1. `DocumentKey`, `LegalEntityOf` and the three billing call sites give byte-identical results before and after this change.
2. On every day, a unit's dated chain contains no legal entity other than its `ParentID`. This is refused as `legal_entity`.
3. A legal entity is never a hierarchy member. A party is never a member of a non-hierarchy kind. A hierarchy target is always a party. Each is refused as `binding`.
4. Pool and view-group target IDs are never party IDs. This rule is inferred and refused as `binding`.
5. A relationship plan cannot be drafted for an unknown workspace (`ErrNotFound`) or a suspended one (`ErrState`). Reads of existing revisions stay available.
6. A party registered between `Seal` and `Activate` that breaks rules 2–4 makes `Activate` return `ErrConflict`. The active revision does not change.
7. Payer: with N = 1, a target is a legal entity and has no overlapping payer. With N > 1, the chain has no cycle, at most N steps, covers the entry's whole interval and ends at a legal entity. Otherwise it is refused as `payer_chain`.
8. Hierarchy chains are no longer than `org_hierarchy_depth`. Exceeding it is refused as `depth`.
9. `attribution = gap` is never reported as `none`.
10. Startup refuses any setting outside its range and names the setting (`settingError`).

# 5. Tests

Module `modules/relationships`, in a new `bind_test.go` with a fake `Directory`:

- A unit targeting its own legal entity is accepted. A unit targeting a same-entity unit is accepted.
- A unit targeting another legal entity, or a unit of another legal entity, is refused as `legal_entity`, including when this happens on only some days.
- A legal entity as hierarchy member is refused. So are a non-party hierarchy target, a party as payer, pool or view-group member, a party as pool target, and a non-party payer target with N = 1. Each is refused as `binding`.
- Binding tolerates a suspended party in an unchanged timeline.
- `Draft` returns `ErrNotFound` for an unknown workspace and `ErrState` for a suspended one. A pinned read of a suspended workspace still answers.
- A party registered between seal and activate makes `Activate` return `ErrConflict`, and the active revision is unchanged.
- An unbound `NewRegistry` behaves exactly as before. The existing tests pass unchanged.
- Payer N = 2: a member account to a payer account to a legal entity is accepted. Refused: a chain of 3; a cycle; a payer account whose cover has a one-day gap; a chain ending at a non-party.
- Properties: extend the reference model in `property_test.go` with a generated directory and the two new rules. `Seal` accepts if and only if the model finds no violation.

Server `apps/api/server`:

- The adapter maps organizations states to `Node`.
- The seed seals through the bound registry.
- `relationship.propose` refuses a cross-entity unit target as `InvalidRequest` on `target`.
- `timelineRow.legal_entity` and `attribution` are correct for the seed account `sample-acct-02` before and after its move on 2026-10-01. A `gap` day and a `none` member are distinguished.
- O01 tree and entity filter results never contradict `ParentID`.
- `DocumentKey` is unchanged for the three seed profiles.
- Settings: defaults are shown with their ranges. Out-of-range values are refused at startup. The depth flag reaches `s.relLimits` and replaces the `RelationshipLimits().Depth` uses in `orgtree.go:202`.
- `apps/api/cmd/hb-api/main_test.go` covers the four flags.

Console:

- `live-model.test.ts` and the changes copy test include the `binding` and `legal_entity` codes in EN, KO and AR.

Mutation check:

- Single-point changes must each fail a test: the `ParentID` comparison, the class tests, the `Activate` re-check, the payer cover and step bound, the workspace gate, and the `gap`/`none` split.

The owner performs screen verification.

# 6. Out of scope

- Deriving the legal entity from dated relationships (option B).
- Group or holding structures above legal entities.
- Settlement between legal entities (`ErrIntercompanyUndecided`).
- A source-account registry and binding accounts to provider connections.
- A party registration command and its refusal of IDs already used in relationship revisions. No such command exists today, and it must apply that refusal when it is added.
- Read-time re-validation of old pinned revisions.
- Persistence and migration.
- Priority rules for shared accounts and implementations of the alternative missing-history values.
- The effect on permissions, unissued results and included quantities: GH03–GH06 remain NOT_RUN.
- Retroactive changes, which the command already refuses.

# Review conditions (independent design review, 2026-11-29)

The design was approved with conditions. These conditions take precedence over the sections above.

- **C1: where `legal_entity` comes from.**
  - On organization rows, `legal_entity` is `LegalEntityOf(first party on the chain)`, which uses `Party.ParentID`. It does not come from the end of the dated chain, so a unit with a hierarchy gap still reports its legal entity.
  - `Chain` honours `limits.Depth` instead of the fixed `MaxDepth` (`registry.go:221`).
- **C2: the Directory snapshot and suspended workspaces.**
  - The `Directory` used by `Seal` and `Activate` is one consistent snapshot, taken under the organizations read lock. It is not live `Node` calls, which could interleave with `PutParty`.
  - `Seal` and `Activate` refuse a workspace that was suspended after `Draft`.
- **C3: command codes.**
  - A not-found or state failure at `Seal` becomes a domain refusal with a stated violation, not `InternalError` (`relplans.go:404-408`).
  - An `ErrConflict` at activation reports the violation to the operator (`relplans.go:459-461`).
  - Both codes go into the console's `knownRules` (`live-model.ts:107`) with EN, KO and AR copy.
- **Settings.**
  - The two single-value decisions (account units per day = 1, missing history = hold) become constants plus HYB-453 register entries, not flags.
  - Depth stays a setting. Document that the minimum of 2 refuses account → unit → unit → legal entity.
  - Payer chains longer than 1 move to a follow-up ticket. The chain length stays 1 as a constant.
- **Residual, with a test.** `PutParty` can later register an identifier already used as an account. That breaks the binding rule in the active revision, and every later seal is then refused. A test pins this behaviour, and it is recorded as a residual.
- **Attribution gaps.** Days before the first entry and after the last also count as `gap`.
- **Tests added:**
  - a party ID from another workspace is refused as a target;
  - a workspace suspended between seal and activate;
  - a directory error during seal leaves the plan not rejected;
  - `legal_entity` for a unit with a hierarchy gap;
  - `gap` before the first entry and after the last;
  - an account ID registered after activation;
  - `PutParty` running concurrently with a seal, under `-race`.
- **Existing tests.** Server tests that seal arbitrary data directly are updated to valid data or to the new refusal: `orgtree_test.go:248-258`, `orgfilter_property_test.go:126-161` and `relplans_test.go:263-273`.
- **The legal-entity cycle detector** (`orgtree.go:198-248`) is kept as a defence, with a comment-free test showing it is unreachable under the new rules. It is not removed.

# Known gaps

- Once an account ID is registered as a party, every later relationship plan in that workspace is rejected as `binding`, because the binding rules run over the whole candidate. `TestActivationReportsBindingBrokenAfterSeal` pins this. It stays until a party-registration command refuses IDs already used in relationship revisions.
- `legal_entity` on organization rows is computed for rows of every kind, including payer rows. It always comes from the hierarchy chain and `Party.ParentID`, not from the row's own kind.
- `Chain` may return one entry more than the configured depth. This is harmless because every sealed revision has already passed the depth check.
