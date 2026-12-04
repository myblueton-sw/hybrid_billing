---
type: VerificationRecord
title: HYB-179 verification
description: Records the step 10 QA and domain verification of HYB-179 (AUD-QA-02 through the API, the lifecycle side of REV01, the two-person flows, the section 3 decisions and the step 10 review conditions), written read-only by a QA author independent of the implementation, and the fixes made after it, D1 (bindings to a voided contract are no longer offered or consumed) and D2 (replay refuses proposal-less settlement, policy and start writes by members), with D3 and D4 recorded as verification gaps.
status: draft
ticket: HYB-179
updated: 2026-12-04
tags: [HYB-179, W-15, contracts, verification]
sources:
  - resource: design.md
  - resource: review.md
---

# HYB-179 verification

## Scope

This is the step 10 QA and domain verification of HYB-179. It covers:
- the three situations of AUD-QA-02 through the API;
- the lifecycle side of REV01;
- the two-person flows for terms, start, change, policy and settlement (propose, approval by another person, self-approval refused, stale after a sequence move, withdraw, lost-right close);
- the root decisions of design section 3 against their evidence;
- the conditions in `review.md` tagged step 10 (binding approved before a void, terms bound to an ended or settled contract, cross-workspace reads of `/policy` and `/proposals`, settlement with a reference purged or a binding broken between proposal and approval, settlement inside the grace period).

QA was read-only and written by someone other than the author. It confirms no owner screen acceptance (HYB-451) and gives no merge authorization.

## Environment and method

- **Code:** `origin/main` `b2b786b9`, exported with `git archive` into a scratch directory. No git worktree was created. Main later moved to `662bb4fc` (HYB-207 step 5, rating and formula files only, no contract files).
- **Host:** macOS 27.2.1, arm64, Go 1.26.4.
- **Live run:** `hb-api --listen 127.0.0.1:8866 --seed sample --data <scratch> --console-origin http://127.0.0.1:8867`, driven by a stdlib Python HTTP client: the CSRF presession, redeeming the activation links, sign-in, then `POST /api/v1/commands/<id>` and `GET /api/v1/contracts/...`. The wall clock read 2026-12-04 (UTC). The server was then restarted on the same data directory to read back the replayed state, and stopped.
- **In-process runs:** new scenario tests in the scratch copy of `apps/api/server`, using the existing harness (`setup`, `world.run`, `as`, `advance`, `held`). Requests go through `Server.Handler()` with real sessions and CSRF. The harness clock starts at 2026-11-16 09:00 UTC. Commands:
  - `go test -race -count=1 -run TestQA179 ./apps/api/server/`
  - `go test -count=1 -run 'TestQA179DecisionSpotChecks|TestQA179ReplayOfAProposalLess' ./apps/api/server/`
  - Two observations call server internals directly rather than HTTP, and are marked as such: `contextBindingChoices`, `ownedBindingForConsumption` and `contractRefs().Ref`.
- **Regression:**
  - `go test -race -count=1 ./modules/contracts/... ./modules/organizations/...`: ok.
  - `go test -race -count=1 -timeout 40m -run 'Contract|Settle|Settlement|Terms|Term|Start|Void|Policy|Binding|Reference|Renew|Lapsed|Change|Proposal|AnotherWorkspace|SecondContract' ./apps/api/server/`: FAIL after 849 s. The visible failure is `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`, which matched the filter by name and is the known HYB-466 failure recorded in `review.md`. The log kept only the last 15 lines, so other failures earlier in the run cannot be ruled out from this record.
- **Not run:** the full `-race` server suite, rendered screens, operating systems other than macOS.

## Scenario table

L = live binary on 8866. G = in-process HTTP harness. I = internal call.

| ID | Scenario and steps | Expected (reference) | Actual | Result |
| --- | --- | --- | --- | --- |
| QA02-1a | L: settle proposal for sample-contract-03 (ended 2026-10-01, seeded missing-evidence gap), as_of 2026-12-03, after the grace day 2026-11-30 | 422 `prerequisite_failed`; hint `open_gaps` (R6, 5.4) | 422 `prerequisite_failed`; hint `blocked: open_gaps`, `grace_until: 2026-11-30` | PASS |
| QA02-1b | L/G: secured evidence with an unheld `artifact:` reference; with a bare reference | 422 `prerequisite_failed`; 422 `invalid_request` [`reference`] (R10, 6.2) | as expected | PASS |
| QA02-1c | G: secured evidence resolving the gap; settle as_of 2026-11-16 (inside grace), 2026-11-29 (last grace day), then two-person settle as_of 2026-11-30 | refused, refused, settled (R5, 7) | 422, 422 (hint `grace_period`), 200 `settled` | PASS |
| QA02-2 | G: emergency withdrawal. Profile suspended (binding `broken`, rule `profile`); `contract.end` today; missing evidence `access_withdrawn_emergency` by sample-admin-2 | end never refused (6.1); gap keeps reason, owner (acting member), follow-up `unverified`; settlement `pending_final`; settle refused | end 200 `pending_final`; gap owner sample-admin-2 `member`, `follow_up_standing: unverified`, `resolved: false`; list `settlement: pending_final`, `state: ended`; settle 422 `prerequisite_failed`, hint `open_gaps` | PASS |
| QA02-3 | G: late source after settlement. Reopen settled sample-contract-04 (`late_source`, single person); gap `late_source_received`; settle refused; secured evidence resolving it; two-person settle | pending_final after reopen; settle blocked by the gap; settled again (QA-02, 5.3) | 200 `pending_final`; 422; 200; 200 `settled`. The seeded `sample-final-04` shows `reference_standing: not_found` (N12) | PASS |
| QA02-4 | Existing test `TestASettlementApprovalRechecksTheContractLive`: reference purged, then binding broken, between proposal and approval | `prerequisite_failed` at approval (step 7) | Part of the regression filter. No failure for it appears in the retained log tail, but the tail does not show its individual result | UNVERIFIED |
| QA02-5 | L: voided sample-contract-05 settled by two people with no evidence and no grace; self-approval, sample-admin-3, wrong digest; restart | 200; 403 `self_approval_denied`; 403 `permission_denied`; 409 `approval_stale`; 200 `settled`; state survives restart | as expected; after restart the records read `settle/settled/sample-admin-2`, `void/pending_final/sample-admin` | PASS |
| REV01-L | G: fresh contract from 2026-12-01 with term end 2027-05-01; two-person change to revision 2 on 2027-01-15; suspend 2027-02-10; resume 2027-03-05; renew shortening the term to 2027-04-20; end 2027-04-25. Detail read 2026-11-01 to 2027-06-01 | segments partition the range with no gap or overlap; lapsed outranks active; ended after lapsed (5.5, 7) | `not_started` → `active/1` → `active/2` (01-15) → `suspended` (02-10) → `active` (03-05) → `lapsed` (04-20) → `ended` (04-25); 212 days, each in exactly one segment. The ended segment reports revision 0 | PASS (segment level only) |
| TP-terms | G: propose; second proposal; self; sample-admin-3; wrong digest; withdraw by another; approve; approve twice; lost right | 200; 422 `invalid_stage`; 403 `self_approval_denied`; 403 `permission_denied`; 409 `approval_stale`; 422 `invalid_stage`; 200, revisions 2→3; 422; 200 `closed` `requester_lost_right` with no effect | as expected | PASS |
| TP-terms-stale | G: lifecycle suspend between terms proposal and approval | terms pin the revision number, not the lifecycle sequence (5.4) | 200 approved | PASS (by design) |
| TP-start | as TP-terms; stale = terms revision 2 approved between proposal and approval | second proposal 409 `revision_conflict` (6a); stale 409 `approval_stale`; withdraw 200; lost right closes, contract not held | as expected | PASS |
| TP-change | as TP-terms; stale = suspend in between | 409 `approval_stale`; withdraw with another digest 409 `revision_conflict`; withdraw 200 | as expected; approval wrote sequence 2 | PASS |
| TP-policy | as TP-change | as TP-change | as expected | PASS |
| TP-settle | settle family; stale = another secured evidence in between | 409 `approval_stale`; withdraw `proposal: withdrawn`; lost right `proposal: closed` with settlement unchanged (step 7 deviation 1) | as expected | PASS |
| RC-void | G+I: fresh contract starting 2026-12-01; payment term bound from 2026-11-16 and approved; contract voided | decide refuse or residual (step 8 condition) | Port answers `Known: true, Voided: true`. The binding stays `approved`. Draft-context choices still offer it (1 choice before the void, 1 after). `ownedBindingForConsumption` succeeds after the void | Observed; see D1 |
| RC-ended | G: `contract.end` on sample-contract-01, then `bind_term` and `approve_term_binding` | allowed (section 8: known and not voided) | 200 `pending`, 200 `approved` | PASS (allowed as designed) |
| RC-settled | G: fresh contract started, ended, evidence, two-person settle (`settled`); then `bind_term` | allowed (section 8) | The settle succeeded. `bind_term` answered 403 `permission_denied` because the fixture's term-capability grants and sessions do not survive the 2-day clock advance; this is not a contract refusal. The port reports `Known: true, Voided: false, State: ended` for the settled contract, and `requireIssuableContract` checks only `Known` and `!Voided` | NOT_RUN over HTTP; allowed by source and port observation |
| RC-xws | G: `contract_workspaces` 2; a lifecycle and metadata in `other-ws`; read `/other-contract{,/policy,/policy?limit=1,/policy?at=…,/proposals,/proposals?limit=1,/proposals?limit=101}` against `/never-contract…` | foreign looks exactly like missing | 404 `unsupported_command` for each pair, identical apart from `request_id`; `limit=101` gives 422 `invalid_request` [`limit`] for both, also identical | PASS |
| RT-1 | L: sample-admin-3 `contract.suspend`; detail read | 403 `permission_denied`; read 200 with every `viewer_rights` false (R18) | as expected | PASS |
| RT-2 | L: command on an unknown ID | 403, as foreign (5.2) | 403 `permission_denied` | PASS |

## Section 3 decision check

| No. | Evidence observed in this verification | Result |
| --- | --- | --- |
| R1 | Policy read shows `day_basis: actual_days`; `thirty_days` refused 422 [`day_basis`] | Holds |
| R2 | Default `skip_suspended` in the policy read; `bill_suspended` accepted in a policy version | Holds |
| R3 | `lapsed` segment from the term end, outranking active; end allowed on a lapsed day | Holds |
| R4 | Default `remainder: credit_on_approval`; no amount anywhere | Holds |
| R5 | `grace_until` = end + 60 (2026-11-30); settle refused inside the grace and on its last day, accepted on the grace day; `grace_days` 367 refused | Holds |
| R6 | Settlement refused with any open gap (seeded, emergency, late source); no gap-acceptance command (404 `unsupported_command`) | Holds |
| R7 | Public IDs unchanged; the reserved ID `contracts` refused [`contract`] | Holds |
| R8 | Two-person: terms, start, change, policy, settle. Single person: suspend, end, reopen, void, evidence | Holds |
| R9 | A second workspace's contract is indistinguishable on commands and reads; gate refusal covered by `TestASessionInASecondContractWorkspaceIsRefusedByTheGate`, which is in the regression filter (individual result not in the retained log tail) | Holds (reads by own scenario) |
| R10 | Unheld and bare references refused; the seed reference shows `not_found`; coverage `not_checked` | Holds |
| R11 | Gap owner = acting member (sample-admin-2), `owner_standing: member` | Holds |
| R12 | End accepted under a broken binding; binding reported `broken` with its rule | Holds (end exemption shown; other refusals rely on existing tests) |
| R13 | No money is computed; quantum handling belongs to rating | NOT_RUN (HYB-205) |
| R14 | Yesterday refused [`from`]; today + 3,661 days refused; today + 3,660 accepted | Holds (stays labelled not conservative) |
| R15 | Live restart replays proposal-approved writes. But a proposal-less settle by a member also replays (D2) | Holds, with the open condition D2 |
| R16 | Rows report `timezone: UTC` | Holds |
| R17 | `cycle: monthly` default; quarterly version accepted from 2027-01-01; a day off the period start refused | Holds |
| R18 | A reader with no contract rights reads the detail with all `viewer_rights` false | Holds |
| R19 | Renew with `term_end` on `until_ended` refused [`term_end`]; extension only through a change; shortening renew accepted | Holds |

## Residuals and NOT_RUN items

- **GH05, GH06:** NOT_RUN. Source cases are not available here; no owning ticket beyond the lifecycle (design section 7).
- **REV01, money side** (missed or doubled billing of amounts): NOT_RUN. Owned by HYB-205 and HYB-215. Only the segment-level partition was verified.
- **AUD-AR-01:** NOT_RUN at system level. Owned by HYB-215 (rebilling block, payment responsibility per item) and HYB-205 (direct fee on a basis).
- **AUD-AR-10:** NOT_RUN. Owned by HYB-220 and HYB-199.
- **PT-01 to PT-08:** system runs NOT_RUN. PT-05 and PT-08 are owned by HYB-220; the others are package level in HB-218.
- **ERPC-01 to ERPC-08:** NOT_RUN. Owned by HYB-225.
- **AUD-QA-02, the source-permission revocation path:** the emergency revocation that records the gap itself is not connected (HB-280). The contract side was verified through a manual end plus a missing-evidence record.
- **Evidence coverage:** `not_checked` until HYB-459. Backdating waits for owner question Q1 with W-37.
- **Terms bound to ended or settled contracts:** allowed by design (section 8). Recorded as a residual. The settled case was not run over HTTP (RC-settled).
- **Owner screen verification of O03:** HYB-451, not claimed.
- **Full `-race` server suite:** not run in this verification. The targeted run hit the known HYB-466 failure, and its log tail may hide others.

## Defects found

**D1. Payment-term binding still usable after its contract is voided.** Severity: non-blocking (P1). Area: contract and money adjacency.
- **Environment:** `b2b786b9`, macOS arm64, Go 1.26.4, in-process harness.
- **Steps:**
  1. Approve terms for a new contract.
  2. Create an issuance configuration and an approved payment term.
  3. Approve a start from 2026-12-01.
  4. `bind_term` from 2026-11-16, then `approve_term_binding`.
  5. `contract.void`.
- **Expected:** a binding to a voided contract is not offered for issuance, the same rule `bind_term` and `approve_term_binding` apply (design section 8, step 8 N9).
- **Actual:**
  - The binding stays `approved`.
  - `financialissuancedraftcontextsetup.go` `contextBindingChoices` still returns it.
  - `financialissuanceconsumptionterms.go` `ownedBindingForConsumption` succeeds.
  - Neither calls `requireIssuableContract` (`contractrefs.go:45-54`).
- **Impact:** limited, because a voided contract has no billable day. But an invoice draft for that contract could still pick up the term.
- **Recommendation:** refuse. Recheck `requireIssuableContract` in both functions, failing closed. Otherwise record it as a residual owned by HYB-220.

**D2. Replay accepts a proposal-less settlement by a member** (open step 7 condition "before the HYB-179 close"). Severity: blocking for the HYB-179 close, non-blocking for step 10. Area: contract integrity.
- **Steps:**
  1. Write a `Settle` through `contractWrite` with actor `sample-admin` and no proposal.
  2. Close and restart on the same data directory.
- **Expected:** replay refuses a proposal-less `WriteSettle`, `WritePolicy` or first-write start batch unless the actor is the seed actor or the record precedes a cutover.
- **Actual:** replay accepts it and the contract reads `settled`. `contractSeedActor` is used only in `contractseed.go`.
- **Exposure:** requires write access to the journal.

**D3. No HTTP test path for binding terms after a clock advance.** Severity: test gap only, not a product defect. Term-capability grants and protected sessions in `publicTerms` do not survive a 2-day `advance`, and `grantTermCapability` cannot be called twice (`input authority proposal or effect conflicts`). This blocked RC-settled.

**D4. Regression log truncated.** Severity: verification gap. The targeted server run stored only its last 15 lines, which hold the known HYB-466 failure. Rerun with the whole log kept before treating the targeted suite as green apart from HYB-466.

## Fixes after QA

QA was written read-only by a QA author independent of the implementation. The fixes below were made afterwards by the implementer on branch `feat/HYB-179-step10` from `662bb4fc`, macOS arm64, Go 1.26.4.

- **D1 fixed.** `contextBindingChoices` (`financialissuancedraftcontextsetup.go`) and `ownedBindingForConsumption` (`financialissuanceconsumptionterms.go`) now recheck the contract through the reference port, using the same rule as `bind_term` and `approve_term_binding` (known and not voided, `contractrefs.go`).
  - The draft context leaves out an approved binding whose contract is voided or unknown. When no choice remains, the draft context reports the existing readiness `terms_missing`.
  - Consumption, meaning draft approval preparation and approval, refuses with `prerequisite_failed`. That is a generic handler code, so no command declaration and no OpenAPI text change.
  - An unreadable registry fails closed with `dependency_unavailable`.
  - The binding record itself stays `approved`.
  - Test: `TestAnApprovedBindingIsNotOfferedOrConsumedOnceItsContractIsVoided`.
- **D2 fixed.** Contracts-journal replay now refuses four kinds of record when the actor is not `contractSeedActor` and the record carries no proposal:
  - a `WriteSettle`;
  - a `WritePolicy`;
  - a first write (sequence 1, the start batch);
  - a batch holding a `change` event. No single-person command emits a change: only an approved change proposal (`contractamend.go`, carrying its decision in the same entry and checked by `amendApprovalReplays`) and the seed do.

  Start then fails with a configuration error naming the contract and the actor.
  - Renew, suspend, resume, end, withdrawal, evidence, reopen and void writes stay single-record. Renew rests on live enforcement: a single-person renew that keeps or shortens the term is legal, and the record alone cannot show the term it replaced.
  - **Seed exemption constrained.** The `contractSeedActor` exemption holds only within the seed batch:
    - only in the journal's leading run of seed-actor commands, before any other actor's command;
    - only with the seed reason;
    - never on a proposal;
    - only for the kinds `seedContracts` writes: a first-write batch, evidence and settlement.

    A seed-actor write outside the batch, or of another kind, refuses start.
  - **The seed actor cannot be a user.** Human user IDs are generated as `user-` plus 16 hex characters (`admin.go` `inviteUser` callers); re-invitation targets an existing user; the sample users are `sample-*`; service principals are `svc-*`. None can equal `seed`. Identity IDs are further limited by `identity.validID` to `[A-Za-z0-9._:-]`, at most the module's maximum length.
  - **No cutover marker.** Live single-person settlement existed only between step 3 (`45460108`) and step 7 (`5115cfa7`), both merged on 2026-12-03 to development builds. No deployment was authorized, and no contracts journal is committed. The two journals available locally (the step 9 view data and the QA data) hold only seed writes and proposal-approved writes, and they meet the rule.
  - A development journal written by a build in that window, with a member's single-person settlement, now refuses start. The fix is to discard that data directory and reseed it. This is fail-closed and needs no marker that could also admit forged records.
  - Tests:
    - `TestAProposalLessSettlementPolicyOrStartByAMemberStopsTheStart` (forged settlement, policy version, start and terms change);
    - `TestTheSeedBatchReplaysAndASeedWriteOutsideItStopsTheStart`;
    - `TestOnlyTheSeedBatchMayCarryTheSeedActor`;
    - `TestProposalLessReplayIsJudgedOnlyForSettlementPolicyFirstWritesAndChanges`.

    The existing restart tests (`TestContractsRestartReproducesEveryReadByteForByte`, `TestSettlementRecordsReplayAndArePinned`, `TestStartAndVoidRecordsReplayAndArePinned`, `TestChangeAndPolicyRecordsReplayAndArePinned`) still pass.
- **Mutants (review corrections).** Eight hand mutants of the change rule and the seed constraint were all killed: disabling the change rule, matching renew instead of change, never closing the seed run, and dropping each of the three seed-entry conditions (prefix, reason, no proposal), the seed kind check and the first-write limit on seed batches.
- **Mutants.** Nine hand mutants of the new guards were all killed:
  - dropping the voided skip;
  - continuing on a registry error;
  - removing the consumption recheck;
  - accepting a voided contract in the port rule;
  - removing the seed exemption;
  - disabling each of the three record rules;
  - skipping the replay check.
- **D3 recorded.** There is still no HTTP test path for binding terms after a clock advance, so RC-settled stays NOT_RUN over HTTP. It is a test fixture gap, not a product defect.
- **D4 rerun.** The targeted server run was rerun on the fixed code with `-v`, keeping the whole log (1,659 lines). Command: `go test -race -count=1 -v -timeout 40m -run 'Contract|Settle|Settlement|Terms|Term|Start|Void|Policy|Binding|Reference|Renew|Lapsed|Change|Proposal|AnotherWorkspace|SecondContract|Issuance' ./apps/api/server/`.
  - Result: 458 passed, 1 skipped (`TestIssuanceSetupActualScreenBrowser`, a browser test) and 1 failed, `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`, the known HYB-466 failure. There were no other failures. It ran in 1,410 s.
  - The individual results left UNVERIFIED above now pass: `TestASettlementApprovalRechecksTheContractLive` (QA02-4) and `TestASessionInASecondContractWorkspaceIsRefusedByTheGate` (R9).
  - A run of the same filter without `-v` on the base `662bb4fc` likewise failed only the HYB-466 test.
  - **After the review corrections** the filter, with `Seed` added, was rerun with `-race -v` (1,742 lines): 489 passed, 1 skipped and 2 failed.
    - One was the HYB-466 test.
    - The other was `TestADamagedOrUnreplayableContractsJournalStopsTheStart`, whose "missing billing profile" case appended a seed-actor first write after a member's write; the new seed-batch rule refused it first. The case now rewrites the seed's own first record with a missing profile (`rewriteContractJournal`) and passes, still refusing on the billing profile.
    - Every test in the server package that restarts from a journal was then rerun with `-race`: 323 tests in files that restart from or rewrite a journal, all passing (795 s).
- **Checks:** gofmt and vet are clean; `go build ./...` passes; `go test -race ./modules/contracts/` passes.

## Residuals for the HYB-179 close

- **Drafts approved before a void keep their approval.** Bindings to a voided contract are no longer offered or consumed, but an invoice draft already approved before the void is not revisited. Owner: HYB-220 (issuance).
- **The contracts journal is not authenticated.** There is no MAC over journal records. The replay guards catch a member's or a defective build's write, not a determined forger with write access to the data directory.
- **Development journals from the step 3–7 window refuse start.** A journal written by a build between `45460108` and `5115cfa7` with a member's single-person settlement needs its data directory discarded and reseeded.
- **Renew extension relies on live enforcement.** A renew record cannot be classified on replay; a term is extended only through a change proposal, which the live commands enforce.
- **D3 fixture gap.** RC-settled stays NOT_RUN over HTTP until the term-capability fixture survives a clock advance.
