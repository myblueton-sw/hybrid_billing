---
type: Review
title: HYB-199 review and verification record
description: Records the verification of HYB-199 steps 1 to 3, the asset register with stated depreciation and lease schedules capped by the acquisition price, single backing of an entry by current versions and an external reference unique per workspace in modules/costpool, with literal tests, property tests and hand mutants; later steps append their own sections.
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
