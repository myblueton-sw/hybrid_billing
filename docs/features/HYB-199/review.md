---
type: Review
title: HYB-199 review and verification record
description: Records the verification of HYB-199 step 1, the asset register with stated depreciation and lease schedules capped by the acquisition price, single backing of an entry by current versions and an external reference unique per workspace in modules/costpool, with literal tests, property tests and hand mutants; later steps append their own sections.
status: draft
ticket: HYB-199
updated: 2026-12-05
tags: [HYB-199, W-12, costpool]
sources:
  - resource: design.md
---

# Step 1. Asset register

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb1991`, branch `feat/HYB-199-step1` from main `f0986f0b`. Design: [design.md](design.md) 4.1 and 7.1. The independent financial and DBA change review returned APPROVE WITH CONDITIONS; see "Step 1 review outcome".

## Change

- `modules/costpool/register.go`: `RegisterAsset(workspace, Record, author)` records a pending revision of an asset: external reference, pool, kind, method (depreciation or lease), currency, acquisition price as `Cap`, evidence and stated entries `{From, To, Amount}`. Entries are whole-second periods within the period limit, normalised to UTC, sorted by `From` and may not overlap. Amounts and the cap are non-negative decimals of at most four places that the profile reads; the entries are summed exactly through the decimal primitive and a sum above the cap is `ErrInvalid`. A sum the profile cannot hold is `ErrLimit`.
- The entry key is `(asset, From)`, pinned as `entryKey` (length-prefixed asset and RFC 3339 UTC `From`); the revision print is pinned literally in `register_test.go`.
- `ApproveAsset` needs an approver other than the revision's author (`self_approval`); an approved revision retires the previous one, a newer registration replaces a pending one, and a repeat by the same approver returns the stored state while another approver is `ErrConflict`.
- Revisions may add entries or change unused ones. Once any entry of the asset is used, a revision that changes the kind or the cap (compared as stated text) is `asset_identity`, both at registration and at approval; before first use both may change. Changing or removing an entry cited by a version whose approval was recorded is `entry_in_use`, both at registration and at approval; changing the external reference, pool, method or currency is `asset_identity`. The kind may change.
- An external reference names one asset per workspace (`asset_ref_taken`, a conflict); another workspace may use it. Limits `Registered`, `Revisions` and `Entries` are added to `Limits`.
- A version's asset stores the number of the approved revision it was copied from. Putting the asset again into a draft after a newer revision was approved refreshes the copy (kind, acquisition and revision number) and touches the version; otherwise it is a repeat.
- `PutAsset` takes only the identifier. The asset must have an approved revision in the same workspace (`ErrRejected`), belong to the version's pool (`asset_in_other_pool`) and use its currency (`ErrRejected`); kind, method and acquisition are copied from the approved revision. A caller-stated kind, method or price is `ErrInvalid`.
- A depreciation or lease component states `Entry` (the `From` of the cited entry) and no amount; a stated amount, a missing entry, an entry with a fraction of a second or an entry on another kind is `ErrInvalid`. The cited entry must exist in the approved revision and cover exactly the version's period, else `ErrRejected`; the amount is taken from the entry.
- `RecordApproval` additionally refuses (`ErrRejected`) a version holding an asset copied from a revision that is no longer the approved one, a version whose cited entry changed in the approved revision since it was cited, or that is already backed by another current version of the pool other than the one this version supersedes (takeover). On success the cited entries are marked used; the mark is never cleared.
- `audit()` (unexported) checks the step 1 restore invariants: references and assets correspond one to one; every revision stays within its cap and identity; used entries are approved; an asset of a version belongs to that pool's register holding; a cited entry's period equals its version's; an entry backs at most one current version, is used and matches the approved print; the cited amounts of current versions per asset are at most the cap.

## Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/costpool` | empty |
| `go vet ./modules/costpool/...` | pass |
| `GOARCH=386 GOOS=linux go vet ./modules/costpool/...` | pass |
| `go test -race -count=1 ./modules/costpool` | pass |
| `go test -count=5 ./modules/costpool` | pass |
| `go build ./...`, `go vet ./modules/vmhistory/` (import boundary test) | pass |
| `git diff --check` | clean |

Literal acceptance (design 7.1, step 1): an asset of 20,000,000 with fifty entries of 400,000 is accepted and a fifty-first is refused; the March-style case takes the entry of the version's month and refuses a stated amount or another month's entry; two current versions cannot back one entry and a superseder takes it over; a used entry cannot change or be removed; an asset cannot move pools; the author approving is refused and a second actor approves; the HB-198 acceptance case on registered assets still gives 720,000, 240,000 and 240,000; a second asset with the same external reference is `asset_ref_taken` and another workspace may reuse it; the audit detects each of eleven seeded breaks of the invariants.

Property tests: the existing random history test now registers and approves assets for each version and runs the audit at its checkpoints. A new test runs 200 seeds of 60 steps over two shared assets with random revisions (some over the cap), approvals by the author or another actor, and versions that cite entries, supersede current versions and race approvals of changed entries. A small model predicts the register and approval outcomes (`over cap`, `entry_in_use`, `self_approval`, repeats) and stale-entry refusals; after every step the audit runs and public reads confirm that no entry backs two current versions and that the cited amounts per asset stay at or below the approved cap. Minimum reach counts are asserted for each outcome, including takeover and stale refusal.

Changed HB-198 figures, intended: because depreciation and lease amounts now come from register entries and are always known, the price-known counts of the existing acceptance cases change from `prices=1/1` to `prices=2/0` and from `prices=0/1` to `prices=1/0`. No total, share or asset sum changes.

Hand mutants (31, all killed): cap comparison, `cited` not called, double backing ignored, takeover exception removed, stale entry accepted, entry period unchecked, pool unchecked, unapproved asset accepted, reference uniqueness removed, self approval allowed, `entry_in_use` at registration and at approval removed, used mark removed, pool identity removed, entry overlap allowed, stated amount allowed, amount not taken from the entry, audit double backing removed, audit cap sum removed, entry key zone, asset limit, entry limit; after review: kind and cap freeze removed at registration and at approval, cap not frozen, kind not frozen, freeze applied before first use, stale asset copy accepted, refresh on a second put removed, refresh keeping the old kind and acquisition, refresh not touching the version.

## Deviations and limitations

1. Step 6 (`Op` and `Restore`) does not exist yet, so the step 1 restore invariants are the unexported `audit()` run by the tests, for `Restore` to call when it is built. The format pin is a literal pin of `entryKey` and of the revision print, not of an `Op` encoding.
2. Register writes do not move a pool's sequence number. An entry is "used" once a version citing it has its approval recorded, and stays used after that version is withdrawn or superseded.
3. The kind may change between revisions until the first entry is used (condition C1); the design did not state when it freezes.
4. No entry can back two current versions only through takeover; because current versions of one pool never overlap and an asset belongs to one pool, the double-backing check in `RecordApproval` is defence in depth next to the overlap check, and the property test confirms the invariant rather than finding a separate path to it.
- A registration identical to the pending revision returns that revision's number before the identity checks, as a repeat; such a revision may then be unapprovable.
- An approval that retires a revision does not check unused entries cited by draft versions; those drafts are refused at `RecordApproval` as stale.

## Pins carried to step 6

- `Op` encodings for `RegisterAsset` and `ApproveAsset`: entries sorted by `From`, times as RFC 3339 UTC whole seconds, and amounts and the cap as their stated texts.
- Revision numbering from 1 per asset, with the `Replaced` transition when a newer registration replaces a pending revision and the `Retired` transition when a newer revision is approved.
- The used set is derived on replay from `RecordApproval` ops and is never stored.
- `Restore` runs every `audit()` invariant and answers `ErrConfig` on any violation.

## Step 1 review outcome

The independent financial and DBA change review of commit 9077dd4a returned APPROVE WITH CONDITIONS. All three conditions are taken in the amended commit:

- C1. Kind and cap freeze at first use: `holding.frozen` refuses `asset_identity` in `RegisterAsset` and `ApproveAsset`. Tested by `TestKindAndCapFreezeAtFirstUse`; five mutants killed.
- C2. A stale asset copy is refused: the version's asset stores the approved revision number, `RecordApproval` refuses a copy whose number is no longer approved, and putting the asset again refreshes it. Tested by `TestAStaleAssetCopyIsRefused`, the adjusted `TestEntriesInUse` and the `record/stale_copy` reach of the register property test; four mutants killed.
- C3. This record: the changed HB-198 price-known figures, the step 6 pin list, deviations 1 to 4 and this section.
