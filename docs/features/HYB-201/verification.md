---
type: VerificationRecord
title: HYB-201 verification
description: Records the step 14 QA and domain verification of HYB-201 (acceptance cases DC01, PO06 and SIM06 through the synthetic vCenter simulator, and the HB-13 counter, settlement, attribution, quantity and single-use rules), written read-only by a verifier independent of the implementation; 33 items PASS, none FAIL, 7 NOT_RUN, and no domain defect was found.
status: draft
ticket: HYB-201
updated: 2026-12-04
tags: [HYB-201, W-13, HB-13, vmhistory, verification]
sources:
  - resource: design.md
  - resource: screen-plan.md
  - resource: ../HB-200/plan.md
  - resource: ../../planning/v1.16/planning-reconciliation.json
---

# HYB-201 verification

## Scope

This is the step 14 QA and domain verification of HYB-201 ([design](design.md), "Step 14" and section 6 "Tests"). It covers:
- the acceptance cases DC01, PO06 and SIM06 of HB-13, run against the synthetic vCenter simulator `modules/vcentersim`;
- a domain review against HB-13 of counters (deltas, generations and resets), settlement, attribution (floored shares plus idle, and additivity), quantities (floor and remainder) and the single-use rules.

The verifier did not write the code under test. QA was read-only: no code was changed, and scratch tests were written outside the repository and not committed. This record confirms no owner screen acceptance (HYB-451) and gives no merge authorization.

## Inputs and their limits

- **HB-13** (`docs/planning/v1.16/planning-reconciliation.json:356-379`): period charges use historical configuration and observations, and current VM size or CPU utilisation cannot fabricate past monthly charges. The acceptance ids are `v1.16:DC01`, `v1.16:PO06` and `v1.16:SIM06`.
- **Acceptance text.** The source text of DC01, PO06 and SIM06 is not in the repository. This record uses the paraphrase in `docs/features/HB-200/plan.md:17`:
  - DC01: past VM changes, gaps and meter resets give exact attribution per period, and a missing measurement is not zero.
  - PO06: VMware usage and unit price are kept apart.
  - SIM06: units of usage, assignment and power, and gaps.
- **Limit of the paraphrase.** A case whose full source text says more than this paraphrase is not verified here.
- **Domain rules**: design section 2 ("Counters by measured quantity", "Settlement", "Attribution", "Single use", "Billing units"), section 11.3 (quantity rounding) and the section 6 property list.

## Environment and method

- **Code:** `origin/main` `6e9ef313`, the worktree of branch `docs/HYB-201-step14`. A copy of the tree was exported with `git archive HEAD` into a scratch directory for the scratch tests.
- **Host:** macOS 27.2.1, arm64, Go 1.26.4. No server was started and no port was opened. Every run is an in-process Go test.
- **Simulator:** `vcentersim.New(FaultPlan{}, clock)` with the clock at 2026-12-01 01:00 UTC. It reads the embedded fixture: two hosts, twelve VMs and three months (2026-09-01 to 2026-12-01). The fixture includes a resize, a vMotion, a creation, a removal, a one-hour gap, a meter replacement, a still meter, a host reboot, and the Europe/Berlin daylight saving change in October.
- **Scratch harness.** The harness is a set of internal test files in the scratch copy of `modules/vmhistory`; an external test file set the simulator as the `Reader`. It reads simulator pages through the `vmhistory.Reader` interface and translates inventory and samples with the production `InventoryFacts` and `SampleFacts`. It applies them with `ApplyWindow` in hourly windows, as the server collector does. The truth model is built independently from the raw sample values and the fixture constants with `math/big`. Two harness choices are stated as such:
  - The Collections port answers `effective`. This stands in for a countable collection, because a synthetic collection is never countable (see N2).
  - The production adapter does not translate events (see N1), so the harness builds VM spans and placements with basis `event` from the simulator's inventory and events. It also gives each host span a disk of 1 TiB, a value the fixture lacks; host disk plays no part in attribution.
- **Commands and results:**
  - `go test -race -count=1 ./modules/vmhistory/... ./modules/vcentersim/... ./modules/energyuse/... ./modules/connectors/...`: all four packages `ok` (vmhistory 146.5 s, vcentersim 41.6 s, energyuse 3.2 s, connectors 7.6 s).
  - `go test -count=1 -v -run '^(<the 32 module tests cited below>)$' ./modules/vmhistory/ ./modules/energyuse/ ./modules/vcentersim/`: every cited test `--- PASS`. Logged counts: 925 seals and 774 `quantity_claimed` refusals over 200 seeds; 24 energy-statement seeds; 40 use-recheck seeds with 14 changes caught between read and use; 200 energy-use seeds with 2,150 takes accepted and 7,552 refused; 200 index seeds with 24,000 `InUse` probes.
  - `go test -race -count=1 -timeout 40m -run '^(<all 86 Test functions of apps/api/server/vm*_test.go>)$' -v ./apps/api/server/`: 86 of 86 `--- PASS`, `ok` in 334.2 s.
  - Scratch: `go test -race -count=1 -run 'TestQA201' -v ./modules/vmhistory/` in the scratch copy: 7 tests, all `--- PASS`, `ok` in 5.1 s.
- **Not run:** the full server suite, rendered screens, a real vCenter, other operating systems.

## Acceptance scenarios

Sim = scratch harness over the simulator. Mod = existing module test. Srv = existing server test. Energies are in microjoules (µJ) unless stated otherwise; "truth" is the sum of the simulator's raw joule samples.

| ID | Scenario | Expected (reference) | Actual | Result |
| --- | --- | --- | --- | --- |
| DC01-1 | Sim: vm-03 resized from 2 to 4 vCPU and from 8 to 16 GiB at 2026-10-15 13:47:12Z; configuration of that day and of October | exact integrals split at the event (HB-13; design 2) | day: `complete`, CPU 246,336 vCPU-s = 2 × 49,632 + 4 × 36,768, memory 1,058,005,063,827,456 byte-s; October: CPU 8,195,136 vCPU-s as computed | PASS |
| DC01-2 | Sim: vm-05 vMotion from host-a to host-b at 2026-10-20 09:12:30Z, inside the 300 s granule starting at 09:10. Attribution of host-a and host-b for that day | each portion is `floor(E × w / max(cap, Σw))` with w covering only the seconds on the host; idle takes the rest (design 2 "Attribution") | both records equal the independent model for every bearer, for example host-b: org-2 72,989,190,625,000, org-3 45,485,781,250,000, unattributed 6,497,968,750,000, idle 30,978,309,375,000, total 155,951,250,000,000 = truth | PASS |
| DC01-3 | Sim: host-a energy gap from 10:00 to 11:00 on 2026-10-07 | the gap is not zero and not complete; the hours around it are exact | day `incomplete [not_read]`, 3,600 s uncovered; gap hour `incomplete`, no total; 00:00–10:00 and 11:00–24:00 `complete` and equal to truth | PASS |
| DC01-4 | Sim: host-b reboot from 03:00 to 03:10 on 2026-11-08 (two missing intervals). Mod: `TestResetsVoidsAndSeveralCounters` (`modules/vmhistory/period_test.go:85`), `TestAnAcceptedLossSettlesAResetAsUnbilledSecondsAndAddsNoEnergy` (`settle_test.go:154`) | nothing counted across the reset; a settled loss adds no energy | day `incomplete [not_read]`, 600 s uncovered; 00:00–03:00 `complete` = truth; module tests PASS | PASS |
| DC01-5 | Sim: host-b energy meter replaced (psu-1 to psu-2) at 12:00 on 2026-10-28 | both meter instances counted once, no overlap or loss | `complete`, 86,400 s, 155,952,375 J = truth | PASS |
| DC01-6 | Sim: host-b meter reads 0 from 02:00 to 04:00 on 2026-11-03 | a still meter is not a complete zero (design C7) | `incomplete [meter_still]` | PASS |
| DC01-7 | Sim: attribution of host-a (32 logical CPUs) and host-b (48) on 2026-10-06 | shares plus unattributed plus idle equal the host energy exactly | both records equal the model and conserve the whole; host-a 121,392,900,000,000 = truth | PASS |
| DC01-8 | Sim: vm-12 created at 2026-10-05 08:30Z without an organisation key | the day is clipped to the life; unkeyed seconds are kept apart | window starts 08:30, 55,800 s, entry `None` CPU 111,600 vCPU-s; attribution puts its share in `unattributed` | PASS |
| DC01-9 | Sim: today's size of vm-03 (4 vCPU) stated with basis `extended` over October | a present size cannot become a past month (HB-13; design C2) | `incomplete [basis_not_billable]` | PASS |
| DC01-10 | Srv: `TestAVMDayIsCollectedAsWindowPagesWithCheckpoints` (`apps/api/server/vmcollect_test.go:116`): the server collector reads the simulator day as 24 window pages with checkpoints | synthetic facts are collected but never countable | energy reasons include `collection_not_countable`; test PASS | PASS |
| DC01-11 | End-to-end: a configuration, attribution or statement built by the server collector from simulator events | none possible at this revision | the events stream produces no facts (N1), and no queue path runs `vmhistory.collect` (`screen-plan.md` F1) | NOT_RUN |
| PO06-1 | Srv: `TestEnergyStatementLinesArePricedOnlyByQuantityRules` (`apps/api/server/vmstatement_test.go:267`) | a usage line carries quantity, class `other` and SKU and no cost; a unit price prices it; a cost-based rule excludes it as `cost_not_known` (design C11) | line `{st-1, other, vm.energy_kwh, 2.000001, KRW}`, remainder 5; unit price total 300; markup excluded `cost_not_known`; test PASS | PASS |
| PO06-2 | Mod: `TestRefusalsAreFixedValuesAndTheSourceHasNoPrice` (`modules/vmhistory/period_test.go:437`) | the vmhistory source has no price, rate or utilisation input | PASS | PASS |
| PO06-3 | Srv: `TestNoServerCodeFeedsVMStatementLinesToAConsumer` (`vmqstatement_test.go:352`), `TestQuantityLinesKeepTheDiskLineOutOfAnyConsumer` (`:309`) | no server code feeds VM lines to a price consumer; a consumer with four input decimals refuses a six-decimal line | both PASS | PASS |
| PO06-4 | A real unit price per product or contract applied to VM usage | — | no rate is set (owner question 3) and no production consumer exists | NOT_RUN |
| SIM06-1 | Sim: units. The simulator's host energy is in `J` and the profile reads it as interval energy. Mod: `TestTheLiteralValuesOfAVCenterLikeHost` (`quantity_test.go:57`), `TestAUtilisationInputIsRefusedAndKBIsKiB` (`provenance_test.go:189`), `TestCounterFormsByQuantityKindAndUnit` (`quantity_test.go:163`) | exact J to µJ; `KB` read as KiB; kW refused for cumulative energy | E1 `complete` 121,392,900 J = truth to the µJ; module tests PASS | PASS |
| SIM06-2 | Sim and Mod: assignment conserves the host energy (`conserved` on every scratch record; `TestAttributionProperties`, `attribution_property_test.go:248`, 60 cases) | shares + unattributed + idle = energy | equal in all 4 scratch host-days and all module cases | PASS |
| SIM06-3 | Power. Mod: `TestEveryHostEnergyReadingIsItsPowerLevelOverTheInterval` (`modules/vcentersim/property_test.go:101`), `TestAUsedSeriesNeverEntersEnergy` (`quantity_test.go:112`), `TestARedundantMeterIsComparedAndNeverSummed` (`quantity_test.go:218`, in the vmhistory package run) | each energy sample equals its power level × 300 s; used and redundant series never enter energy | all PASS | PASS |
| SIM06-4 | Gaps: DC01-3 and DC01-4 | — | as there | PASS |
| SIM06-5 | Sim: the 25-hour Europe/Berlin day 2026-10-24 22:00Z to 2026-10-25 23:00Z. Mod: `TestADaylightSavingDayAndAMisalignedZone` (`zone_test.go:145`), `TestDaysOfADaylightSavingZoneSumToTheRawPeriod` (`aggregate_property_test.go:255`), `TestOneMonthChangesDaylightSavingTime` (`vcentersim/fixture_test.go:167`) | 90,000 s, exact; zone days sum to the raw period | `complete`, 90,000 s, 126,453,150 J = truth; module tests PASS | PASS |
| R-1 | A real vCenter, real ESXi counters, statistics levels and retention | — | needs real hardware and a read-only account (owner question 1) | NOT_RUN |
| R-2 | Real money: a priced invoice or chargeback of VM usage or energy | — | no rate, no consumer; real money is out of scope | NOT_RUN |
| R-3 | Owner screen acceptance of B02, P06, S01 and S04 (HYB-451) | — | owner-only | NOT_RUN |
| R-4 | Operating systems other than macOS arm64 | — | not available | NOT_RUN |
| R-5 | The full source text of DC01, PO06 and SIM06 | — | not in the repository; the paraphrase above was used | NOT_RUN |

## Domain review against HB-13

| ID | Rule (design reference) | Evidence | Result |
| --- | --- | --- | --- |
| D-C1 | Counter deltas: within one generation the paired deltas of two readings sum to their difference for every partition (section 6) | `TestRandomHistoriesAgainstAModelAndInvariants` (`modules/vmhistory/property_test.go:746`, 900 seeds; checks a complete total against last less first and additivity over the union and its parts) | PASS |
| D-C2 | Generations and resets: adding a generation change never increases any period's energy, and nothing is counted across it (section 6) | Scratch `TestQA201AGenerationChangeNeverIncreasesAnyPeriodsEnergy` (seed 203, 300 cases, 2,400 period checks, 808 lowered, none raised, no period across the change `complete`); `period_test.go:85` | PASS |
| D-C3 | Decrease, gap and still meter never complete, never estimated (design 2 "Settlement", C7) | DC01-3, DC01-4, DC01-6; `TestAHostMeterThatStandsStillIsNotComplete` (`quantity_test.go:251`) | PASS |
| D-S1 | Settlement: `F` parts are non-negative and sum to the delta (C7) | `TestProRataPartsAreNonNegativeAndSumToTheDelta` (`settle_property_test.go:13`, 2,000 seeds); scratch `TestQA201ProRataPartsSumAndNeverGoNegative` (seed 202, 20,000 random splits of up to 7 parts on `share`, `modules/vmhistory/settle.go:67`) | PASS |
| D-S2 | Settlement additivity over adjoining aligned periods | `TestProRataIsAdditiveOverAdjoiningAlignedPeriodsAndConservesTheDelta` (`settle_property_test.go:130`, 300 seeds) | PASS |
| D-S3 | Settlement only removes boundary and accepted reasons and never changes energy or expired windows; a loss is `unbilled`, never estimated | `TestSettlementOnlyRemovesBoundaryAndAcceptedReasonsAndNeverChangesEnergyOrExpiredWindows` (`settle_property_test.go:181`, 300 seeds); `settle_test.go:154` | PASS |
| D-A1 | Attribution: per granule, floored shares plus idle equal the host energy, and idle takes every remainder (C-f) | Code read: `divide` (`modules/vmhistory/apportion.go:126-154`) floors `energy × weight / max(capacity, Σweights)` with `math/big` and gives idle the rest. Scratch model equality on 4 simulator host-days (DC01-2, DC01-7). `attribution_test.go:180`, `:216` | PASS |
| D-A2 | Attribution additivity: attribution(A) + attribution(B) = attribution(A ∪ B) per organisation and idle; invariant under input order | `TestAttributionProperties` (`attribution_property_test.go:248`, 60 cases: two day records against the two-day granule sums, and a rebuild with another seed gives the same record) | PASS |
| D-A3 | Blocking: an `extended` or uncountable basis, an unmapped key or an incomplete host blocks the whole host-day | `TestBlockersWithholdTheWholeHostDay` (`attribution_test.go:260`), `TestAVMDayThatIsNotBillableOrNotCountableBlocksItsHostDay` (`:530`), `TestAPlacementFromACollectionNotCountedBlocksItsHostDay` (`:552`), `TestAnEmptyOrExtendedBasisIsNeverBillable` (`provenance_test.go:19`), run with `go test -count=1 -v -run` on those four names: all `--- PASS`; DC01-9 for the configuration side | PASS |
| D-Q1 | Quantities: the floor is never above the exact value and the remainder is below one quantum (11.3) | `TestEveryQuantityLineSplitsItsAmountIntoStepsAndARemainderExactly` (`qstatement_property_test.go:15`); scratch `TestQA201LineQuantityAgainstARationalModel` (seed 201, 100,000 amounts up to 2^90 against `big.Rat`, on `lineQuantity`, `modules/vmhistory/qstatement.go:664`); on simulator data, vm-01 to vm-04 on 2026-10-15 gave 404.426666 vCPU-hours (remainder 2,400), 1,617.706666 GiB-hours of memory (remainder 2,576,980,377,600) and 14,400 GiB-hours of disk (remainder 0), each equal to the independent computation | PASS |
| D-Q2 | Approved daily aggregates of a period equal the raw period | `TestAnApprovedDayIsFrozenAndRecomputesIdenticallyAndReplays` (`aggregate_property_test.go:177`); `aggregate_property_test.go:255` | PASS |
| D-Q3 | Energy kWh lines: floor to 0.000001 kWh (3,600,000 µJ) with the remainder in µJ | code read `vmKilowattHours` (`apps/api/server/vmstatement.go:54-69`); PO06-1 literal `7200003600005` µJ → 2.000001 kWh remainder 5 | PASS |
| D-U1 | Single use of energy: no host and instant in two active uses | `TestSingleUseProperties` (`modules/energyuse/property_test.go:65`, 200 seeds); `TestARecordIsUsedOnceAndAHostSecondOnce` (`ledger_test.go:52`); `TestTheActiveUseIndexEqualsAScanLiveAndAfterReplay` (`index_property_test.go:66`, 200 seeds) | PASS |
| D-U2 | Single use of quantities: no VM, dimension and second in two sealed statements | `TestNoVMSecondIsBilledTwiceAcrossRemappingsRevisionsAndOrganisations` (`qstatement_property_test.go:216`, 200 seeds); scratch: a second org-1 seal over the sealed simulator day is refused `quantity_claimed`, and the org-2 draft cites only vm-05 and vm-06 | PASS |
| D-U3 | Energy statements cite current days exactly once; a use is rechecked at use | `TestSealedStatementsCiteOnlyCurrentDaysExactlyOnce` (`statement_property_test.go:85`, 24 seeds); `TestANonCurrentDayIsNeverUsedAndTheRecheckCatchesAChange` (`use_property_test.go:51`, 40 seeds); `TestAVMFactIsInUseExactlyWhenAHostItWasPlacedOnHoldsAUseOverThoseSeconds` (`inuse_property_test.go:22`) | PASS |

## Totals

- PASS: 33 (18 scenario rows and 15 domain rows).
- FAIL: 0.
- NOT_RUN: 7 (DC01-11, PO06-4 and R-1 to R-5).
- Domain defects against HB-13: none found.

## Notes and residuals

- **N1, events are not translated.** The collector fetches and checkpoints the events stream without producing facts, and inventory produces assets only (`modules/vmhistory/collected.go:29-44`; `apps/api/server/vmwindow.go:347-366`). So no span or placement reaches the registry from a vCenter source. This is the recorded step 6b deferral (`design.md:669`), a condition before any queue path (`design.md:673`). It is not a defect at this revision, because no queue path exists. Until events are translated, configuration, attribution and statements from a collected source are not possible, and DC01-11 stays NOT_RUN.
- **N2, synthetic is never countable.** A completed simulator collection stands `collection_not_countable` (DC01-10). The scratch harness therefore stands in for a countable collection; its results show the arithmetic on simulator data, not a billable synthetic path.
- **N3, documented deviations confirmed, not defects.** Portions are floored per (VM, organisation) rather than per VM and then split by `F` (`design.md` step 9 deviations). Each portion stays at or below its exact value, and idle takes every remainder. A consumer with fewer than six input decimals refuses a line rather than rounding it again (`design.md` 11.3).
- **N4, harness inputs.** The host disk of 1 TiB and the event-built spans and placements are harness inputs (see method). The truth values compare against the simulator's own samples and the fixture constants, not against the registry.
- Scratch tests were removed after the run and are not committed.
