---
type: Review
title: HYB-199 review and verification record
description: Records the verification of HYB-199 steps 1 to 7, the asset register with stated depreciation and lease schedules capped by the acquisition price, single backing of an entry by current versions and an external reference unique per workspace in modules/costpool, with literal tests, property tests and hand mutants; later steps append their own sections.
status: draft
ticket: HYB-199
updated: 2026-12-05
tags: [HYB-199, W-12, costpool, allocation]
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

# Step 2. The approval document and actors

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb1992`, branch `feat/HYB-199-step2` from main `1c28c566`. Design: [design.md](design.md) R4, 4.2, 5 and 7.2. Financial and tenant review are required and have not yet been performed.

## Change

- `Open`, `PutAsset`, `PutComponent`, `SetBasis` and `Withdraw` take a final `actor`, a valid identifier, else `ErrInvalid`. A version keeps its opener, the set of actors whose write changed it (a new asset, the refresh of a stale asset copy, a new component, the basis) and the actor of the withdrawal. Repeats record no actor. A write by a new actor beyond `Limits.Components + Limits.Assets + 2` writers is `ErrLimit`.
- `Approval` becomes `{Approver, Reference, Document{Artifact, Digest, RetainUntil, FinalDays}}`. The artifact is an identifier, the digest is 8 to 128 lower-case hexadecimal characters (the evidence registry's rule), `RetainUntil` is a whole second and `FinalDays` is 0 to 36,600; anything else is `ErrInvalid`. The module stores the reference and never resolves it.
- `RecordApproval` refuses `self_approval` when the approver is the opener or a writer. It refuses `document_retention_short` (wrapping `ErrRejected`) when `FinalDays` is 0, meaning the final retention policy is unavailable, or when `RetainUntil` is before the version's period end plus `FinalDays` days. `RetainUntil` is stored in UTC.
- A repeat compares the approver, the reference, the artifact and the digest; another value of any of them is `ErrConflict`.
- `View` carries `Attestation: operator_attested` once the approval is recorded, and `Opener`, `Writers` (sorted, copied) and `WithdrawnBy`.
- `audit()` also checks that no recorded version's approver opened or wrote it and that writers stay within the bound.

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

Literal acceptance (design 7.2): an approval without a document, or with a malformed artifact, digest, retention or final days, is invalid before the version is looked up; the opener and each writer recording are refused `self_approval` and an actor whose write was only a repeat succeeds; repeats compare the document, and a different artifact or digest conflicts while a different retention repeats; the actor of every write is kept in the view, including the writer of a refreshed asset copy and the withdrawer; the view carries `operator_attested` only after recording; retention exactly at the period end plus the final days is accepted, one second short or with no policy is `document_retention_short`.

Property test: the random history test (now 360 seeds) uses two operators for opening and writes and approves mostly as a third actor and sometimes as an operator. The model predicts `self_approval`; every checkpoint reads each recorded version and asserts the attestation and that the approver is neither the opener nor among the writers. Reach minimums: 50 self-approval refusals and 300 recorded versions checked apart.

Hand mutants (34, all killed): opener or writer allowed to approve, the self-approval check removed, the writer of a new asset, a refreshed copy, a component or the basis not kept, the writer bound removed or counting a known writer again, repeats ignoring the approver, artifact or digest, no policy accepted, retention measured from the period start, final retention ignored, retention off by a second, zero, fractional or unnormalised retention accepted, negative or unbounded final days, artifact or digest unchecked, digest length and alphabet bounds, attestation missing or shown on a draft, withdrawer, opener and their validation not kept, and both new audit checks removed.

## Deviations and limitations

1. Retention is checked on stated metadata: the server passes the bundle's `RetainUntil` and the `final` policy period in days (`FinalDays`, 0 when the policy is unavailable). Building the pool-approval bundle, resolving the artifact (`evidence_stale`) and mapping `document_retention_short` to `prerequisite_failed` are server steps (8a).
2. A repeat does not compare `RetainUntil` or `FinalDays`, since a retried server call computes a new retention for the same document.
3. The rechecks of the document before charge approval (`approval_document_unavailable`) belong to the server and steps 8a and 11; the module exposes the stored artifact and digest in the view for them. No module recheck hook is assigned to step 2.
4. The module uses `self_approval`; the server maps it to `self_approval_denied` (design 5).
5. `Row` in the version list does not carry the attestation; the version view does.

## Step 2 review outcome

Independent financial and tenant review of c02db517: APPROVE WITH CONDITIONS, no pre-merge code change. One person cannot both prepare and approve: the opener and every writer are refused, a recorded version refuses further writes, refreshing a stale copy makes the actor a writer, and the writer bound fails closed. Retention is correct at its boundaries, assuming a UTC-midnight period end. Deviations 1 to 5 are accepted. A repeat does not extend retention: the first stored retention stands.

Conditions for step 8a:

1. `Artifact` and `Digest` come from the stored evidence or bundle artifact of the same workspace; the server computes the digest and never takes it from input.
2. `RetainUntil` and `FinalDays` come from the artifact store's retention record and the workspace final-retention policy, never from the request body.
3. The approver is the session human of the same workspace holding the approval right; `self_approval` maps to `self_approval_denied`.
4. `document_retention_short` and `self_approval_denied` join the server refusal list.

# Step 3. Measured basis and the remainder rule

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb1993`, branch `feat/HYB-199-step3` from main `628ecd37`. Design: [design.md](design.md) R3, R8, 4.3 and 7.3. The independent financial and public-contract review returned APPROVE WITH CONDITIONS; see "Step 3 review outcome".

## Change

- `modules/allocation/residual.go` adds `FloorResidualV1(ResidualRequest{Request, Residual})`, algorithm `floor_residual_v1`. Every target receives the floor of its exact proportion in quanta, taken on the magnitude of the quantized total, and every quantum left over goes to the named residual target. A residual that is not among the targets is `ErrResidualTarget`; other refusals equal those of `LargestRemainderV1`. The result embeds `Result` and adds `Residual` and `Leftover`. `allocation.go` and its tests are unchanged.
- `costpool` allocates every basis with `FloorResidualV1`. The residual target is the `msp` target with the least identifier (ASCII bytewise). A stated basis without an `msp` target is refused `msp_target_missing` (wrapping `ErrInvalid`); its weight may be 0.
- `SetMeasuredBasis(workspace, pool, version, MeasuredBasis{ID, Capacity, Targets[{ID, Bearer, Quantity, Idle}], Provenance[{Record, Revision}]}, actor)` writes a basis with measure `measured_energy`. Quantities are non-negative whole numbers (microjoules) in canonical text, without leading zeros except `0` itself, or empty; the capacity follows the same rule. `:idle` must be idle and borne by `msp` and is the residual target; `:unattributed` must be borne by `unattributed`; every other target is borne by `organization` and not idle. A basis without `:idle` is `msp_target_missing`. When every quantity is known they must add up to a positive capacity exactly. A quantity or capacity beyond the decimal profile, or a sum the profile cannot hold, is `ErrLimit`, judged after every form check. Provenance is bounded by the new `Limits.Provenance`, has unique records with revisions of at least 1, and is sorted and printed into the basis digest, so another provenance is a conflict. `SetBasis` refuses `measured_energy`, so weights cannot be typed for it.
- With any quantity empty the basis is stored held: `View.Held` is `weight_not_known`, `View.WithoutWeight` counts the targets without a weight, `Targets` shows empty weights, and `RecordApproval` refuses `weight_not_known` (wrapping `ErrRejected`) before any allocation, so a held basis never yields shares or figures. The capacity may be empty while held. A held basis is left by withdrawing the version.
- `Figures` adds `Rounding` (the leftover), `ResidualTarget` and `Residual`: the idle shares plus the rounding when the residual target is not itself idle, so idle and rounding are reported as one msp residual without counting the rounding twice.

## Changed HB-198 results, intended

The rounding rule changes from largest remainder to floor with the remainder to `msp`. In the existing tests: `shares("1", "1", "1")` over 100 gives `t1=33 t2=33 t3=34` instead of `34 33 33` (design acceptance); seven over weights 0.5, 0.25 and 0.25, all `msp`, gives `t1=5 t2=1 t3=1` instead of `3 2 2`, since every target is `msp` and the least identifier takes the remainder; 200 equal targets over 33,450 give 167 each and 217 to `t000`, the least `msp` identifier, instead of 167 or 168 each. Test bases with fewer than three weights gain an `msp` target of weight 0. Every other figure is unchanged.

## Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/costpool modules/allocation` | empty |
| `go vet ./modules/costpool/... ./modules/allocation/...` | pass |
| `GOARCH=386 GOOS=linux go vet` on both | pass |
| `go test -race -count=1 ./modules/costpool ./modules/allocation` | pass |
| `go test -count=3` on both | pass |
| `go test` of rating, erpledger, commitment and sharedpool (other users of `LargestRemainderV1`) | pass |
| `go build ./...`, `go vet ./modules/vmhistory/` | pass |
| `git diff --check` | clean |

Literal acceptance (design 7.3): quantities 600, 200, 150 and 50 (idle) over 1,000 allocate 1,200,000 as 720,000, 240,000, 180,000 and 60,000; one empty quantity stores a held basis whose record is refused `weight_not_known`, and `Version` counts the missing weights; a sum different from the capacity is invalid; `:idle` must be borne by `msp` and `:unattributed` by `unattributed`; weights typed for this measure are refused; provenance is in the digest (another record or revision conflicts, order does not); weights 1 and 1 for two organisations and 1 for `msp` over 100 give 33, 33 and 34, and a basis without an `msp` target is refused `msp_target_missing`.

Property tests:

- `allocation`: 3,000 drawn requests (the existing generator) with a random residual target. Refusals equal those of `LargestRemainderV1`, and so do the quantized total, the rounding component and the denominator. The shares add up to the quantized total. Every target except the residual gets exactly the floor of its exact proportion, and the residual gets at least its exact share. The leftover is fewer quanta than there are targets, and the result does not depend on the target order.
- `costpool` random histories: every recorded version checks that each non-residual share is the floor of its exact share, that the residual's excess over its floor equals `Figures.Rounding`, and that `Residual` is the idle shares plus the rounding when the residual target is not idle. The model refuses bases without `msp`. A minimum of 100 roundings is asserted.
- Measured bases: 400 random bases, some with unknown quantities. A held basis is always refused `weight_not_known` and has no shares or figures. Otherwise the total is conserved, no organisation or unattributed share exceeds the floor of its exact share, and `:idle` is never below its exact share. Minimums are asserted for held bases, records, roundings and floored organisations.

Hand mutants (27, 26 killed):

- `allocation`: the leftover to the first target, rounding instead of floor, the leftover's sign, a missing residual accepted, and the algorithm name.
- The residual choice: never finding it, or taking the last `msp` target.
- The `msp` check removed, a held basis recorded, the rounding added twice, the rounding not reported.
- The measured basis: the capacity sum unchecked, a zero capacity, the idle mark, the bearers of `:unattributed` and `:idle`, the `:idle` target optional.
- Provenance: not printed, not sorted, a record repeated, revision zero, unbounded.
- Held and missing weights not shown, or the count not kept; provenance shared with the view.

The survivor is the leftover bound `>= len` relaxed to `> len`. It is equivalent, because the sum of floors is always more than the units minus the number of targets.

After review (10, all killed): a leading zero allowed, `0` refused, the capacity form unchecked, a quantity beyond the profile, a sum overflow or a capacity beyond the profile answered as malformed or ignored, the bound ignored, a held capacity left unbounded, a zero capacity and an unchecked capacity sum.

## Deviations and limitations

1. The design's `Measured` type is named `MeasuredBasis`, because `Measured` is already the power grade.
2. Several `msp` targets are allowed in a stated basis. The one with the least identifier takes the remainder; the design says "the basis's `msp` target" without settling this case.
3. `msp_target_missing` wraps `ErrInvalid`, a refusal of the form of the basis; `weight_not_known` wraps `ErrRejected`.
4. Quantities are bounded by the decimal profile as weights are; a quantity beyond it is `ErrLimit`. Microjoule totals of a large site need a profile wide enough for them (step 10).
5. A held basis may state a capacity or none; it is printed either way.

## Public contract of step 3

- `modules/allocation`: `FloorResidualV1`, `ResidualRequest{Request, Residual}`, `ResidualResult{Result, Residual, Leftover}`, `ResidualAlgorithm = "floor_residual_v1"` and `ErrResidualTarget`. `LargestRemainderV1` and its types are unchanged.
- `modules/costpool`:
  - `MeasuredEnergy`, `MeasuredBasis`, `MeasuredTarget`, `Provenance` and `SetMeasuredBasis`;
  - `IdleTarget` (`:idle`) and `UnattributedTarget` (`:unattributed`);
  - `ErrMSPMissing` (`msp_target_missing`, wraps `ErrInvalid`) and `ErrWeightNotKnown` (`weight_not_known`, wraps `ErrRejected`);
  - `Figures.Rounding`, `Figures.Residual` and `Figures.ResidualTarget`;
  - `View.Held`, `View.WithoutWeight` and `View.Provenance`.
- `Limits.Provenance` is required. This is breaking: a zero value makes the limits invalid and `NewRegistry` refuses them.
- Behaviour changes:
  - every stated basis needs an `msp` target, else `msp_target_missing`;
  - shares follow the floor-plus-residual rule instead of the largest remainder.

## Conditions carried forward

- Step 5: `charge_basis` and `cost_of_sale` uses refuse shares borne by `msp` or `unattributed`, and that refusal keeps a test.

## Step 3 review outcome

The independent financial and public-contract review of commit bffd4145 returned APPROVE WITH CONDITIONS. All three conditions are taken in the amended commit:

- C1. Canonical quantity text: `wholeNumber` refuses leading zeros except `0` itself, for quantities and the capacity. Tested by the forms `007` for a quantity and a capacity and by `TestCanonicalQuantitiesAndTheirBound` accepting `0`; three mutants killed.
- C2. Limit, not malformed: a quantity or capacity beyond the profile and a sum the profile cannot hold answer `ErrLimit` after every form check, so a malformed target or a missing `msp` target still answers first. Tested at twelve and thirteen digits, while held, for the sum, and for the order of judgement; seven mutants killed.
- C3. This record: the public contract list, the required `Limits.Provenance`, the two behaviour changes, the step 5 condition and this section.

# Step 4. Power covers, cited grades and direct components

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb1994`, branch `feat/HYB-199-step4` from main `e184b889`. Design: [design.md](design.md) R7, 4.4, C6 and 7.4. An independent financial and public-contract review is required before merge.

## Change

- Covers. `Spec.Covers []Cover{Kind, Source, ID, Excluding}` is part of the version print, sorted by kind, source and identifier with each exclusion list sorted, so the order stated does not matter. Kinds are `vcenter_source` (no `ID`), `host` (an `ID`) and `hawkeye_source` (no `ID`, no exclusions). A malformed cover, a cover stated twice, an exclusion repeated or a host excluding itself is `ErrInvalid`. Covers are bounded by the new `Limits.Covers`, and exclusion lists and stated inventories by the new `Limits.Hosts`. A version without covers keeps its step 3 print.
- `cover_incomplete` (wraps `ErrRejected`). A `host` cover must list every other host of its source in `Excluding`. The module checks this against a stated inventory, an `Inventory` port (`Hosts(workspace, source, from, to) ([]string, bool)`) set with `Registry.UseInventory`. Without a port, or for a source the port does not know, a `host` cover is `cover_incomplete`. Hosts in the exclusion list that the inventory does not name are allowed. The check runs at `Open` and again at `RecordApproval`, so a host that appears in between blocks the record.
- `cover_in_other_pool` (wraps `ErrRejected`). `Open` refuses a cover that overlaps, in time and scope, a cover of a non-withdrawn version of another pool in the workspace. Periods are half-open, so adjacent periods do not overlap. A `vcenter_source` cover overlaps every `vcenter_source` and `host` cover of the same source, whatever it excludes; two `host` covers overlap when they name the same host; `hawkeye_source` covers overlap only each other. Within one pool, overlap is allowed.
- `power_scope_missing` (wraps `ErrRejected`). `RecordApproval` refuses a version with a power component and no cover.
- `Covered(workspace, source, host, from, to)` answers `covered` or `none`. It answers `covered` when a non-withdrawn version with a power component overlaps `[from, to)` and has a cover of that source that names the host or does not exclude it. A `host` cover therefore also covers a host its inventory did not name when it was checked, such as a host added later; this keeps every host of a covered source counted by a pool rather than left uncovered. With `host` empty, any cover of the source counts.
- `grade_uncited` (wraps `ErrInvalid`). A `measured` power model must cite `claim:<id>` or `document:<id>`, else `PutComponent` refuses it. The module checks the form only; resolving the citation is server work (step 12). PUE is stored, printed and returned as stated, and never enters an amount. A test records the same version with PUE 1, 1.4 and 3.25 and gets identical shares and figures.
- Direct components. A power component whose source is `claim:<id>` must name `Component.Target`; no other component may. The target is printed, so a changed target is a conflict, and a direct component cannot be included in another component. At record the target must be an `organization` target of the basis, else `ErrRejected`. The total of the other summed components is allocated over the basis, and each direct amount is added to its target's share. `Share.Direct` shows the direct part. The self-check (shares sum to the total, class sums agree) is unchanged and now covers the added amounts.
- `audit()` also checks that no recorded power version lacks a cover, that no non-withdrawn version's cover overlaps another pool, and that every recorded direct component has an `organization` share showing its direct part.

## Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/costpool` | empty |
| `go vet ./modules/costpool/` | pass |
| `GOOS=linux GOARCH=386 go vet ./modules/costpool/` | pass |
| `go test -race -count=1 ./modules/costpool/` | pass |
| `go test -count=1 ./modules/...` | pass |
| `git diff --check` | clean |

Literal acceptance (design 7.4):

- A power component without a cover blocks the record with `power_scope_missing`, and a covered version records.
- A cover overlapping another pool's cover is refused; the same cover in the same pool, another month, another source or a withdrawn version is accepted.
- `Covered` is exact to the second at both ends of the period, holds for every host of a `vcenter_source` cover except the excluded one, and for a `host` cover holds for its host and any host it does not exclude.
- A `host` cover missing a host of the inventory is refused `cover_incomplete`.
- `measured` with a plain source is refused `grade_uncited`.
- A direct component of 100,000 for A in a pool of 1,200,000 with weights 60/20/20 gives A 100,000 + 660,000 = 760,000, and 220,000 each to B and C.
- A direct amount that is not a multiple of the quantum is refused.

Property tests:

- Covers: 300 random histories over three pools, two sources and four hosts, with random host and source covers, exclusion lists, power components and withdrawals. Every `host` cover with an incomplete exclusion list is refused `cover_incomplete`, and every refusal leaves the registry unchanged. For every source, inventory host and day, at most one pool covers the host. For those hosts and for a host outside the inventory, `Covered` answers `covered` exactly when a non-withdrawn power-bearing version covers it. Two pools may both cover a host outside the inventory, and the test asserts that this case occurs. Minimums are asserted for opened versions, refusals and covered answers.
- Conservation: 400 random versions with quanta 1, 0.1 and 0.01 and up to three direct components on two organisation targets. The shares add up to the total, each target's `Direct` equals the sum of its direct components, and the audit passes. At least 300 records are asserted.

Existing tests changed: the test limits gain `Covers` and `Hosts`. Tests that record power components now state a `vcenter_source` cover, and `measured` test models cite `document:` sources. The source scan expects seven source files. No figure changed.

Hand mutants (61, all killed): the citation prefix and identifier; every cover form check and bound; the sort keys and the exclusions in the print; the inventory port, an unknown inventory and the completeness rule; overlap by source, kind, host and period ends, withdrawn versions and the same pool; `Covered` for power, withdrawal, period ends, the host query, exclusions and its forms; the copy of covers in a view; the open and record checks; the target rules of a direct component; a direct target outside the basis or borne by `msp`; included components counted; the remainder allocated instead of the total; the direct part not added or not shown; and the three audit checks.

Simplified after mutants, because the removed checks were unreachable: `Covered` does not convert the zone of its bounds, and the per-amount and remainder quantum checks were removed. Quanta are powers of ten and the scale of a sum is the largest scale of its terms, so the existing check of the total's scale refuses any direct amount or remainder that is not a multiple of the quantum.

## Deviations and limitations

1. The stated inventory is a port on the registry (`UseInventory`) rather than a parameter of `Open` or `RecordApproval`. The server step binds it to vmhistory.
7. A host outside every inventory read so far may be covered by host covers of two pools; the single-pool rule holds for the hosts the inventory names.
2. Covers are checked against other pools at `Open` only. `RecordApproval` rechecks completeness against the inventory but not overlap, because overlap cannot arise after `Open`: covers are immutable, and every later `Open` is checked against them.
3. `Covered` with an empty host answers for the source as a whole, so any cover of the source counts.
4. A `hawkeye_source` cover never overlaps `vcenter_source` or `host` covers, even with the same source name.
5. A direct target outside the basis, or one not borne by `organization`, is refused at record (`ErrRejected`) and not at `PutComponent`, because the basis may be set later.
6. `grade_uncited` checks the citation's form only; whether the claim or document exists is server work.

## Public contract of step 4

- `modules/costpool`:
  - `Cover`, `CoverKind`, `VCenterSource`, `HostCover`, `HawkEyeSource`, and `Spec.Covers`;
  - `Inventory`, `Registry.UseInventory` and `Registry.Covered`, with `Covered` and `NotCovered` (`"covered"`, `"none"`);
  - `ClaimPrefix` (`claim:`) and `DocumentForm` (`document:`);
  - `Component.Target` and `Share.Direct`, both empty when unused; the server pins them as `omitzero` (step 8a);
  - `ErrCoverIncomplete`, `ErrCoverInOtherPool` and `ErrPowerScopeMissing` (wrap `ErrRejected`), and `ErrGradeUncited` (wraps `ErrInvalid`).
- `Inventory.Hosts` has no error path: `known == false` means the inventory of that source is unknown, and a `host` cover over it is `cover_incomplete`.
- `UseInventory` refuses a nil port, including a typed nil, with `ErrInvalid`, and a second call with `ErrConflict`, as `UseFormulas` does; the first port stays.
- The version print includes the sorted covers when there are any. A version without covers keeps its step 3 print.
- A direct target outside the basis, or one not borne by `organization`, is refused at record with plain `ErrRejected`.
- `Covered` answers `covered` for a host a `host` cover does not exclude, including a host the inventory did not name.
- `Limits.Covers` and `Limits.Hosts` are required. This is breaking: a zero value makes the limits invalid, and `NewRegistry` refuses them.
- Behaviour changes:
  - a version with a power component needs a cover to record;
  - a `measured` power model needs a cited source.

## Conditions carried forward

- Step 5: the step 3 condition stands. Direct shares are borne by `organization`, so they do not change it.
- Step 5: `Withdraw` refuses a version that has a taken share use; otherwise `Covered` would keep counting a version whose shares are in use, or stop counting one that was used.
- Step 8a: the server binds `Inventory` to vmhistory. A read that is unavailable answers `known == false`.
- Step 12: a pool power component stated for vCenter or host hardware inside a HawkEye-bound scope is refused, or must cite that scope's claim. Step 12 also resolves `claim:` and `document:` citations.

## Step 4 review outcome

The independent financial and public-contract review of commit 1577cea4 returned APPROVE WITH CONDITIONS, with C1 blocking. All five conditions are taken in the amended commit:

- C1. New hosts count as covered. `Cover.reaches` answers a `host` cover for its own host or any host it does not exclude. Tested by a `host` cover over inventory {h1, h2} that excludes h2: h1 and h3 are covered, h2 is not. The property model applies the single-pool rule to inventory hosts only and also checks a host outside the inventory. Of three mutants, two are killed. The survivor drops `cover.ID == host` and is equivalent, because a cover cannot exclude its own host.
- C2. The public contract above adds `Inventory.Hosts` without an error path, the `UseInventory` rules, covers in the print, plain `ErrRejected` for a direct target, the `Covered` answer for a new host and empty `Target` and `Direct`.
- C3. Carried forward above: the step 5 `Withdraw` rule, the step 8a inventory binding and the step 12 HawkEye scope rule.
- C4. `TestEveryQuantumIsAPowerOfTen` pins that every quantum `validQuantum` accepts is 10^-k and names `approve.go:158` on failure. Two mutants are killed: accepting 0.5, and accepting a fifth place.
- C5. `UseInventory` refuses an untyped nil, a nil map and a nil pointer with `ErrInvalid`, and a second call with `ErrConflict`, keeping the first port. All six mutants are killed.

# Step 5. Share uses

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb1995`, branch `feat/HYB-199-step5` from main `72d69b1d`. Design: [design.md](design.md) R5, R10, 4.5 and 7.5, and the conditions carried from steps 3 and 4. Independent financial and DBA review is required before merge.

## Change

- `modules/costpool/uses.go` adds share uses. A share is keyed by (pool, period start, period end, target), independent of the version, and holds at most one active use of any kind.
- `UseShares(workspace, pool, version, targets, Consumer{Kind, ID}, actor)` is all or none and returns `Counted{Version, Sequence}`.
  - Kinds are `charge_basis`, `cost_of_sale` and `pool_balance`.
  - A `pool_balance` use states no targets and takes every share of the version, including `msp` and `unattributed`. The other kinds name at least one target, up to `Limits.Targets`, without repeats.
  - The version must be current and be the version `Counting` returns for its exact period, else `ErrRejected`.
  - `charge_basis` and `cost_of_sale` refuse a share borne by `msp` or `unattributed`, or a target outside the version, with `ErrRejected`. This is the step 3 condition, and its test is kept.
  - A key already in use is `share_in_use` (`ErrShareInUse`, wraps `ErrRejected`), and nothing is taken.
  - A consumer takes one set of shares. Its repeat with the same version and targets returns the recorded sequence; anything else is `ErrConflict`.
- The pool sequence is recorded on each use and returned, for audit only. The recheck is "`Counting` still returns this version", which the server performs with `Uses` and `Counting`. Taking a use does not raise the sequence. This replaces the HB-198 idea of detecting a use by comparing sequence numbers.
- `Withdraw` of a version with an active use, and `RecordApproval` of a version that names a superseded version with an active use, are refused `share_in_use`. So a used version stays current, and the step 4 `Covered` read keeps counting it (step 4 condition).
- `ReleaseShares(workspace, consumer, actor)` releases every use of a consumer and returns the count; releasing a consumer without uses returns 0. The server calls it on the consumer's own events.
- Two-person stranded release (B1):
  - `ProposeRelease(workspace, consumer, Stranded, actor)` records the proposer. A repeat by the same actor is accepted; another proposer is `ErrConflict`.
  - `ApproveRelease(workspace, consumer, Stranded, actor)` needs a proposal (else `ErrRejected`) and an approver other than the proposer (else `self_approval`). It releases the uses and returns `Release{Consumer, Proposer, Approver, Reason: consumer_missing, Uses}` for the journal.
  - Both steps take the server's findings as a stated fact, `Stranded{ConsumerMissing, ClaimsClear}`. Unless both are true, they are refused `invalid_stage` (`ErrNotStranded`, wraps `ErrRejected`). A consumer without uses is `ErrNotFound`.
  - Any release of a consumer also drops its pending proposal.
- Reads: `Uses(workspace, pool, version)` lists the active uses held by that version in target order, and `UseOf(workspace, consumer)` returns a consumer's uses and its pending proposer.
- `audit()` checks that every use is held by a current version of its exact period, that the share exists and has an allowed bearer, that keys and consumers agree one to one, that no consumer is empty, and that every proposal has uses.
- `Counting` uses the same lookup as `UseShares` (`pool.counting`). Its behaviour is unchanged.

## Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/costpool` | empty |
| `go vet ./modules/costpool/` | pass |
| `GOOS=linux GOARCH=386 go vet ./modules/costpool/` | pass |
| `go test -race -count=1 ./modules/costpool/` | pass |
| `git diff --check` | clean |

Literal acceptance (design 7.5):

- A second use of a share by any kind is refused `share_in_use`, including a pool balance over a used share and a share under a pool balance.
- A use of a draft, superseded or withdrawn version is refused.
- Withdrawal and supersession of a used version are refused and accepted after release; `Counting` still returns the used version meanwhile.
- `pool_balance` takes the whole version.
- `msp` and `unattributed` shares are refused for `charge_basis` and `cost_of_sale`.
- The recorded sequence is returned and repeated.
- Race: eight goroutines, alternating `charge_basis` and `cost_of_sale`, use one share 50 times; exactly one wins each time, and the others get `share_in_use`.
- The stranded release needs two distinct actors and returns both, with reason `consumer_missing`. It is refused while the consumer exists or a claim depends on it, at both steps.

Property test: 300 random histories of 40 steps mix recording (with supersession), withdrawal, uses of all kinds, releases, proposals and approvals with random findings and actors. After every step:
- the audit passes;
- no share key is used twice across versions;
- every used version is current;
- a withdrawal or supersession of a used version is refused `share_in_use`;
- a successful approval always follows a proposal by another actor, with both findings true;
- a consumer's uses disappear only by a release.

Minimums are asserted for uses taken, `share_in_use` refusals, guarded withdrawals and supersessions, and two-person releases.

The source scan bans the word "sale" in costpool sources; it now ignores the use kind `cost_of_sale` (`CostOfSale`), which the design names, and expects eight source files.

Hand mutants (49, all killed):
- the forms of targets, kinds, consumers and actors, and the target bound;
- the copy of the caller's targets;
- the repeat rules;
- the current-version check;
- the bearer and unknown-target checks, and a balance limited to organisations;
- the key check, the key fields and the stored consumer;
- the recorded and returned sequence;
- the release of keys and proposals;
- each stated finding;
- proposals, approval by the proposer, a missing proposal, the reason and the recorded actors;
- the `Uses` filter and the proposer read;
- the withdrawal and supersession guards;
- every audit check, and the audit call.

## Deviations and limitations

1. The two release findings, that the consumer is missing and that no pinned or confirmed claim application depends on it, are a stated fact (`Stranded`) passed by the server at both steps, not a port. The server evaluates them under `s.domain` (steps 9a and 11), where the claims ledger and candidates live. This keeps the module free of claims and candidates.
2. The module names the refusal `invalid_stage` because the design does; the server maps it to its own `invalid_stage`.
3. The design does not name the refusal for a bearer, a target outside the version or a version that is not current; they are plain `ErrRejected`.
4. Uses are in memory; journaling them is step 6. `Release` carries what the journal needs.
5. `ReleaseShares` takes an actor for the journal but does not check rights; the server does.
6. No new limit: a consumer holds at most `Limits.Targets` uses, and active keys are bounded by the shares of current versions.

## Public contract of step 5

- `modules/costpool`:
  - `UseKind` with `ChargeBasis`, `CostOfSale` and `PoolBalance`; `Consumer`, `Use`, `Stranded`, `Release` and `ConsumerMissing` (`consumer_missing`);
  - `UseShares`, `ReleaseShares`, `ProposeRelease`, `ApproveRelease`, `Uses` and `UseOf`;
  - `ErrShareInUse` (`share_in_use`) and `ErrNotStranded` (`invalid_stage`), both wrapping `ErrRejected`.
- Behaviour changes: `Withdraw` and supersession of a used version are refused `share_in_use`. Nothing else changes for registries without uses.

## Conditions carried forward

- Step 6: journal uses, releases and proposals, and re-judge on restore that a share key has at most one active use and every use cites a current version.
- Steps 9a and 11: the server evaluates `Stranded` under `s.domain`, checks `withdraw_cost_pool` for the proposer and `record_cost_pool_approval` for the approver, and rechecks `Counting` against a use's version before relying on it.

## Step 5 review outcome

Independent financial and DBA review of ef4008fa: APPROVE WITH CONDITIONS, no pre-merge change. A share cannot be used twice within one process: one key per pool, period and target, all-or-none uses, and a used version can be neither withdrawn nor superseded. msp and unattributed shares cannot reach `charge_basis` or `cost_of_sale`. Separation of duties holds for the stranded release. Deviations 1 to 6 are accepted under the conditions below.

Optional hardening carried to step 6: `inUse` compares the version number, so a superseded version can be withdrawn while the current one is used (F2); `UseShares` refuses an empty target set (F3); `auditUses` also checks one pool and version per consumer, sorted unique targets, `Sequence` not above the pool sequence and a valid proposer.

Conditions for the server and step 6:

1. `ReleaseShares` is called only from the consumer's own void or cancel path, after its charge, cost-of-sale or balance entry is reversed in the same domain-locked command, with the rights check there; never as a free user action.
2. `UseShares` is not wired to the server before step 6 journals each use, release, proposal and approval before applying it, and replay rebuilds the keys and runs `audit` including `auditUses`, failing closed.
3. The server computes `ConsumerMissing` and `ClaimsClear` itself at both propose and approve under the domain lock, in the same workspace, with the session human actor; `self_approval` and `invalid_stage` map to refusals.
4. The server derives the consumer kind and identifier from the actual consumer entity; only the pool balance path passes `pool_balance`.
5. Step 6 adds a proposer cancel or drops a proposal whose facts are false at approval, and gives `ReleaseShares` a release record.
6. Step 6 pins whole-second UTC periods in the key, one current version per period, the target order in a use, and `Sequence` as audit only.

# Step 6. Journal ops and replay

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb1996`, branch `feat/HYB-199-step6` from main `c1b75dbd`. Design: [design.md](design.md) 4.6 and 7.6, the step 1 pins and the step 5 conditions. Pattern: the HYB-215 step 3 claims journal. DBA review is required before merge.

## Change

- `op.go` adds `Op{Kind, At, Workspace, Actor, Pool, Number, Spec, Asset, Component, Basis, Measured, Approval, Reason, Record, Targets, Consumer, Stranded, Inventory}`, the `Recorder` port, the strict `DecodeOp`, and `ErrJournal`, `ErrNotRecorded` and `ErrConfig`.
- Every write that changes state records one op of fourteen kinds: `open`, `asset`, `component`, `basis`, `measured_basis`, `approval`, `withdraw`, `register`, `asset_approval`, `use`, `release`, `release_proposal`, `release_approval` and `release_cancel`. A repeat or a refusal records nothing.
- Each write is judged, then recorded, then applied. A recorder that answers `ErrNotRecorded` refuses that write and changes nothing. Any other recorder failure answers `ErrJournal`, changes nothing, and marks the registry failed, so every later write is refused `ErrJournal`. `Failed()` reports this.
- Ops record the normalized request: whole-second UTC periods and times, sorted covers and exclusions, basis targets sorted by identifier, sorted provenance, register entries sorted by `From` with amounts and the cap as stated texts, and use targets sorted. A pool balance records no targets. The op time is the registry's time of the write, `At`.
- Ports are not asked on replay. Each inventory answer used by `Open` or `RecordApproval` is recorded in the op's `Inventory` list in the order it was asked. On replay the answers come from the op, so the restored registry needs neither the port nor the clock. The stated release facts are recorded in `Stranded` and passed back to the same judgement on replay.
- `Restore(ops, recorder)` runs only on a registry with no state, no failure and no recorder that has never read its clock. It replays each op through the public write with the op's time as the clock, and the write must rebuild a byte-identical op (JSON). Otherwise the restore is refused, and so it is if an op is refused, changes nothing, carries a time that is zero, not UTC or earlier than the last, or names an unknown kind. After replay it runs `audit()`, including `auditCovers` and `auditUses`. Any failure answers `ErrConfig` and marks the registry failed. The recorder is attached only after a successful restore. A registry that will never be restored attaches a recorder with `Restore(nil, recorder)`.
- JSON names are pinned on `Spec`, `Cover`, `Component`, `Power`, `Basis`, `Target`, `MeasuredBasis`, `MeasuredTarget`, `Provenance`, `Approval`, `Document`, `Record`, `Entry`, `Consumer` and `Stranded`. Optional members are `omitzero`.
- `audit()` also checks that the current versions of a pool do not overlap, so one version is current per period.
- Step 5 hardening:
  - `inUse` compares the version, so a superseded version can be withdrawn while its successor is used (F2);
  - `UseShares` refuses an empty set of shares (F3);
  - `auditUses` also checks one pool and one version per consumer, targets sorted and unique, `Sequence` not above the pool sequence, and a valid proposer;
  - `CancelRelease(workspace, consumer, actor)` lets the proposer withdraw a pending proposal (another actor gets `ErrRejected`, a consumer without uses `ErrNotFound`, no proposal is a no-op);
  - `ReleaseShares` returns a `Release` record with the actor, the reason `consumer_event`, any proposer and the released uses. `Release` gains `Actor`; a two-person release sets it to the approver.
  - `UseShares` no longer creates a workspace's use book before judging, so a refused use leaves no state.
- `UseInventory` no longer reads the clock, so it can be called before `Restore`.

## Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/costpool` | empty |
| `go vet ./modules/costpool/` | pass |
| `GOOS=linux GOARCH=386 go vet ./modules/costpool/` | pass |
| `go test -race -count=1 ./modules/costpool/` | pass |
| `git diff --check` | clean |

Tests:

- **Format pins:** `TestOpFormatPins` pins the JSON of the first op of each of the fourteen kinds, live and after a decode and encode. `TestMemberFormatPins` pins a direct power component, a model without a source, a plain component, a whole-source cover, a spec without covers, a basis, the entry key `(asset, From)` and the `operator_attested` label. `DecodeOp` refuses unknown members and trailing data.
- **Replay equals live everywhere:** every test harness, and every registry of the random model histories, journals all writes. At the end of each test whose live state passes the audit, the journal is decoded, restored into a fresh registry, and its full state dump must equal the live one. This covers every unit and property test of the package.
- **Prefixes and corruption:** `TestRandomHistoriesRestoreFromAnyPrefix` runs 4,000 seeded model histories of 30 steps. A prefix cut at a random step restores to exactly the live state at that step. One corruption per history (another actor, a repeated op, or a version number moved) is refused `ErrConfig`.
- **Restore without ports or clock:** every op kind restores with a clock and an inventory that are never called, and `Covered` answers as live.
- **Broken journals:** a dropped registration, a repeated op, earlier, zero and zoned times, an unknown kind, each kind without its payload, another workspace, missing, changed, extra or misattributed inventory answers, false release facts, another approver, an unknown withdraw reason, an `msp` share in a use and another use time are all refused `ErrConfig`. Swapping two ops with different times never restores the same state.
- **Crafted invariant breaks:** appended to a valid journal, each crafted stream is refused `ErrConfig`. The streams cover a second use of a share, a use of an `msp` share, withdrawal of a used version, an overlapping current version, an entry backing two versions, an entry over the cap, an external reference twice, an asset in another pool, a cover in two pools, a cited entry of another period and a release approved by its proposer.
- **Recorded before applied:** for every op of the every-kind journal, a recorder refusal leaves the state unchanged. `ErrNotRecorded` leaves the registry open and the retry records once. Any other failure answers `ErrJournal`, fails the registry and refuses the retry.
- **Preconditions:** a second restore, a restore after a read, after a write or after a registration, a nil or typed-nil recorder and a nil registry are refused. Repeats record nothing. A recorder that mutates its op cannot change the registry.

Hand mutants (48, 45 killed, 3 equivalent). They cover:
- the op time, recorded answers, the byte comparison, a failed registry, `ErrNotRecorded`, a kept failure and strict decoding;
- the answer source, consumption and record, the port without answers, and the port or clock used on replay;
- the restore preconditions (recorder, pools, register, reads), halting and each time and refusal rule;
- the payload checks, the copies of covers and power in an op;
- `inUse` and the version, the empty balance, the stored book, a release of nothing, the release proposer, a repeated proposal, and cancel without a proposal, by another actor, keeping the proposal or for a consumer without uses;
- each new audit check, the op kind and an unbuilt registry.

The three survivors are equivalent:
- the audit after replay removed, because every invariant is also judged during replay (deviation 5);
- the earlier-time check removed, because the rebuilt op then fails the byte comparison (deviation 4);
- `<=` relaxed to `<` in the target order of a consumer, because a repeated target shares one key, which the key check refuses.

Simplified after mutants: a separate mismatch flag, a `restored` flag and a rounding comparison of the op time were removed. Each was unreachable, because the write's error, the attached recorder or failure, and `Round(0)` already decide those cases.

## Deviations and limitations

1. `Restore(nil, recorder)` is how a new registry attaches its recorder, as in claims. There is no separate `UseRecorder`.
2. Ops record the normalized request rather than the caller's text. For a register op the step 1 pin holds: entries sorted by `From`, whole-second UTC times, and amounts as stated.
3. The used set, revision states (`Replaced`, `Retired`), sequences, shares and figures are not recorded; they are rebuilt by replay, as the step 1 pin requires.
4. `Restore` checks that op times do not go backwards. Since the registry's time never goes backwards and the op time is rebuilt from it, an earlier time would also fail the byte comparison; the explicit check names the cause.
5. The audit after replay is defence in depth: every invariant is also judged by the writes during replay, so no journal accepted by the judgements has been found that the audit refuses.
6. `CancelRelease` is proposer-only. A proposal left by a departed proposer is removed by the consumer's own release.
7. The design's 4.6 invariant "an asset belongs to one pool" holds through the register's pool identity and `asset_in_other_pool`; the audit checks it as in step 1.

## Public contract of step 6

- `modules/costpool`:
  - `Op`, the fourteen `Op*` kind constants, `Answer`, `Recorder`, `DecodeOp`, `Restore`, `Failed`, `CancelRelease` and `ConsumerEvent` (`consumer_event`);
  - `ErrJournal`, `ErrNotRecorded` and `ErrConfig`;
  - JSON tags on the request types listed above. These are new: no JSON encoding of these types existed.
- Breaking:
  - `ReleaseShares` returns `(Release, error)` instead of `(int, error)`;
  - `Release` gains `Actor`.
- Behaviour changes:
  - a superseded version whose successor is used may be withdrawn;
  - a write after a journal failure is refused `ErrJournal`.

## Conditions carried forward

- Step 8a: the server recorder writes before memory changes and stops writes (503) on a failed append. It restores with the stored journal before serving, and binds `Inventory`; the journal carries the answers.
- Steps 9a and 11: `CancelRelease` is wired with the proposer's right; `ReleaseShares` keeps the step 5 condition 1.

## Step 6 review outcome

Independent DBA and financial review of 9cf7b6a2: APPROVE WITH CONDITIONS, no pre-merge change. All 14 writes are judged, recorded and then applied; recorded inventory answers are complete and faithful, so a replayed answer cannot differ from the one judged live; replay reads neither the clock nor the port; failure is fail-closed as in the claims journal. The step 5 conditions S2, S5, the release record and the hardening are met; S1, S3 and S4 stay with the server. The three survivors are equivalent and the post-replay audit stays as a regression guard.

Conditions for step 8a:

1. `ReleaseShares` is called only from the consumer's own void path inside the same domain-locked command that reverses its entry, with the rights check there; the returned `Release` record is persisted or shown in the audit view.
2. At startup `UseInventory`, then `Restore(ops, recorder)` with a non-nil recorder even for an empty journal, before any read or write; after `ErrConfig` or `Failed()` reads and writes answer 503.
3. The recorder uses `appendjournal` with `DropTorn`, `DecodeOp` and a kind check, appends and syncs synchronously with no callback and no retry, admits the largest op the limits permit (covers with full host lists, a record with every entry), refuses before writing as `ErrNotRecorded`, and reports `ErrJournal` as an unknown outcome.
4. The server computes the stranded facts at propose and approve under the domain lock for the same workspace and the session human, derives the consumer from the real entity, and maps `share_in_use`, `invalid_stage`, `self_approval_denied` and a non-proposer cancel.
5. Inventory answers are frozen into the journal as point-in-time evidence; a later inventory change does not alter restored pools.
6. Settings refuse limits below what the journal holds.
7. A command writing costpool together with another journal keeps one journal order under the domain lock.

# Step 7. Rating class `pool_share`

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb1997`, branch `feat/HYB-199-step7` from main `08f2035b`, rebased onto `2d14dc04` (HYB-205 6b; the capture guard sits before the new `rateCandidateInput(copied, s.formulas)`). Design: [design.md](design.md) R9, 4.9 and 7.7. Independent financial and public-contract review is required before merge.

## Change

- `modules/rating` adds class `pool_share` (`PoolShare`) to `known()`. It is basis-only:
  - `Compile` refuses it in `Policy.Eligible` on both paths. The direct path already refuses any `Eligible`; the resale path now refuses `pool_share` by name.
  - `basis_fee` accepts `BasisClasses` of exactly `[csp_usage]` or exactly `[pool_share]`. Mixing them, repeating one, an empty list or any other class is `ErrInvalid`, as are basis classes on any other rule type and a `basis_fee` outside the direct path (unchanged).
  - A `pool_share` line is a basis line of a `basis_fee` on `pool_share`. Under any other rule it is excluded `class_not_eligible`, because no path can make it eligible. So it is never priced, covered or charged as its own line.
- No other rule type, level, step, result member or algorithm label changes. The result pins and the source-scan count are unchanged, since no source file was added.
- Behaviour change: a `pool_share` line used to be refused as an unknown class (`ErrInvalid` from `Rate`). It is now accepted and excluded `class_not_eligible` unless a `basis_fee` on `pool_share` takes it.
- `apps/api/server/approvalproducer.go`: capture refuses any candidate input with a `pool_share` line, a `pool_share` basis class or `pool_share` in `Eligible` (`poolShares`, `errCandidateInvalid`), until step 11. This guard was needed because of the behaviour change: without it, a resale candidate with a `pool_share` line would have captured with that line excluded, where it was refused before. A fee on `pool_share` was already refused, because basis lines need schema v10, which nothing produces yet.

## Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/rating apps/api/server` | empty |
| `go vet ./modules/rating/ ./apps/api/server/` | pass |
| `GOOS=linux GOARCH=386 go vet` on both | pass |
| `go test -race -count=1 ./modules/rating/` | pass |
| `go test -count=1 -run 'PoolShares\|Rating\|Candidate\|Pricing' ./apps/api/server/` | pass |
| `git diff --check` | clean |

Literal acceptance (design 7.7):

- `pool_share` in `Eligible` is refused on both paths.
- A direct `basis_fee` on `pool_share` at 0.1 over a share of 720,000 charges 72,000 and lists the share in `Basis`. Usage beside it is `class_not_eligible`, and a share beside a usage fee is `class_not_eligible`.
- Mixing `csp_usage` and `pool_share` in either order, or naming `pool_share` twice, is refused.
- A `pool_share` line under resale and direct markups, a pass-through, a SKU markup and a usage fee is `class_not_eligible`.
- The pins are unchanged.

Property tests:

- The fee model of HYB-205 now draws the basis class from `csp_usage` and `pool_share` over lines of both classes. Over 3,000 seeds the fee equals the model, every line appears exactly once, and basis lines are never charged.
- `TestPoolShareLinesAreNeverChargedOnTheirOwn` uses 3,000 seeds of resale and direct policies with markups, pass-through, SKU markups and usage or share fees, and lines of every class. A `pool_share` line is never in a charge or a covered entry. It is either in the basis of a direct share fee or excluded `class_not_eligible` or `rule_held`. The total equals the sum of charges. Minimums are asserted for refused policies, excluded shares and shares in a basis.

Server: `TestPricingPolicyRefusesPoolShares` confirms that `parsePricingSpec` refuses a `basis_fee` on `pool_share`, `pool_share` basis classes on other rules, and `pool_share` in `Eligible`. `TestChargeCandidateRefusesPoolShares` confirms that capture refuses a fee on shares, a share line under resale and an eligible `pool_share`, and stores nothing.

Hand mutants (14, 13 killed):
- rating: the class unknown, eligible under resale, mixed basis classes, a share basis refused, a usage basis refused, any known class as a basis, the basis class lost, a share admitted by any fee, and a share made eligible;
- server: the capture guard removed, and each of its three conditions (eligible, basis class, line).

The survivor relaxes `len != 1` to `len > 1` for an empty basis list. It is equivalent, because `compile.go:145` already refuses a `basis_fee` without basis classes.

## Conditions on other tickets

- HYB-205 8a: `parsePricingSpec` keeps refusing every `basis_fee` and every `BasisClasses` (tested above for `pool_share`). When 8a lifts `BasisClasses`, it keeps refusing `pool_share` until HYB-199 step 11. The capture guard `poolShares` keeps refusing shares at capture until then.
- HYB-215 6a: `pool_share` lines are basis lines, so they add no claimable row; the fee's rule-level row claims the period once. This is recorded here only, with no code change in this step.

## Public contract of step 7

- `modules/rating`: `PoolShare` (`pool_share`), accepted as a line class and as the single basis class of a `basis_fee`, refused in `Eligible`.
- Behaviour change: a `pool_share` line is excluded `class_not_eligible` instead of failing `Rate`.
- `apps/api/server`: no API change. Capture refuses candidate inputs that name `pool_share`.

## Step 7 review outcome

Independent financial and public-contract review of 8265e12d: APPROVE WITH CONDITIONS, no pre-merge change. Every current rating path is closed to a `pool_share` line: capture refuses it before rating on the v7 and v8 paths, every other path rates a stored input that only capture produces, and subject, document and current reads refuse any excluded line. Excluding the line inside rating is the right primitive. `pool_share` is reserved in the public contract and refused at the server until step 11; narrowing `basis_fee` to one class changes no existing policy. The survivor is equivalent (`compile.go:145`).

Conditions:

1. HYB-205 7a: the draft and template server path applies the same refusals as `parsePricingSpec` (no `basis_fee`, no `pool_share` in eligible or basis classes) until step 11.
2. Step 8a: the server derives charge-basis and cost-of-sale uses from the step 5 use answer and never puts `pool_share` lines into a resale capture before step 11.
3. Step 11, when the capture guard is removed: refuse a capture whose `pool_share` lines are not all consumed as the basis of a `basis_fee [pool_share]` rule; keep the empty-excluded gates; each share line carries an approved, in-use costpool share whose version, target and amount match the uses for that consumer; add schema hash pins for share-based candidates.
4. Step 11: before the guard is removed, a server test shows a share line with no share fee refuses the candidate.
