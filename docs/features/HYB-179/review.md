---
title: HYB-179 review record
status: stable
ticket: HYB-179
updated: 2026-12-04
---

| Scope | Result |
| --- | --- |
| Design (financial, tenant, public contract) | Round 1 CHANGES REQUIRED (policy effective day, settlement recheck, journal atomicity and capacity, single-person term extension); round 2 CHANGES REQUIRED (reserve default, first policy version); round 3 CHANGES REQUIRED (void stranding) resolved by a constant-size void; APPROVE. Recorded in design sections 17 to 19. |
| Step 7 change review (financial, tenant, public contract) | APPROVE WITH CONDITIONS. Settlement proposals reuse the sequence pin, digest and lost-right close; approval reruns the dry run, binding and reference; voided contracts skip binding, reference and grace; the policy guard now treats a capture's `to_exclusive` as exclusive without allowing a policy inside a captured period; deviations 1-7 accepted. |
| Step 8 change review (financial, public contract) | APPROVE WITH CONDITIONS, then PASS on bounded re-review. Tenant isolation, the term-binding check with approval recheck under the domain lock, the cursor marks and the published digest definitions hold; pre-merge OpenAPI gaps (detail period parameters, record, terms and impact schemas, 422 fields), registry errors answering 503 and cross-contract cursors were fixed; `term_end` on the detail moves to step 9 (deviation 4). |
| Step 10 QA and domain verification (independent, read-only) | Recorded in [verification.md](verification.md). AUD-QA-02, the lifecycle side of REV01, the two-person flows and the section 3 decisions hold. D1 (a binding to a voided contract was still offered and consumable) and D2 (replay accepted a proposal-less settlement by a member) were fixed after QA, with no cutover marker. D3 (fixture gap) and D4 (truncated regression log, rerun with the full log) are recorded; NOT_RUN items name their owning tickets. |
| Step 9 design review (ui-designer, source only) | FIX (B1 approver stale wording, B2 rights summary, B3 focusable stale-blocked controls, B4 fingerprint overflow), then a new B5 (dead propose button for view-only readers), then PASS WITH NOTES on bounded re-review. Notes N1-N11 applied. Owner screen verification is pending in HYB-451 and is not claimed. |
| Step 6b change review (financial, tenant, public contract) | APPROVE WITH CONDITIONS. No retroactive billing from policy or change approvals; sequence pinning race-free; two-person integrity, tenant scoping and the binding exemption pass; deviations 1-6 accepted; the `cycle` read now means the cycle in force today. |
| Step 6a change review (financial, tenant, public contract) | APPROVE WITH CONDITIONS. Two-person start, void (no fail-open, terminal, bills nothing), AppendPlain compatibility, renew R19 boundaries, UTC today and horizon, and tenant scoping of the proposals read pass; deviations 1-5 accepted. |
| Step 5 change review (financial, tenant, public contract) | APPROVE WITH CONDITIONS. Two-person integrity, staleness rechecks, tenant scoping, capacity (closes step 3 C1, C3, C4) and the binding exemption pass; eligibility against revision N-1 accepted for terms approval. |
| Step 4 change review (tenant, financial, public contract) | APPROVE WITH CONDITIONS. End never blocked; binding rules, tenant equivalence, fail-closed outage, settlement checks and the hint property pass. Deviations 2 to 7 accepted. |
| Step 3 change review (financial, DBA, public contract) | APPROVE WITH CONDITIONS. Step 2b conditions met; atomicity, fail-closed paths, settings record, replay tenant scoping and the new start refusals pass. |
| Step 2b change review (financial, DBA) | APPROVE. Replay determinism, recorder ordering, format and pins pass; checking limits only after replay is accepted (fail-closed, recoverable by restoring the earlier setting); `ErrNotPeriod` has no current caller outside the module. |
| Step 2a change review (financial, DBA) | APPROVE WITH NOTES. Proration, policy alignment, grace, void, first policy and the workspace bound pass. Deviations accepted: a change or renew without a term end keeps the term in force; the settle hint blocker `grace_period`; horizon and renew limits in step 6; bare evidence references until step 4. |
| Step 1 change review (tenant, public contract) | APPROVE WITH NOTES. Rights split, gate and auth admission, `viewer_rights`, seeded grants and revocation pass; the result-authority golden hashes return exactly when only the contract grant seeding is removed. Deviations accepted: start-up capacity and reserve checks wait for step 3, the module workspace bound for step 2. |

**Conditions carried from step 1:**

- **Step 2.** Wire `contract_workspaces` into the contract limits and the module's workspace bound, remove it from the unread-settings guard and its note, and add a test that a session in a second workspace is refused by the gate.
- **Step 3.** Add the start-up capacity and reserve checks; the configuration error names the setting that does not fit; the PR states that configurations accepted since step 1 may now be refused at start; remove the journal settings' notes and guard entries once they are read.
- **Step 5 or 6.** The first command using `approve_contract_changes` rechecks the separation pins and `viewer_may_approve`.
- **Step 7 or 9.** The detail `actions` hints do not consider the reader's rights; O03 combines them with `viewer_rights`.
- **Server tests from design section 12.** An API client and the assistant are refused each contract command; lost-right cases for two-person approvals.
- **Step 8.** Document the contract reads, including the detail members, in the OpenAPI `x-reads`.
- **Guard.** `TestUnreadContractSettingsHaveNoServerReader` skips `contractsettings.go`; extend it when the remaining settings are read.

**Conditions carried from step 2a:**

- **Step 2b.** Restore replays with the recorded `Today`, never the replay clock. Pin JSON tags with `omitzero` for `Policy`, `Event.TermEnd`, `Record.Policy` and `Record.Today`; a stored `GraceDays` of 0 decodes as 0 (the 0-means-default rule is for settings only); a nil policy and a zero policy stay distinct; the zero day encodes as empty; pin the kinds `void` and `policy` and the state `lapsed`; void replays as withdrawing every event held at that point; policy supersession and lapsed points are derived, not stored.
- **Step 2b, or before HYB-205 or the step 8 port consumes it.** `ProrateAt` refuses an interval that is not a billing period of the cycle in force (start on a period start, end on the next period start); then remove the property-test exception for a quarter straddled by a monthly version.
- **Step 6.** `start_propose` refuses a held or voided contract ID (`revision_conflict`) with a test, because the module can re-start a voided contract. Enforce R19 on `contract.renew` (keep or shorten), the 3,660-day horizon on term ends and policy `from`, and refuse renew while lapsed. Refuse a policy version whose `from` is not after the last billed or issued period, or state how the correction is made (advance-billed periods would otherwise compare results with different suspended-day rules).
- **Steps 6 to 8.** Server hints for `lapsed` and the `void` and `policy` record rows; one exported module grace helper (for example `GraceUntil`) instead of the server copy, which also supplies `grace_until`; document `grace_period` and `grace_until` in the OpenAPI; the policy read shows the first version's empty `from` meaningfully.
- **Design text.** Section 5.5 states that a change or renew without a term end keeps the term in force, and that the first policy version has an empty `from` (in force from the beginning, equivalent for billing because earlier days are not started).

**Conditions carried from step 2b, for step 3:**

- The server calls `Restore` with a non-nil recorder before it serves any request or seeds anything, and seed writes go through the journal; preferably the module refuses a nil recorder and refuses ordinary writes until `Restore` has returned (a live write during replay would skip limits and not be recorded).
- A failed `Restore` stops start with a configuration error and its partial state is never served.
- The post-replay limit failure names the setting (for example `contract_batch` or `contract_writes`), and the settings notes say that lowering a limit below what is stored refuses start.
- The journal recorder runs under the registry mutex: it never calls back into the registry and stays bounded in time.
- The server record wraps the module `Op` with actor, reason and proposal decision; the size maxima are enforced on the encoded envelope before append; the measured sizes of the pinned kinds are recorded in design section 9.

**Conditions carried from step 3:**

- **Before step 5.** The capacity formula counts each module record as max(B, 4 KiB) + 256 B and each proposal as 24 KiB + 256 B, and counts the settings and seed records or states that they fit the slack (with `contract_batch` at most 5 the formula undercounts evidence, start, settle, reopen and policy records and framing, so reserve-class writes could hit the journal maximum and fail the registry).
- **Before step 6 or 7.** Encode the envelope with HTML escaping off, and reject control characters in `reason` at input or size the maxima for doubled escapes; rerun the maxima test with a worst-case reason (today a 256-byte reason of `<` refuses void, settle and reopen at the 128-byte ID maximum).
- **Steps 5 and 6.** Run the revision and billing-profile checks before the module write, so the apply after a successful append cannot fail (or prove that failure is fail-closed); a revision with no op must belong to the boot workspace and to a known or proposed contract; add the proposal-decision member as additive `omitzero` with pins and keep the restart comparison exception narrow.
- **Minor.** Name the field in the oversize `invalid_request` (for example `rationale`) or document the bare refusal; state in the design's failure section that a failed fsync whose bytes landed answers 503 but replays on restart; correct section 12 to say a torn tail refuses start.

**Conditions carried from step 4:**

- **Root decision on deviation 1 (2026-12-03), implement before step 6.** Writes that only lower or stop billing are exempt from the binding check, for the same reason the end is exempt: a suspend, the withdrawal of a future resume, the withdrawal of a future start and a renew that shortens the term. Writes that raise or redirect billing stay refused under a broken binding (withdrawal of a future end or suspend, a renew restoring a longer term, a future change). Until then the stricter reading is a known non-conservative choice (for example, a suspended contract whose profile became inactive cannot withdraw its future resume, so billing resumes unless it is ended).
- **Recommended.** Check the stage before the binding so refusal codes follow the hint order (stage, horizon, binding).
- **Step 5.** The terms commands enforce binding rules 3 and 4 for the proposed revision at proposal and approval; a revision with no op must be in the boot workspace.
- **Seed.** The seed binding check runs after the seed's journal writes, so a failed first start leaves an unchecked seed on the next start: check before writing or recheck the seeded contracts on every start.
- **Step 7.** `settle_approve` reruns the settle, binding and reference checks against live state, with a test for a reference purged or a binding broken between proposal and approval.
- **Step 8.** The port's `Bound` uses the same binding rule; document `binding`, `reference_standing`, `coverage`, `owner_standing` and `follow_up_standing` in the OpenAPI `x-reads`.
**Conditions carried from step 5:**

- **Before O03 offers approval (step 6 or 8).** Revision 1 of a new contract has no in-product approval view: expose pending proposals of contracts without a lifecycle, with terms and eligibility (`/contracts/{id}/proposals`).
- **Step 6.** `change_propose` and `change_approve` show eligibility gained and lost against the revision in force on the change's `from`; the shortening renew becomes exempt from the binding check once it has `term_end`; `contract.void` carries no binding check; enforce R19 and the 3,660-day horizon.
- **Still open from step 3 (C2), now also proposal decisions.** Encode the envelope with HTML escaping off and reject control characters in the rationale (a 256-byte reason of `<` refuses a withdrawal or a lost-right close at 128-byte identifiers); revisit admitting decisions to the byte reserve with that fix.
- **Setting note.** Withdrawn proposals of contracts without a lifecycle keep a `contract_contracts` slot.
- **Step 7.** Settlement approvals reuse the proposal machinery (digest, sequence moved gives `approval_stale`, lost-right close, rechecks at approval); recheck separation pins and `viewer_may_approve`.
- **Step 8.** Document `proposals`, the eligibility rows and `viewer_may_approve` in the OpenAPI `x-reads`.
**Conditions carried from step 6a:**

- **Design text.** Correct R2, R4, R5, R17 and section 5.5 to say the `contract_default_*` values are fixed for now (no settings).
- **6b change proposals.** Eligibility against the revision in force on `from`; two-person term extension within the horizon; lift a lapsed term only through a change with `term_end` after `from`; the `end_or_extend_needed` hint.
- **6b policy proposals.** `from` after the last billed or issued period, within the horizon and a period start under both cycles; refused on a voided contract (or state why harmless).
- **6b.** Withdrawing a future start through `contract.withdraw` leaves an empty lifecycle without a void record: route it to `contract.void` or label it identically.
- **Step 7.** Settlement of a voided contract moves to the two-person flow with no evidence and no grace; `settle_approve` reruns the binding and reference checks for other contracts.
- **Step 8.** OpenAPI `x-reads` for `/contracts/{id}/proposals`, `voided`, the start rows and `viewer_may_approve`; publish the digest definition (SHA-256 of `json.Marshal` with HTML escaping) or require clients to echo it.
- **Before step 7 merges.** Run the full `-race` server suite with a timeout above 60 minutes.
  Run on the step 7 branch before the final merge of main (240-minute timeout, about 100 minutes): only `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (known, HYB-466) and `TestResultAuthorityReadSnapshotsAreUnchanged` failed. The second was base drift: its pins were updated on main by HYB-201 step 12a, and it passes after main is merged, together with the hold tests at the summed count of 334 commands.
**Conditions carried from step 6b:**

- **Step 7.** Settlement proposals reuse the sequence pin, digest and lost-right close; `settle_approve` reruns the binding, reference and grace checks; a voided contract settles with no evidence and no grace.
- **Step 7 or later.** The policy guard compares `from` with a capture's `to_exclusive` as if it were the last day (one period stricter than designed): fix it or document it, with a property test of the boundary.
- **Step 8.** OpenAPI `x-reads` for the change and policy rows, `contract_sequence`, `withdraw_blocked: use_void`, `end_or_extend_needed` and the new `cycle` meaning; publish the three digest definitions or require clients to echo them.
- **Step 9.** O03 adds the change and policy propose and approve hints, shows eligibility against the revision in force on `from`, and offers `contract.void` where `withdraw_blocked: use_void` appears; label `cycle` as in force today.
- **HYB-205.** Before rating consumes `ProrateAt`: policy `from` also after the last issued document period; revision changes on periods captured in advance produce an approved correction, not a re-bill; the capture-based guard reads persisted state.
**Conditions carried from step 7:**

- **Before the HYB-179 close.** Replay refuses a proposal-less `WriteSettle`, `WritePolicy` or first-write start batch unless the actor is the seed actor or the record precedes a recorded cutover; document that change and renew events rest on live two-person enforcement because the record alone cannot classify them. Met in step 10 without a cutover marker, and tightened on step 10 review: a proposal-less batch with a change event is refused too, because no single-person command emits one, so only renew rests on live enforcement; the seed exemption is limited to the leading seed batch and its kinds. See [verification.md](verification.md), "Fixes after QA".
- **Step 8.** OpenAPI and command contract: `contract.settle` becomes a proposal; the settle family's `proposal` field, `contract_sequence`, `grace_until`, the `proposal_pending` and `proposal_limit` hints and `viewer_may_withdraw`; the settle digest definition or a rule that clients echo digests unchanged; the step 6b `cycle` meaning.
- **Step 9.** O03 settlement proposal and approval wording, the grace day, the voided-contract path and hidden actions, through the terminology guide in English, Korean and Arabic; owner screen verification (HYB-451).
- **Step 10.** AUD-QA-02 settlement situations through the API, including a reference purged and a binding broken between proposal and approval, and settlement inside the grace period.

**Conditions carried from step 8:**

- **Step 9.**
  - The console sends no extra query parameters to `/proposals` or `/policy`, and restarts paging from the first page on a 409 `revision_conflict` from `after`.
  - Serve the detail `term_end` together with the O03 update.
- **Step 10.**
  - QA covers a binding approved before its contract is voided: decide whether issuance or draft context refuses it, or record it as a residual.
  - QA covers terms bound to an ended or settled contract, which the check allows.
  - A cross-workspace read test for `/policy` and `/proposals`.

**Step 9 open notes:**

- **Terminology review.**
  - The three right labels ("Operate the contract lifecycle", "Record contract evidence", "Approve contract changes") need glossary entries.
  - The KO and AR strings are drafts.
  - The "Term lapses from" / "Term lapsed on" wording and the KO "기한 경과" and "최신 아님" choices go to TW.
- **Owner verification on screen (HYB-451).** Follow the reviewer's 17-state list in EN, KO and AR, at desktop with the side list, desktop full width and 767px or narrower. Most important:
  - lapsed, not-yet-started, voided and mismatched contracts;
  - each proposal kind as proposer, approver and reader without rights;
  - out-of-date and stale proposals;
  - a reader with no rights;
  - stale detail with focusable blocked controls;
  - the fingerprint disclosure at 320–375px;
  - the change and policy forms;
  - paged policy versions with the 409 restart;
  - the termination view standings;
  - RTL isolation.
- **Fingerprint disclosure.** The summary keeps the native disclosure marker. Confirm on render.
