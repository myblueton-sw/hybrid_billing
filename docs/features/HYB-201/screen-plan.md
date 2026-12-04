---
type: DesignRecord
title: HYB-201 step 13 VM history screen plan
description: Placement, layout, states, copy, command flows and sub-steps for the VM history screens of HYB-201 step 13 in B02 Metering and asset history, from the read-only ui-designer proposal of 2026-12-04, with root decisions on the open items.
status: draft
ticket: HYB-201
updated: 2026-12-04
tags: [HYB-201, W-13, vmhistory, screens, B02]
sources:
  - resource: design.md
---

# HYB-201 step 13 VM history screen plan

This plan is a design proposal. It is not a rendered review and not owner screen acceptance; the owner verifies the screens (HYB-451).

## 1. Facts that shape the plan

- F1. No runtime path creates VM sources: `queueVMCollection` has no non-test caller and `vmhistory.collect` is not wired. A running server shows only the empty state.
- F2. No read lists pending aggregate proposals or their digests; only the proposer receives the digest, so a second administrator cannot approve from the screen.
- F3. The attribution read carries no record digest, which `vmhistory.energy_take` requires.
- F4. No read the session can reach exposes `vm_billing_zone`, whether the source is synthetic, or which of the two vm history rights the viewer holds.
- F5. `coverage_unavailable`, `use_pending`, `aggregate_not_due`, `quantity_unavailable` and `energy_unavailable` all reach the console as `dependency_unavailable`. `PoolCoverage` is unwired, so every energy take is refused today; `energy_charge` defaults to off.
- F6. The source id is `provider:account`, so `synthetic-vcenter:` identifies the synthetic source.
- F7. `CommandPanel` refuses past `datetime` values; day and period values go in as `fixed` values shown as `facts`.

## 2. Placement

| Screen | Gets | Why |
|---|---|---|
| B02 Metering and asset history (`/meters`, under S04) | The VM history workbench. Tabs in workflow order: `collection` (new, default), `assets`, `intervals` labelled "Daily usage records", `attribution` (new), `statements` (new), `capacity` (new, installation workspace only). | Its purpose is asset history, intervals, attribution and gaps; one screen in task order keeps the flow self-explaining. |
| S01 Connections | One line in a `synthetic-vcenter` connection's detail linking to B02 `?view=collection&source=…`. | S01 owns connections; collection health stays with the VM source data. |
| S04 Source data | Nothing new; it stays B02's navigation parent. | VM history is not cost rows. |
| P06 Demo and scenarios | Nothing in step 13. | P06 is an unbound preview. |

In live mode B02 hides the preview tabs `gaps` and `meters`; their content moves into the asset detail, and deep links with `view=gaps` or `view=meters` open `assets`. Navigation: Costs and allocation › Source data › Metering and asset history › tab.

## 3. Shared layout

- Full viewport width; gutters 32 / 24 / 16; prose at most 72ch (60ch in Arabic). Fields `repeat(auto-fill, minmax(14rem, 20rem))`, dates 12rem, buttons 44 px (36 px in rows under a fine pointer).
- Rhythm: header to rights line 24, rights line to work summary 16, summary to tabs 24, tabs to lead 24, sections 32 (24 below 1024), heading to content 12, summary line to table 8.
- Type: title 24/32 (20/28 below 768), h2 18/24 600 with `.section-rule`, h3 16/24 600, body 16/24, secondary 14/20 muted. Ids, digests, codes and times in mono 14/20 inside `<bdi dir="ltr">`. Numbers in `.cell-num`, end-aligned, tabular, unit in the column header only.
- Header: title plus a neutral tag "Synthetic data — not countable" for a synthetic source. A rights line names only the clauses the viewer holds: "You can view VM history. You can propose and approve daily usage records (Approve VM history changes). You can record attribution, take energy uses and seal statements (Record VM billing)."
- The rights line follows the sources read's `rights` booleans, which say only what the commands will accept apart from step-up and trust hold (approval only in the installation workspace); the command still rechecks.
- The header shows the sources read's `billing_zone`, the zone in effect now, and `billing_zone_next` when an approved change is due. Day lists, drafts and seals cut each day's edges by the zone in effect on that day, which can differ from the header.
- Source bar: a select only with more than one source; otherwise "Source: `<id>`".
- Work summary `.kpi-strip` (4 / 2 / 1 columns), each cell linking to its tab: Windows at risk, Proposals awaiting approval, Records waiting for an energy use, Stale energy uses. Zero reads "None"; unknown reads "Not available" with its reason.
- Tabs use the shared `.tab-list`; each tab opens with a lead paragraph giving its purpose and next step.
- Master–detail at 1280 px and wider (list 1/3, min 22rem); a step view below; `.row-list` cards at 640 px and narrower.
- Energy is shown in MJ by moving the decimal point of the exact µJ string twelve places and trimming trailing zeros (formatting only); kWh appears only where the server supplies the floored line, with "1 kWh = 3.6 MJ." stated once. Seconds are grouped integers with a secondary "24 h 0 min"; byte-seconds and vCPU-seconds stay exact in base units.

### Shared states

| State | Treatment |
|---|---|
| Loading | "Loading {list}…" with a static skeleton and `aria-busy`. |
| 403 | "Denied: you cannot view Metering and asset history. Viewing needs Approve VM history changes or Record VM billing." |
| 404 | "This {source/asset/host} is not in this workspace, or it does not exist." with "Choose another source". |
| 503 | "VM history is unavailable right now. Nothing is shown rather than partial data." with "Try again"; for uses, "Energy uses are unavailable right now." |
| 422 on attribution of a VM | "Attribution is shown for hosts only. Choose a host." |
| Synthetic | Page tag, and in results: "Synthetic source — never countable for billing." |
| Unknown code | Shown in mono, never dropped. |

## 4. Panels

- `collection` (checkpoints). Lead: "Each stream is collected per UTC day in windows. A window must be fetched before the source discards it. Next: review assets and usage." Facts: source retention, window lag, server time. Streams table: Stream 16, Applied up to 18, Windows at risk 12, At-risk range 24, Expired windows 12, State 18 ("Needs action: {n} windows will be lost if collection does not reach them by {until}.", "Note: {n} windows expired at the source. Results over them are Incomplete.", "No windows at risk"). A disclosure lists expired windows; a muted line says days waiting for permission to resume and refused windows are not shown yet.
- `assets` (assets, asset, usage). Lead: "Review what each VM and host was, where it ran and what it used. Only Complete and Settled results can be billed. Next: propose daily usage records." List: Asset 50, Kind 18, Lifetime 32, cursor pager, no client filters. Detail: facts; usage form (From, To, default the previous whole UTC day) with results Measure 18, Result 14, Covered (s) 12, Not covered (s) 12, Amount 16, Reasons 28 using "Complete — billable", "Settled — billable; {n} s settled", "Incomplete — not billable", "No data in this period"; configuration entries (Organisation key, Seconds, vCPU-seconds, Memory byte-seconds, Disk byte-seconds; the `None` entry reads "No organisation key — never billed"); energy counters; spans, placements and counters tables with their cursors; links to the asset's daily usage records and, for hosts, attribution.
- `intervals` "Daily usage records" (aggregates, proposals). Lead: "A daily usage record freezes one asset's usage for one billing-zone day. One administrator proposes it and another approves it. Next: record host energy attribution." Awaiting approval first (Proposal, Asset, Day, Proposed by, Proposed at, Result, Action: "Review and approve" or, for one's own, "Withdraw" with "You proposed this; another administrator must approve it."), fingerprint in the O03 form; then Propose (Asset, Day, "Review proposal"); then Approved records (Day, Revision, State, Standing, Configuration, Energy, Approved by, Approved at; `superseded_pending` reads "Needs action: Changed after approval — a new revision is needed.", `raw_evicted` reads "Raw readings removed — record no longer usable.").
- `attribution` "Host energy attribution" (attribution, uses). Lead: "Each host's daily energy is split among organisations by allocated vCPU time. Idle energy is borne by the service provider and takes every rounding remainder. Recording a day takes an energy use, so the same host energy is never billed twice. Next: prepare usage statements." Notes for energy charge off and for the overlap checks. Form: Host, First day, Last day (up to 31 days). Day table: Day, Record, State, Host energy (MJ), Idle (MJ), Unattributed (MJ), Energy use, Action (Record attribution, Take energy use, Release use), with a shares disclosure showing server values only. Energy uses table and a "Needs action" list of unreconciled items.
- `statements` "Usage statements" (drafts, sealed lists). Lead: "Prepare a statement for one organisation and whole billing-zone days, check the draft, then seal it. Sealing records exactly the draft you checked." Prepare: kind (Energy (kWh) / Capacity (vCPU, memory and disk hours)), Organisation, First day, Last day ("Whole days in the billing zone {zone}"). Draft panel "Draft — not sealed" with lines (Line, Quantity, Unit, Not billed (remainder): "Less than one 0.000001 {unit} step; kept on the statement, never carried."), the disk line note "What allocated disk means is not decided yet; no consumer uses this line.", citations and exclusions (temporary reasons marked "Blocks sealing"). A blocked readiness line disables Seal; otherwise "Seal statement". Sealed statements list with withheld and superseded notes.
- `capacity` "Profile and capacity" (installation workspace only): profile facts and a capacity table (Item, Used, Bound, Share; MiB with exact bytes).

## 5. Command flows

All commands use the shared `CommandPanel`, target `vm-source:<source>`, carry rationale and step-up, pass chosen values as `fixed` shown as `facts`, and generate ids once per panel open (`agg-`, `attr-`, `stmt-`, `qst-` + day + 6 random hex) so retries are idempotent.

| Action | Command | Fixed | Notes |
|---|---|---|---|
| Propose daily usage record | `aggregate_propose` | proposal, asset, day | Two-person note |
| Approve | `aggregate_approve` | proposal, digest | Needs the proposals read |
| Withdraw | `aggregate_withdraw` | proposal | |
| Record attribution | `attribution_record` | record, host, day | `use_pending` success is an outcome, not an error |
| Take energy use | `energy_take` | record, digest | Needs the attribution digest |
| Release use | `energy_release` | use | "Releasing frees this host time for another consumer. It is refused while a sealed statement cites the use." |
| Seal energy statement | `statement_seal` | organization, from, to, digest | Editable `statement` id |
| Seal capacity statement | `quantity_seal` | organization, from, to, digest | Editable `statement` id |

Seal note: "Sealing records exactly this draft, fingerprint `{short}`. The server prepares the draft again and seals only if the fingerprint still matches; otherwise nothing is sealed. A sealed statement cannot be changed or unsealed here. Corrections need two administrators and are not available yet."

Refusal copy: `evidence_stale` on seal "Not sealed: the draft changed after you prepared it. Prepare the draft again, check it, then seal." with "Prepare draft again"; on take "Not taken: the attribution record changed since you loaded it. Reload the day and try again."; `invalid_stage` per command (seal: a cited day is already sealed, the facts changed, the organisation is unknown, or the profile bills used capacity; record: the day is blocked or no longer matches; take: unknown or superseded record or the host time is already used; release: cited by a sealed statement or not in this source; approve: no longer waiting or a fact is in use); `prerequisite_failed` "Not sent: a limit was reached (too many days, hosts or VMs in one statement, or the journal budget is full). Seal a shorter period or fewer hosts. If the journal is full, an installation administrator must raise its capacity (Profile and capacity)."; `revision_conflict` on seal as a field error "This statement ID is already used in this workspace. Choose another.", otherwise "Not sent: the data changed while you were working. Reload and try again."; `permission_denied` names the missing right; `dependency_unavailable` "Not sent: a required check or service is unavailable right now. The day may still be collecting or not yet due, an energy use may be missing, or an overlap check may not be connected. Nothing changed. Try again later." with "Try again"; `approval_stale` "Not approved: the proposal changed after you loaded it. Review it again."

Outcomes: "Proposed: daily usage record {id}. Another administrator must approve it.", "Approved: {asset}, {day}.", "Recorded: {record}; energy use taken.", "Recorded: {record}; the energy use was not taken ({code}). Take it from this row when the check is available.", "Recorded: {record}; no energy use expected (energy charge off).", "Taken: {use}.", "Released: {use}.", "Sealed: {statement} for {organisation}, {period}."

## 6. Sub-steps

| Step | Scope | Review |
|---|---|---|
| 13a | Server, additive: pending proposals read with digests; `digest` per attribution record; `billing_zone`, `synthetic` and the viewer's two rights on the sources read; the reason behind `dependency_unavailable` where it can be named without leaking another workspace. | Public-contract and tenant review |
| 13b | B02 live switch, client reads, exact formatters, header, rights line, work summary, tabs, `collection`, `assets` | ui-designer review |
| 13c | `intervals`: proposals, propose, approve, withdraw, approved records | ui-designer review |
| 13d | `attribution`: days, record, take, release, uses, needs action | ui-designer review |
| 13e | `statements`: drafts, seals, sealed lists, superseded, withheld | ui-designer and financial review |
| 13f | `capacity`, S01 link, `screens.json` tabs, navigation label, glossary entries, screen item ids | ui-designer and TW review |

Corrections of sealed statements and un-claiming change billing amounts and need their own design and an independent financial review; step 13 shows them as not available yet.

## 7. Terminology drafts

EN terms: Daily usage record (aggregate), Usage statement (Energy / Capacity), Seal statement / Sealed, Host energy attribution, Idle (borne by the service provider), Unattributed, Energy use, Not billed (remainder), Fingerprint (digest), Applied up to / Windows at risk / Expired windows, Complete — billable / Settled — billable / Incomplete — not billable, Synthetic data — not countable, Billing zone. Korean and Arabic drafts need TW and native-language review. "Usage statement" conflicts with the glossary's `statements` (진술) and I01 internal statements (내부 명세); "Seal" carries the open 봉인 versus 확정 question; 13f records both in the product glossary as open questions for the terminology review.

## 8. Root decisions

- Populated states (F1): render tests with fixtures cover the populated states; owner browser verification of populated states is recorded NOT_RUN until collection is wired. No sample VM seed is added, because it would be a new data path needing its own review.
- The tab structure, MJ display, generated ids, nothing in P06 and S04, and moving `gaps` and `meters` into the asset detail are root defaults that the owner judges at screen acceptance.
- External domain references (VMware Aria Operations showback, Stripe draft and finalize, GOV.UK check answers) were named from general knowledge and are fetched and recorded before 13b implementation.

### External references (fetched 2026-12-04, step 13b)

| Reference | URL | Taken | Not taken |
|---|---|---|---|
| VMware Aria Operations 8.16, Showback VM Cost dashboard | https://techdocs.broadcom.com/us/en/vmware-cis/aria/aria-operations/8-16/vmware-aria-operations-configuration-guide-8-16/predefined-dashboards-in-vrealize-operations-manager/cost-dashboards/consumer-layer/showback-vm-cost-dashboard.html | One group selector drives every widget (here: the source bar drives the summary and tabs); a summary row above a member list with a per-VM detail (work summary, asset list and asset detail). | Month-to-date cost, projected cost and potential savings: B02 shows measured usage, not money, and the reference costs are estimates. The 8.18 docs.vmware.com page redirected to a generic guide index and was not used. |
| Stripe, How invoicing works | https://docs.stripe.com/invoicing/overview | A draft can change; finalizing makes most details immutable; corrections replace or credit rather than edit (13e: "Draft — not sealed", seal records exactly the checked draft, corrections not available yet). | Payment, void and uncollectible states: a sealed usage statement is not an invoice. |
| GOV.UK Design System, Check answers pattern | https://design-system.service.gov.uk/patterns/check-answers/ | Show the answers before the final action, make clear nothing is done until confirmed, and name the action on the button (13c and 13e review-then-confirm panels: "Review proposal", "Seal statement"). | Two-thirds column: service screens use the full viewport width. |

### Step 13b implementation notes

- Live switch: B02 renders the VM history service for a signed-in session (`liveMeters` in `app/live-screens.ts`) and the preview otherwise; `service=local` is not used. The screen draws its own six-tab `.tab-list` from the `view` parameter, because `screens.json` tabs change in 13f; the shell's B02 tab bar is hidden for the live screen, as for other live service screens. `view=gaps` and `view=meters` open `assets`.
- `collection` and `assets` work; `intervals`, `attribution`, `statements` and `capacity` show their lead and "Available in a later step." `capacity` is shown to every session until 13f restricts it to the installation workspace.
- Copy: English follows this plan. Korean and Arabic strings are drafts; the screen root carries `data-copy="draft"` for them until TW and native-language review in 13f. Strings added beyond this plan: the empty state ("No VM history source is in this workspace…"), "Not tracked for this stream", "Not collected yet", "Not applicable", "Not shown for an incomplete result", "Not counted", the session and rejected-request states, the usage window note, and the source, zone and pager labels.
- Usage amounts: energy in MJ by moving the decimal point of the exact joule string six places (µJ twelve places); CPU and memory used keep the server's exact total and unit. Amounts of an incomplete result are not shown.
- Work summary: windows at risk from the checkpoints read; proposals from the sources read's pending count; records waiting and stale uses from the workspace uses read, counted for the source, and "Not available" when the read fails or more items wait than the read lists.
- Populated states are covered by render tests with fixtures; owner browser verification of populated states stays NOT_RUN (F1).

### Step 13b review outcome

- ui-designer review of the 13b console change: CHANGES REQUIRED (codes shown raw, bare dashes, focus after open, back and paging, and an unchecked usage period), corrected in the step's single commit; re-review PASS, with five small notes also taken (expired-window disclosure wording, a dead CSS rule, the shared field-error style, a reason code that no read emits, and the first-page button staying mounted while loading).
- Not verified: the focus moves need a runtime browser check; static render tests cover only their markup. Korean and Arabic copy stays a draft pending TW and native-language review. Owner browser verification of populated states is NOT_RUN (F1).

### Step 13c implementation notes

- `intervals` works: Awaiting approval (proposals read with `family=aggregate`, integer-offset pager), Propose (Asset and Day fields checked before review; the proposal ID `agg-` + day + 6 hex is generated when "Review proposal" opens the panel and reused for retries) and Approved records (aggregates read for one asset, taken from the `asset` parameter or the records form).
- The decision panel opens below the awaiting table for one row at a time. Approve sends `proposal` and `digest`; Withdraw sends `proposal`. The expected revision is the proposals read's `server_revision`, read again just before sending. Without Approve VM history changes the row and the Propose section say which right is needed instead of offering the action.
- Strings added beyond this plan: the empty states, "Showing {from}–{to} of {total}.", the field hints and errors, the panel notes for propose, approve and withdraw, "Not approved: you proposed this…", the withdraw refusal and outcome, the outcome for a proposal closed because its proposer lost the right, "Current" for an approved record with no standing, "Replaced by a later revision" for the superseded state and standing, a "Billing zone:" line under a record day cut in a zone other than the header's, and the day column header "Day ({zone})".
- After propose, approve or withdraw, the sources read is fetched again in the background; the tab stays mounted and keeps its outcome notice, so the work summary's proposal count updates.

### Step 13c review outcome

- ui-designer review of the 13c console change: CHANGES REQUIRED for two refusal texts (the limit text named statement limits, and the dependency text named energy uses and overlap checks that propose, approve and withdraw never meet), corrected with the reviewer's exact copy. Non-blocking notes also taken: background reload of the sources read, an empty Day field, the waiting-time hint wording, no unlabelled digest in the awaiting table, "Day ({zone})" headers, plain end-aligned revision numbers, and "Current" / "Replaced by a later revision" standings.
- Proposer identity checked: the session read returns `answer.User()` as `user`, the command context's `User` is the same `call.Answer.User()`, and the proposals read returns the stored proposer from that context, so the own-proposal comparison uses one identifier.
- Not verified: focus moves and live command flows (step-up, sending, server refusals) need a runtime browser check. Korean and Arabic copy stays a draft. Owner browser verification of populated states is NOT_RUN (F1).

### Step 13d implementation notes

- `attribution` works: a Host, First day and Last day form (host from the `host` parameter, days empty; at most 31 days, checked before reading), the day table, the energy uses table with an integer-offset pager, and the "Needs action" list of this source's unreconciled items.
- Each day row joins its record (or frozen record) with the energy use: "No energy use expected (energy charge off)" when the record expects none, "Waiting for an energy use" or a stale use from the unreconciled list, the use ID from the first 100 uses of the workspace, otherwise "Taken; listed under Energy uses", or "Not known" when the unreconciled list is incomplete. One action per row: Record attribution (Record again for a record changed after recording), Take energy use, or Release use; an action that cannot be taken stays visible with `aria-disabled` and its reason. Release is also offered from the energy uses table.
- The shares disclosure lists the server's per-organisation microjoules as MJ; idle and unattributed are their own columns; the screen sums nothing.
- Takes are refused today because the pool coverage check is not wired (`energyuse.Ports.Pool` is nil, so `ErrCoverage` maps to `dependency_unavailable`); the tab says so in a note and in the take refusal, and a record taken with energy charge on reports "the energy use was not taken (dependency_unavailable)" as a success outcome.
- Record IDs are `attr-` + day + 6 hex, generated when the record panel opens. The expected revision is the uses read's `server_revision`, read again just before sending. After a command the days and uses reload, and the sources and summary uses reads reload without unmounting the tab.
- Strings added beyond this plan: the two notes' exact wording, the form hints and errors, the day and use states listed above, row action names ("{action} for {host}, {day}"), disabled reasons, empty states, the panel notes for record and take, the per-command refusals for `invalid_stage`, `dependency_unavailable`, `prerequisite_failed`, `permission_denied` and `invalid_request`, the blocker words, and the hosts-only refusal shown when the ID is a VM.

### Step 13d review outcome

- ui-designer review of the 13d console change: CHANGES REQUIRED (D1: the take refusal and the overlap note did not say that nothing is billed while takes are refused, or what to do), corrected with the reviewer's exact copy. Non-blocking notes also taken: the release note says a released use cannot be taken again while takes are refused, Record again has its own note naming the replaced revision, the energy charge note and the shares lead were reworded, an open use period reads "Still in effect" and a missing time "Not stated", and the uses table widths changed (Use 12, State 10).
- Not verified: focus moves and live command flows (step-up, sending, server refusals) need a runtime browser check. Korean and Arabic copy stays a draft. Owner browser verification of populated states is NOT_RUN (F1).

### Step 13e implementation notes

- `statements` works: Prepare (kind radio with Energy first, organisation select from the organisations read or an ID field when that read fails, first and last day empty), the draft panel, Seal through the shared `CommandPanel`, and the sealed lists (kind and organisation filter; "All organisations" is refused outside the installation workspace and the tab then asks for an organisation).
- The period sent is whole days in the header billing zone: midnight of the first day to midnight after the last day, converted with the zone's offset on each date. A period the server finds not whole days (for example across a zone change) is refused with "The period is not whole days in the billing zone…".
- Amounts: every quantity, total, citation amount and remainder is the server's string. The only formatting is a decimal shift: microjoules to MJ (12 places), quantity remainders from millionths to vCPU-seconds or byte-seconds (6 places). Nothing is grouped, summed or rounded on the client; "Cited" and "Excluded" are list lengths.
- Readiness: an exclusion with `use_pending` or `energy_unavailable` (energy) or `quantity_unavailable` (capacity) is marked "Blocks sealing" and keeps Seal `aria-disabled` with the reason; `use_pending` adds a link to Host energy attribution. Without Record VM billing Seal is disabled with that reason.
- Seal sends `organization`, `from`, `to` and the displayed draft `digest` as fixed values and an editable `statement` ID (`stmt-` or `qst-` + first day + 6 hex, generated when the panel opens). The expected revision is the draft read's `server_revision`, read again before sending. `revision_conflict` is shown as a field error on the statement ID; `evidence_stale` offers "Prepare draft again".
- Shared change: `CommandPanel` takes two optional props, `initial` (starting field values) and `fieldError` (maps a refusal to one field's error); other callers are unchanged.
- Strings added beyond this plan: the prepare hints and errors, the draft read refusals (period too long, not whole days, unknown organisation), the readiness lines, the exclusion reason words, the sealed list filter and empty states, the withheld and superseded notes, and the seal refusals for `invalid_request`, `dependency_unavailable` and `permission_denied`.

### Step 13e review outcome

- Financial review of the 13e console change: APPROVE WITH CONDITIONS, no blocker. Residual recorded: day edges are midnight in the billing zone in effect now, so a period before or across a billing-zone change cannot be prepared (the server refuses it as not whole days and the tab says so). Follow-up: compute per-day edges from the zone history or `billing_zone_next`.
- ui-designer review: CHANGES REQUIRED (line codes shown raw, limit and readiness wording, and the not-whole-days refusal without the zone), corrected: line codes read as words with the code beneath (also as seal fact labels), the reviewer's limit, readiness and not-whole-days texts (the last names the current zone). Non-blocking notes also taken: the invalid-stage wording, the withheld note, "Not stated" for a missing period end or sealed time, "None" at zero for cited and excluded counts, the missing right checked first in readiness, the billing zone in the seal facts, and "Name (ID)" plus the ID hint in the sealed-list organisation filter.
- Owner question: statements show exact ungrouped server strings (no thousands separators), while other tabs group digits. Keep ungrouped exact strings on statements, or group them for reading?
- Not verified: focus moves and the live seal flow need a runtime browser check. Korean and Arabic copy stays a draft. Owner browser verification of populated states is NOT_RUN (F1).

### Step 13f implementation notes

- `capacity` "Profile and capacity" works: the counting profile (version, state, origin, a pending change, the settings in effect as words with their codes, the counter labels and the workspace's billing zone changes) from `/vmhistory/profile`, and "Journal space and limits" from `/vmhistory/capacity` in two tables: Journal storage (Item, Used (MiB), Limit (MiB), Share (%)) and Counts and limits (Item, Used, Limit), then the yearly need per source, the days until the workspace budget is full and the server's instruction for a full budget, shown exactly. Both reads are read-only; nothing on the tab changes a setting.
- MiB is computed from the exact byte count with integer arithmetic (BigInt), rounded half up to two places ("< 0.01" below that) and grouped; the exact bytes are the secondary line. Share is the server's percent; the client sums and divides nothing else. A measured zero reads 0 with 0 bytes; a value the server does not report reads Not measured, Not reported, Not set or Not applicable instead of 0.
- Installation workspace only: the tab is drawn only when the sources read's `approve_vm_history_changes` right is true, the one signal the console has, because the server grants it only in the installation workspace. Elsewhere the tab is not drawn, `view=capacity` opens `collection`, and the rights line adds "Profile and capacity is shown only to administrators of the installation workspace who can approve VM history changes." Residual: an installation-workspace user without that right does not see the tab although the server would serve the reads; with no VM history source the screen shows its empty state and no tabs, so the tab cannot be reached.
- `screens.json` B02 tabs are the six live tabs with their Korean labels; the shell's tab labels for B02 come from the screen's own copy, so the preview and the live screen name the tabs alike. The signed-out preview shows the gap and reset evidence under `collection`, keeps `assets` and `intervals`, and shows "Available after you sign in" for `attribution`, `statements` and `capacity`; the preview's models and meters panel, which no tab reached any more, is removed. `navigationLabels.B02` is "Metering and asset history".
- Screen item ids: `B02:vm:source`, `B02:vm:rights`, `B02:vm:summary`, `B02:vm:views`, one per tab (`B02:vm:collection` … `B02:vm:capacity`), and `B02:vm:profile` and `B02:vm:journal-capacity` inside capacity; the screen reports the shared ones and the open tab's. The review context names producer `vm-history` (profile `vm-history-service-v1`, commands connected).
- Glossary: the section 7 terms are in the product glossary under "B02 VM history (HYB-201 step 13)", English final and Korean and Arabic as drafts. The "Usage statement" conflict with O03 `statements` (진술) and I01 internal statements and the 봉인 versus 확정 question are recorded there as open, not resolved. Korean result words were aligned to the glossary (완전 — 청구 가능, 정산됨 — 청구 가능).
- S01 link not built: no S01 surface lists the server's connector connections. S01 shows retained FOCUS connections and local intake connections, neither of which has a `synthetic-vcenter` provider, and the server has no connection list read. Adding one is a new public read and needs its own design and review.
- Strings added beyond this plan: every capacity label, value word and note, the profile state, boundary, charge, basis, unit and rounding words, the rights-line sentence above, and the preview's sign-in panel.
- Not verified: the focus move after "Read journal space again" and the rendered tables need a runtime browser check. Korean and Arabic copy stays a draft. Owner browser verification of populated states is NOT_RUN (F1).

### Step 13f review outcome

- ui-designer and technical-writing review of the 13f console change: CHANGES REQUIRED (terminology), corrected with the reviewers' exact copy: "사용량 명세" in the preview panel; the capacity section is "Journal space and limits" with "Read journal space again"; the limit refusals of intervals, attribution and statements say "raise the limit"; "Limit" replaces "Bound" in the table headers; the full-budget lead names who raises a budget and how, then introduces "The server's instruction:".
- Glossary: Journal, Journal budget and Counting profile added; recorded as open: "Capacity" in "Profile and capacity" means journal space and limits, not billed VM capacity, and whether to rename the tab is open; Arabic "سجل" stands for both history and journal (draft candidate "دفتر القيود"), pending native review.
- Non-blocking notes also taken: "Counting time step" for `granule` and "Unchanged-meter check after" for `still_seconds` (checked against the design: the attribution granule and the still-meter rule, codes unchanged underneath); a measured zero shows 0 and 0 bytes; the server instruction is body text in an English left-to-right span at most 72ch wide; the yearly-need lead and "Not estimated" no longer state a reference load or a cause the server does not supply; the B02 title in the planning copy is "Metering and asset history" like the navigation label.
- Technical-writing terminology review: CHANGES REQUIRED, corrected with the reviewer's exact text: a glossary row for "Metering and asset history" (B02 title and menu), the journal and journal budget definitions widened (every journal the screen shows; a storage limit in bytes, not a money budget), 확보된 수량용 메모리 / الذاكرة للكميات المحجوزة for claimed quantities, 수량 단위·끝수 처리 for the quantity step and rounding, and "journal space and limits" for the loading label. Non-blocking notes also taken: 저널 할당량 and 저널 저장 한도 recorded as candidates for 저널 예산, 에너지 청구 and 적용 중인 에너지 사용, a separate "journal space read" name in the read refusal, "host capacity" in the idle definition, and the B02 purpose line aligned with the new title.
- Legacy preview copy: `shared/catalog.json` still names B02 "Asset and measurement history" (`asset-measurements`). Its only console reader, `modules/operations/WorkQueue.tsx`, is not imported by any screen, so the text is not shown; it is left unchanged.
- Residual: the S01 link to `?view=collection&source=…` needs a connections list read that the server does not offer; it is not built.
- Not verified: rendered tables and focus need a runtime browser check. Korean and Arabic copy stays a draft. Owner browser verification of populated states is NOT_RUN (F1).
