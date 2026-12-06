---
type: Review
title: HYB-189 step reviews and verification records
description: Records the decisions, pin preservation and verification of HYB-189 steps whose review record is kept outside the design, starting with step 11 (HYB-481), the FOCUS 1.2 subset target and the focus-1.2-export mapping.
status: draft
ticket: HYB-189
updated: 2026-12-06
---

# Step 11 (HYB-481)

Branch `feat/HYB-189-step11`, from main `74ce5ca0`, machine `macbook_pro`. Design: [design.md](design.md) step 11. The financial, DBA and public-contract reviews are still outstanding. Nothing here claims a review pass.

## Owner decisions applied

- **2026-12-06, rights.** FOCUS columns may be the Go input format, and the rights review no longer blocks this step.
  - Root read `license.md` of FOCUS_Spec at commit `7296e3146fb931ee32b6496fa6e4200e7f4384f7`, blob `ac9a491f188f665ac4dff6e9e24e79e5ae8fb7a7`, through the GitHub API. It licenses the repository materials under CC BY 4.0.
  - The rights basis is recorded in `LICENSING.md:20`, `THIRD_PARTY_NOTICES.md:19` and `packages/contracts/focus/NOTICE.md`. These carry the attribution, the as-is disclaimer and a change note: the JSON is a machine-readable derivation.
- **2026-12-06, precision, root option (b).**
  - FOCUS uploads get their own exact input profile: 20 integer and 18 fractional digits, 38 in total.
  - Nothing is rounded at intake or normalize. Rounding stays at the rating quantum.
  - The `synthetic-charge` profile (12.4) is unchanged.
  - The profile is chosen by source version `focus-1.2-export`, never retroactively.

## Decisions

| # | Decision | Where |
| --- | --- | --- |
| 1 | The embedded contract is `1.2.json` with its pinned SHA-256 `833215…d564`. This is the same digest recorded in `docs/reviews/HB-30-focus-completeness/remediation-evidence.json:117`. A test pins the embedded bytes to the file and to the digest. | `packages/contracts/focus/embed.go:5-15`, `embed_test.go` |
| 2 | `ContractMapping` and `TargetFromContract` check the digest first (`ErrDigestMismatch`), then decode strictly.<br>- An unknown key, predicate, check or type gives `ErrUnknownCheck`, which is refused, never skipped.<br>- The contract profile must be `synthetic-local-v1`, and the source must be one pinned FOCUS_Spec tree URL. | `modules/normalize/focus.go:50-124`, `:126-153`, `:163-232` |
| 3 | The target is `focus-1.2-subset` (30 fields).<br>- Charge pair `charge_period_*`, billing pair `billing_period_*`, currency `billing_currency`.<br>- The four costs are billed, effective, list and contracted. Other decimals are quantities. `json` columns are text.<br>- Only `billed_cost` and `billing_currency` are billing fields.<br>- No field is a format field: required values come from `nonnull_when`. | `focus.go:80-96`, `:126-153` |
| 4 | `host_provider_name` has no 1.2 source. Its entry is `not_applicable`, so the revision stays complete. | `focus.go:155-161` |
| 5 | `Target.Subset` carries version, dataset `cost_and_usage`, spec commit, digest, state, rules and products. `DeclareTarget` compiles it.<br>- Any state other than `unverified_subset` gives `ErrVerifiedClaim`.<br>- An unknown predicate gives `ErrUnknownCheck`.<br>- The subset JSON enters the target print, so the same id with other checks conflicts. | `validate.go:138-203`, `mapping.go:109-126` |
| 6 | The validator runs per row with exact `big.Int` arithmetic.<br>- `enum_value`, `negative_value`, `required_value` (`nonnull_when`), `inapplicable_value` (`null_when`).<br>- `product_differs` (left × right = result exactly, under `when`, and also when the result is missing). | `validate.go:205-283`, `run.go:474-476` |
| 7 | For a subset target, an empty CSV cell is null. FOCUS forbids empty strings, and CSV cannot write NULL. The same rule is in `modules/focus_local/contract.py:246`. | `run.go:401-403` |
| 8 | On a subset target, a conformant format verdict reads `subset_conformant`, never "FOCUS conformant". Every subset verdict names `focus-1.2-cost_and_usage-unverified_subset` and its digest (`Verdict.Subset`, `SubsetDigest`). | `run.go:676-681`, `types.go:296-300` |
| 9 | `FormatAccepted` accepts `conformant` or `subset_conformant`. It is used by counted-run eligibility and by both capture checks. All other refusals stay. Capture still requires the synthetic target (`approvalnormalized.go:315`), so a FOCUS run cannot be captured yet. | `validate.go:72`, `counted.go:61`, `approvalnormalized.go:314`, `:369` |
| 10 | A normalize target may name a registered profile (`Target.Profile`, `Registry.AddProfile`).<br>- Without one, the registry profile applies, read at use, so a journal restore still swaps it as before.<br>- Expected sums, cells, sums and the run's recorded profile use the target's profile. | `mapping.go:120-126`, `:335-366`, `run.go:139`, `:243` |
| 11 | An intake artifact may name a registered profile (`Spec.Profile`, `Registry.AddProfile`).<br>- Sums, stated totals, records, confirmations and the subject picture use it.<br>- A subject holds one profile. Another profile in the subject gives `ErrConflict`.<br>- `Stage` admits an amount by any registered profile, then re-parses it under the artifact's profile.<br>- The profile enters the fingerprint only when set. | `modules/intake/types.go:170`, `registry.go:192`, `:198`, `:402`, `:506`, `:745`, `:776-822`, `link.go:138`, `:152`, `extraction.go:102` |
| 12 | The server builds the FOCUS source at startup in the production producer only.<br>- It registers profile `focus-exact` revision 1 in both registries and declares the target.<br>- Test-built producers are unchanged. | `apps/api/server/normalizefocus.go:18-42`, `candidateseed.go:42` |
| 13 | The target, entries and profile are chosen by `source_version`.<br>- Declaration: `mapping_declare` accepts `focus-1.2-export`, only for `sample-provider-*` providers. The key's target must be the one for its source version (`declarable`).<br>- Upload and run: the upload stamps `Spec.Profile`, and `normalization_run` uses the target's billing cost and period. | `normalizefocus.go:44-86`, `normalizecmds.go:152`, `:160`, `:332`, `:344-353`, `:512`, `normalizemappings.go:22`, `intakeupload.go:109`, `:310` |
| 14 | Normalize limits `Fields` and `Cells` go from 20 to 40, because FOCUS 1.2 has 30 fields and the fixture 28 columns. The changed settings record is appended to an existing journal, as for any settings change. | `normalizesettings.go:35-37` |
| 15 | The run reads add `subset` and `subset_digest` to a verdict only when set. This is an additive public-contract change and needs the contract review. | `normalizeread.go:14-27` |
| 16 | The server source guard allows `packages/contracts/focus` and `decimal` in `normalizefocus.go` only. | `apps/api/server/source_test.go:42-47` |

## Pin preservation

No pinned expectation changed. Every new field in an encoded type is `omitempty`:

- `Target.Profile` and `Target.Subset`;
- `Verdict.Subset` and `Verdict.SubsetDigest`;
- intake `Spec.Profile`.

The synthetic target and synthetic uploads carry none of them.

| Pin | Result |
| --- | --- |
| `TestCandidateCapturePreservesV5Bytes` (v5) | PASS (full server run) |
| `TestCandidateAuthorPreservesV6Bytes` (v6) | PASS (full server run) |
| `TestFinancialLegacyIssuanceSerialization` | PASS (full server run) |
| `TestAV5CandidateKeepsItsBytesAfterTheTargetChange` (v5 envelope) | PASS (full server run) |
| `modules/evidencelink/compat_test.go` | PASS (`go test ./modules/...`) |
| `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (HYB-477) | FAIL both on this branch and on unchanged main `74ce5ca0` (a `git archive` copy). The ten printed digests are identical, so this change does not cause it. It is not counted as a pass. |

## Verification

Machine `macbook_pro`, 2026-12-06.

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet` (darwin and `GOOS=linux GOARCH=386`) on the changed packages, `go build ./...`, `git diff --check` | PASS |
| `go test -race ./modules/normalize ./modules/intake ./packages/contracts/...` | PASS |
| `go test ./modules/... ./packages/...` | PASS |
| `go test ./apps/api/server -run 'Focus\|Normaliz\|Mapping'` | PASS |
| Guard set and candidate, reproduction, compatibility, intake and OpenAPI tests (`-run '…SourceRules\|Candidate\|Reproduc\|Preserves\|Legacy\|Compat\|Sealed\|Bundle\|Normaliz\|Mapping\|Focus\|Intake\|OpenAPI\|ReadContract\|Golden'`) | PASS except the HYB-477 test above. The first run found the source guard failure fixed in decision 16. |
| Full `go test ./apps/api/server` | One failure in 2997 s: only the HYB-477 test, as on main. Every other test passed. |
| Python `load_registry()` still loads `1.2` and `1.3` (the notice and Go files are not `*.json`) | PASS |
| Hand mutants (`-timeout 30s -p 1`, own GOCACHE): validator rules and predicates, products, digest, unknown check, verified claim, empty-as-null, verdict name, `FormatAccepted`, target profile, subset print, intake per-artifact re-parse, subject conflict, fingerprint, sum profile | 29 of 29 killed. Two survived the first pass, and the tests they exposed were added: a product without its result, and a repeat of an artifact without its profile. |

Acceptance: `tests/fixtures/focus/synthetic-1.2.csv` is unchanged.

- Declare `focus-1.2-export`, then adoption by two people.
- `POST /api/v1/intake/uploads` (cost `BilledCost`, currency `BillingCurrency`, stated `USD=0.2`).
- `intake.source_publish`.
- `normalization.normalization_run` closes with format `subset_conformant`, billing `ready` and standing `counted`.
- `billed_cost` sums to exactly `0.2`, and rows keep `0.300001` and `-0.100001` (`TestTheFocusFixtureNormalizesAndCountsThroughTheCommands`).

## Limitations

- The target stays an unverified subset. There is no upstream FOCUS comparison (D07).
- A FOCUS run is counted but cannot be captured or rated: capture is bound to the synthetic target.
- `modules/inputreview/comparison.go:92` still requires `conformant`, so the input-review comparison refuses a FOCUS run. That file was outside this step.
- S04 still labels the target as synthetic (step 12 copy).
- Real provider exports and other operating systems were not tested.

### Step 11 review outcome

Independent financial, DBA and public-contract review of 9486f608: APPROVE WITH CONDITIONS, nothing blocking. Profile isolation, the intake re-parse, the exact validator, the `FormatAccepted` widening, empty-cell nulls and the CC BY 4.0 attribution are sound; every FOCUS precision mismatch downstream fails closed. P3 (a) and (b) applied by root in `packages/contracts/focus/NOTICE.md`: the licence blob is identical at `c67b95b`, and the profile line names both profiles.

| Condition | Owner step (HYB-481) | Requirement |
| --- | --- | --- |
| C1 | 3 to 5 | Preservation parses manifest amounts under the artifact's profile, not `sourceProfile` (`preservation.go:329`) |
| C2 | 3 to 5 | Reconcile basis and document totals use the artifact's profile (`candidatebasis.go:68`, `reconciledocs.go:149`) |
| C3 | 3 to 5 | The candidate source-packet path and `sourceAmount` stay unreachable for FOCUS or select the profile by source version (`candidatesourcecheck.go:54`, `approvalnormalized.go:427`) |
| C4 | 5 | Rating accepts `focus-exact` inputs with one final rounding at the quantum; a test carries 18-digit FOCUS amounts to a sealed candidate |
| C5 | release | Release packaging ships `packages/contracts/focus/NOTICE.md` with binaries |
| C6 | 5 screens | The read contract documents `subset` and `subset_digest` |
| N1 | owner note | Exact `list_cost = list_unit_price × pricing_quantity` flags `product_differs` on exports whose providers round |
