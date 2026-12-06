---
type: Design
title: HYB-481 step 3, input review over counted normalize runs
description: Designs an input review prepare command that binds a workspace's counted, usable normalize run, including FOCUS 1.2 runs, to an entered provider document total through the existing reconcile basis and the existing confirm gate, and records how HYB-189 step 11 conditions C1 to C3 are met.
status: draft
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, HYB-193, HYB-225, HYB-189, input-review]
sources:
  - resource: ../HYB-193/design.md
  - resource: ../HYB-189/review.md
---

# 1. Facts

Read on 2026-12-06 in `/private/tmp/hyb4813` (main `99a3e791`).

- **Capture needs an Eligible input review** (`candidatecapture.go:113-157`). The review must be published for the scope, its evidence is rechecked at use, and the review's binding must name the capture's source run.
- **Input reviews come only from the seed** (`inputreviewcommands.go:35-42`).
  - `prepareBindingLocked` (`candidatebasis.go:100-170`) works only on a run assembled from a synthetic source packet (`comparisonSnapshotLocked`). Uploaded runs have no packet.
  - It accepts a document only in `mode: synthetic`, and parses amounts under `sourceProfile`.
- **The source-packet comparison cannot take FOCUS runs** (`inputreview.CompareSnapshot`):
  - it accepts only `Conformant` formats, and FOCUS runs are `subset_conformant`;
  - it caps raw cells at 20 (the FOCUS export has 28 columns) and profile sizes at 80 (`focus-exact` has 90 intermediate digits).
- **Counting already does the checks this review needs.** `normalize.Effective(CountKey)` returns `counted` and `Usable` only for a closed run that is format-accepted, billing-ready, has no errors and no quarantine, and has closed inputs (`normalize/counted.go:57-60`). HYB-193 step 5 bases its internal side on the same rule (`reconcilecounted.go:12-31`).
- **The reconcile basis registry** (`candidatebasis.go:68`) is built under `sourceProfile`. It cannot parse FOCUS amounts with six or more fractional digits.
- **HYB-189 step 11 review, conditions C1 to C3:**
  - C1: `preservation.go:329`;
  - C2: `candidatebasis.go:68`, `reconciledocs.go:149`;
  - C3: `candidatesourcecheck.go:54`, `approvalnormalized.go:427`.

# 2. Decision

## Command `input.prepare`

- **Target:** the review identifier.
- **Fields:** `run`, `document`, `document_revision`, `currency`, `field` and `total`.
  - The server builds the existing review's document (`candidateDocument`) from them. The scope comes from the run and the basis is `billed`, so a screen sends typed fields rather than JSON.
- **Permission:** `run_reconciliation` on the installation, like `reconciliation_open`, because prepare opens and closes a reconcile basis run. It is mutating, with a rationale.
- **Refusals:**
  - `evidence_stale` in four cases:
    - the run is not the counted, usable run of its count key;
    - the review identifier is already bound to other evidence;
    - the basis refuses the run as a conflict;
    - the same document revision is already open in another review.
  - `prerequisite_failed` at a limit.
  - `invalid_request` for a field that is not a billed cost field of the run's target, a total that does not parse under the run's profile, or a row in another currency.
  - A missing run and another workspace's run answer the same way.
  - As on the seed path, a review identifier stays bound to its first prepared binding even when the basis refuses it, so a refused prepare does not free its identifier.

## Counted binding (`inputreviewcounted.go`)

1. **Run.** Read the run. The count key is the run's provider, scope, period and mapping target. `Effective` must return this run, `counted` and `Usable`.
2. **Target and profile come from the run's source version** (`targetFor`, `profileFor`): the synthetic target and `sourceProfile`, or the FOCUS target and `focus-exact`.
3. **Document.**
   - Mode `entered`, so the figure is marked as entered by a person. Mode `synthetic` stays reserved for the seed path.
   - The scope equals the run's scope. The field is a billed cost field of the run's target. The total parses under the run's profile and is stored canonically.
4. **Parts.** One billed part per normalized row, with the row identity digest as the seed path computes it. Every row must carry a value and the document currency, as on the seed path.
5. **Attestation, in place of the source-packet comparison.**
   - `hb_counted_input_v1` is a digest over the run's spec, state, counts, sums, format and billing verdicts and profile, together with the effective manifest and the target and profile identifiers.
   - The verdict is `match` only while the counted conditions in step 1 hold.
6. **Basis.**
   - The reconcile run is opened, posted and closed with `Rounding: "0"`, as on the seed path. It uses a basis registry selected by the run's profile (C2): the existing registry for `sourceProfile`, and a second registry built under `focus-exact`.
   - Readiness `ready` and residual zero give evidence verdict `match`; anything else gives `difference` and `basis_not_ready`.
   - The method is `counted-run-entered-document-v1`.
7. **Recheck at use.** `currentEvidenceLocked` rebuilds the counted binding, so `Effective` is re-read. A replacement counted run or a lost `Usable` answers `evidence_stale`.

The binding records `Counted` and `Preparer` next to the print, not inside it. The seed binding has neither, so its print, evidence and envelope bytes are unchanged.

## Confirm and capture

- **Confirm and reject** stay on `input.confirm_publish` and `input.reject`, through `ConfirmInput`.
- **Two-person rule:** for a counted binding, the preparer cannot confirm (`permission_denied`). The seed review has no preparer and keeps its current behavior.
- **Capture precondition** (`currentCaptureInputLocked`): for a counted binding, the document field must equal the billed cost field of the run's target for the policy's cost basis. The seed path keeps `fields(b)`.
- **Out of scope.** The capture-binding field checks (`fields`) for FOCUS bindings, rating of FOCUS inputs and FOCUS capture bindings are steps 4 and 5 (C4).

## HYB-189 conditions

- **C1.** `decodeSource` parses manifest amounts under the profile named by the intake artifact (`focus-exact` or the source profile), found through the record's artifact.
- **C2.**
  - The input review basis selects its registry by profile (above).
  - `reconcileDocuments.Total` sums under the profile of the document's artifact. An unknown profile refuses `ErrTotalNotEligible`.
  - The HYB-193 operational counted side (`reconcileCounted`) stays on the synthetic target, so FOCUS runs do not enter it in this step (residual).
- **C3.**
  - `prepareSource` refuses a packet whose mapping is not the synthetic target. The source-packet path, `checkSource` and `sourceAmount` are therefore unreachable for FOCUS.
  - The counted path uses `amountFor(sourceVersion)`.

# 3. Pins and compatibility

- **Seeds, envelopes, prints and journals are byte-identical.** No encoded type gains a member that the seed path fills. `candidateBasisBinding` is not encoded.
- **The command catalogue gains `input.prepare`.** The command contract table in `docs/contracts/commands/planning-actions.md` gains its row; no existing catalogue or OpenAPI pin needed a change.

# 4. Tests

- **Acceptance.** `tests/fixtures/focus/synthetic-1.2.csv` goes through upload, publication and a counted normalize run, then `input.prepare` by the preparer, `input.confirm_publish` by a second person, and ends `eligible`.
  - `currentCaptureInputLocked` then passes for a capture binding on that run, with a billed USD policy.
- **Refusals:**
  - an uncounted run, and a run replaced by another counted run (stale at current evidence and at confirm);
  - another workspace's run and a missing run;
  - another cost field, an unknown field, a total beyond the profile, another currency;
  - a second review of the same document revision;
  - a total that differs (`blocked`, `basis_not_ready`);
  - the preparer confirming;
  - a synthetic counted run under the source profile.
- **Conditions:**
  - C1: decode of a FOCUS artifact;
  - C2: a FOCUS document total;
  - C3: a FOCUS packet refused.
- **Pins:** the seed review digest and the existing input review tests unchanged.

# 5. Size and review

- **Size:** about 900 to 1,200 lines including tests.
- **Review:** financial, tenant and public contract.
- **Residuals:**
  - attached documents (intake document namespace) for input reviews;
  - FOCUS runs in the HYB-193 operational counted side;
  - FOCUS capture and rating (steps 4 and 5).

# 6. Implementation record

Implemented on `feat/HYB-481-step3` from `99a3e791`.

- **Command and counted path** (`inputreviewcounted.go`):
  - `countedRunLocked` (`:38`) and `prepareCountedLocked` (`:59`);
  - `rebindLocked` (`:150`) and `comparisonLocked` (`:157`);
  - `costField` (`:171`) and the `input.prepare` handler (`:198`).
- **Command definition and two-person rule** (`inputreviewcommands.go`):
  - the preparer rule at `:164` and the definition at `:188`;
  - `mode` follows the evidence method (`:74`).
- **Basis** (`candidatebasis.go`):
  - the FOCUS-profile basis registry (`:81`) and `basisOf` (`:96`);
  - `decodeCandidateDocument` (`:103`), shared by both paths;
  - `openLocked` (`:215`), split from `prepareLocked` without a change in behavior.
- **Recheck at use** (`candidatebasiscurrent.go:33-40`): the print and attestation comparison at `:37` is kept for both paths.
- **Capture precondition:** `candidatecapture.go:152`.
- **C1:** `preservation.go:329`, through `artifactProfile` (`normalizefocus.go:97`).
- **C2:** `reconciledocs.go:153`, through `profileNamed` (`normalizefocus.go:87`).
- **C3:** `candidatesource.go:169`.

## Verification

- **Static checks** (macOS): `gofmt -l` is clean; `go vet ./apps/api/...` and `GOOS=linux GOARCH=386 go vet ./apps/api/server` pass.
- **New tests** (`inputreviewcounted_test.go`):
  - the FOCUS fixture reaches `eligible` through prepare and confirm by a second person, and the capture precondition passes. Another source run and another policy currency refuse.
  - the refusals: a missing or foreign run, another or unknown field, a total beyond the profile, another currency, a total that differs (`blocked`), the same document revision twice, and the preparer confirming.
  - a synthetic counted run goes stale after its replacement is approved.
  - C1, C2 and C3 direct cases.
- **Regression (`-race`):** across the input, candidate, reconcile, preservation, normalize, intake, FOCUS, OpenAPI, command, seed, capture, source, basis, document, evidence, bundle and compatibility tests, the only failure is the known `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (HYB-477). It fails the same way on main.
- **Guard set and modules:** the guard set passes; the module tests for normalize, intake, inputreview and reconcile pass.
- **Hand mutants:** 21, all killed (`-timeout 60s -p 1`, each restored).
  - Five first did not compile and were rerun in a form that builds.
  - One pattern first did not match because it named the wrong file; it was rerun on `candidatebasis.go`.
- **Not verified:**
  - the full server suite;
  - other operating systems (linux/386 vet only);
  - screens;
  - independent review.
