---
type: Design
title: HYB-480 redesign, simple permissions and the two-window cloud connection
description: Replaces the four-eyes step 0 with single-administrator role bundles plus an optional approval policy, and designs the per-CSP connection wizard as a rule table driving a hub screen built for working beside the CSP console. Supersedes design.md section 6 step 0 and step 5 once reviewed.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, permissions, onboarding, usability, aws, azure, gcp]
sources:
  - resource: design.md
  - resource: references.md
---

# HYB-480 redesign: simple permissions and the two-window cloud connection

Parent design: [design.md](design.md). Evidence: [references.md](references.md). Read on `origin/main` `b6e89016`. The four-eyes step 0 (`docs/features/HYB-480/step0-design.md` on branch `feat/HYB-480-step0`, `971c778e`) is not merged; this document replaces it.

# 0. Owner direction (2026-12-06 and 2026-12-07)

Faithful English rendering:

- "Screen composition is very important." "If usability is complex, there is no point building it."
- "Compare carefully with external vendors' references."
- Permission model: **simplify, with optional approval**. This was chosen from three options after the vendor comparison, which found no four-eyes approval for permission grants in any FinOps product read ([references.md](references.md) section 1).
- "Options change according to earlier selections, so the design must be good." "Each CSP environment is different."
- "Connecting a CSP is not done on this screen alone. Usability involves looking at two screens, ours and the CSP's, and must be considered seriously."

Unchanged from design.md section 0:

- We never write to a customer cloud. The customer acts in their own console, following our guide.
- Credentials and data stay outside the repository, and account IDs are masked.
- Real-account runs need the owner's go per run.

# 1. Permission model

## 1.1 Rules

| Area | Rule | Why |
| --- | --- | --- |
| First administrator | The installer becomes the first administrator at activation. On a non-sample installation, activation also issues both data bundles to them (1.2), as issue `activation` | Vantage, CloudZero and DoiT bootstrap one owner [D] |
| Granting task access | An administrator grants or revokes a **bundle** for a member in one action, with a reason. By default no second person is needed | Single-administrator RBAC throughout the references [D] |
| Optional approval | A workspace setting, **"Grants require approval"**, off by default (1.5). PIM model: no self-approval, requests expire after 24 h | Microsoft Entra PIM [D] |
| Audit | Grants, revocations, renewals, setting changes and approvals are ledgered (1.6). Every administrator sees them in the access history, and the hub shows a banner for them | Compensates for single-administrator grants |
| Money and data actions | The existing per-action separation of duties stays (1.4). It holds between distinct identities only (1.4, limit) | Approval before money goes out [D]; owner decision |
| Access across tenants | Unchanged: request and approve | Microsoft GDAP [D] |

## 1.2 Bundles

A bundle is a fixed list of existing rights. There are no new rights.

| Bundle (UI term "task access", pending technical-writing review) | Rights and terms | Recipient must be |
| --- | --- | --- |
| Administrator | `administer_installation` (installation kind). **Trust, bulk and integration rights are not included.** They stay activation-only, because trust changes need three distinct people (`trustevidence.go:154`) | membership role Administrator |
| Billing data preparer | `import_sources`, `declare_mappings`, `run_normalization`, `run_reconciliation` (installation kind) | membership role Administrator |
| Billing data approver | `verify_extractions`, `publish_inputs`, `adopt_mappings` (installation kind); `confirm_input` and `view_cost` with `inputauthority.EvidenceField` on `inputauthority.ResourceKind` (`inputreviewcommands.go:25`, `:178`, `:181-183`; `inputreviewlist.go:137`) | membership role Administrator |

- **Recipient role.** The gate refuses any installation action unless the session's membership role is Administrator (`modules/gate/gate.go:110`). A bundle given to another member would therefore be dead.
  - `grant_bundle` refuses a recipient whose membership role is not Administrator, with the code `invalid_request [member]`.
  - The screen says: "Task access needs the Administrator role. Change their role first." A link opens the role change.
  - The **membership role** Administrator and the **Administrator bundle** are distinct, and the UI wording keeps them apart.
  - A gate change that would let non-administrators hold data rights is deferred (Q-R4).
- **Granter holds the rights.** A granter must currently hold every right of the bundle they grant. Bundles do not use the rule in `access.request_grant` that the proposer must hold the right (`accessrequests.go:265-268`). This rule replaces it.

## 1.3 Commands and grant mechanics

- **Commands:**
  - **`access.grant_bundle`** (`administer_installation`). Fields: member, bundle, days (1–30) and reason.
  - **`access.revoke_bundle`** (`administer_installation`). Fields: issue and reason.
  - **`access.renew_bundle`** (`administer_installation`). Fields: issue, days and reason. It issues a new issue with the same rights and revokes the old issue once the new one is in force.
- **Issues and unique IDs.**
  - Each grant, renewal or activation is an **issue** `bundle-<n>` with its own grant IDs, `bundle-<n>-<right>-<user>` for the person and `bundle-<n>-<right>-console` for the console-client grant.
  - Unique IDs per issue avoid `AddGrant`'s conflict on any existing ID (`modules/auth/registry.go:294`). This is the pattern of `applyAdd` (`accessrequests.go:316`).
  - Each issue brings **its own console-client ceiling** with the same validity. Renewing therefore never leaves a person grant under an expired activation ceiling (`modules/auth/decide.go:263-266`).
- **Index.**
  - The server keeps `issue → {bundle, recipient, grant IDs, validity, state}`.
  - Activation grants are recorded as issue `activation`, so `revoke_bundle` finds them.
  - The index is rebuilt from the ledger records in 1.6.
- **Allowed sites.** One new grant site, `bundles.go issue AddGrant`, is named in `TestGrantChangesHaveFixedCallSites` (`revocations_test.go:134-158`). Revocation goes only through `grantEffects`.
- **Protection.** `protectedGrant` checks the action, not the kind (`ledger.go:138-140`). It is extended to grants whose ID starts with `bundle-`, so `access.request_revoke` cannot target bundle grants. A test covers both an installation right and `confirm_input`.
- **Request catalog.** The `confirm_input` and evidence `view_cost` console ceilings on the input-authority kind must not appear in the access-request catalog (`access.go:114`, `accessrequests.go:86-98`). The catalog skips `bundle-` grants. A test asserts that they are absent.
- **Revocation (`revoke_bundle`).**
  - The issue's person grants are revoked first and its ceiling last. This is the order fixed in the step-0 code review.
  - A partial failure leaves the issue `partially_revoked`. It logs the ended and remaining grant IDs, and a retry re-selects the open ones.
  - The directory's holder records are updated in the same step (`seed.go:325`, `directory.go:138-148`).
  - Two protections apply: the self-target protection, and the last-anchor protection used by identity changes (`admin.go:151-164`, `periods.go:50-58`). Nobody can revoke the last Administrator bundle of the last anchoring administrator.
- **Renewal of your own Administrator bundle.**
  - Self-grant of a new Administrator bundle is refused.
  - Renewing your own existing Administrator issue is allowed: same rights, at most 30 days, ledgered and shown in the banner.
  - This prevents a sole administrator being locked out on day 30.
  - Activation trust rights keep their own validity (`seed.go:259`), unchanged.
- **Tenant scope.**
  - The workspace comes from the session only. Resolve answers `NotFound` when the workspace is not the boot workspace, the pattern of `accessrequests.go:187`.
  - The recipient is looked up in the session workspace's member list. Unknown and foreign IDs are refused in the same way (`accessrequests.go:229-230`).
- **Concurrency.**
  - Every bundle command runs under the domain write lock (`commands.go:224-228`). The policy check, the eligibility check and `AddGrant` sit in one critical section.
  - A test turns the policy on while a grant is in flight and shows that exactly one of them wins, consistently.
- **Hold rows.**
  - Refused during a hold: `grant_bundle`, `renew_bundle`, request approval, and policy off.
  - Allowed during a hold: `revoke_bundle`, request rejection, withdrawal, and policy on.
  - Increases are also refused while the ledger blocks increases (`ledger.go:228-237`).
- **Public contract.** The commands enter the generated OpenAPI and the step-up list automatically (`openapi.go:19`, `stepup.go:44`). The screen-binding register (`docs/ui/screen-binding-register.md:185`) is updated.

## 1.4 Separation of duties and its limit

- **Per-action checks that stay**, verified in code:
  - uploader ≠ publisher (`intakecmds.go:324-328`);
  - intake proposer ≠ approver (`:381`);
  - adoption proposer ≠ approver (`normalizecmds.go:187`);
  - replacement proposer ≠ approver and run opener (`:457`, `:462`);
  - preparer ≠ confirmer (`inputreviewcommands.go:164`).
- **Fail closed.** On a non-sample installation, an empty preparer is refused instead of passing (`inputreviewcommands.go:164`).
- **Limit, stated honestly.** These checks compare user IDs. One administrator can create or invite a second identity, promote it (`admin.go:511-519`) and give it a data bundle. That administrator then completes the money path alone. Compensating controls:
  - the audit;
  - a banner flag, "approver access given to a member created or promoted within 7 days", that the granter cannot dismiss;
  - under the approval policy, a second administrator approves every bundle grant.

  With only one administrator, nobody sees the banner, and the audit is the only control.

## 1.5 Approval policy

- **Eligible administrator.** Defined as in `accessrequests.go:67-71`: an active human with the membership role Administrator who holds `administer_installation`.
- **Turning it on.** Allowed only when at least two eligible administrators exist. It is allowed during a hold.
- **While it is on:**
  - `grant_bundle` and `renew_bundle` create a request.
  - The approver must be eligible and differ from the requester and the recipient. A renewal of one's own issue needs an approver who differs from the requester.
  - With exactly two administrators, each renews their own issue and the other approves.
  - Requests expire after 24 h and are rechecked at approval: recipient state, role, workspace, the granter's rights and the policy (pattern `accessrequests.go:298-306`, `:411-418`).
  - **Reductions aimed at another administrator also need approval.** The rule is defined by effect: any command that reduces another eligible administrator's membership, membership role, role period, user state or Administrator issue. The commands known today are:
    - `revoke_bundle`;
    - `identity.change_role`;
    - suspension and removal (`admin.go:519-541`);
    - `identity.depart_user`;
    - `identity.set_role_period` when it shortens the period (`trusthold.go:156`);
    - `bulk_revocation.execute` when the list targets an administrator (`modules/bulkrevoke/registry.go:62`, `apps/api/server/bulk.go:191`).

    A test enumerates every mutating command with an identity or grant effect and asserts that it is either on this list or cannot target another administrator. These requests use a request kind `admin_reduction` in the same bounded store, with its own Hold rows (approve: allow, as a reduction; reject and withdraw: allow).
  - Reductions of non-administrators and of oneself stay single-administrator.
- **Turning it off:**
  - It needs the approval of a second eligible administrator.
  - If none exists (the other has left, been suspended or lapsed), the change is **delayed by 72 h**, ledgered and shown on a banner that every administrator sees, and it can be cancelled during that time.
  - Pending requests are withdrawn when the policy goes off, and that is ledgered.
- **Request store.**
  - It is bounded to 256 pending requests.
  - It is registered in `proposalStores`, so bulk revocation and departures close pending requests (`bulk_cover_test.go:177-196`).
  - Its Hold rows are in 1.3.

## 1.6 Ledger, audit and restart

- **New decision kinds, recorded as a contract change.**
  - `bundle_issue` follows the intent → confirmed or aborted pattern of `increases.go:52-87`. It carries issue, bundle, recipient, grant IDs, validity, granter and reason.
  - `bundle_revoke` is a `revoke_grant` line with `ended_grants`, using the `EndedGrants` field built in `971c778e`.
  - `access_policy` covers on, off, delayed off and cancel.
  - `bundle_request` covers request, approve, reject, withdraw and expire, for both the `bundle` and the `admin_reduction` kinds.

  Every new field is `omitempty`. Lines written before this change keep their bytes. An older binary cannot read the new lines, so **downgrade is unsupported** and this goes into the release notes.
- **Replay.**
  - The policy setting and the issue index are restored from the ledger, so **the policy survives a restart**.
  - Grants and identities are process memory and are wiped at restart. Activation re-arms (`seed.go:82-95`), and replay re-creates no grant.
  - **Earlier activations.** Issues from an earlier activation epoch are restored as "ended by restart". They are history only: revoke and renewal refuse them with `invalid_stage`.
  - **Fresh activation resets the policy.** A fresh activation after a restart has one administrator, so it resets the policy to off with a ledgered `access_policy` reset line, and the banner states it. The alternative was keeping the policy on, which would force every grant through the 72 h path.
  - A test shows that replay of bundle lines is neutral for identities and grants, restores the policy, marks earlier-epoch issues as ended, and resets the policy at a fresh activation.
- **Access history.** It records only session events today (`accesshistory.go:115-132`). A grant event type is added for bundle issue, revoke, renew and the policy, readable by administrators.

# 2. Connection wizard

## 2.1 One rule table, many screens

- The per-CSP decision tables in [references.md](references.md) section 3 become one versioned rule file. The proposed path is `packages/contracts/onboarding/csp-rules.json`; the architect role confirms the location.
- **Questions and options.** Each question lists its options, and each option the condition under which it is valid. A condition is built from earlier answers or detected facts.
- **Outcomes.** Each option leads to exactly one of these:
  - a next question;
  - a setup recipe;
  - a **not-supported** outcome, with the reason and the alternative;
  - a **conflict** outcome, when a detected fact contradicts an earlier answer. Example: the user said "management account" but a member account was detected. The outcome names both values and offers either to use the detected value or to go back.
- **Single valid option.** When only one option is valid, it is shown as a fact and is not asked. Example: AWS, a billed customer, price basis "Billed". This follows usability.md "No control that does nothing".
- **Changing an earlier answer.** The screen shows an impact line, for example "Changes 3 later answers. The stack already created in AWS stays in your account." Downstream answers are invalidated, never silently kept.
- **One source of truth.** The console renders only from this file. The server validates submitted answers against the same file.
- **Completeness test.** It enumerates every reachable combination of answers and detected facts. Each must end in a recipe, a not-supported outcome or a conflict outcome. No dead end and no invalid visible option is allowed. Every not-supported outcome in references.md section 3 must be reachable, and every detectable fact gets a conflict case.
- **Detect, don't ask.** Account type, agreement, scope options, dataset location and whether an export exists are detected once read access works. A detected answer is shown as a confirmed fact that the user can correct. Only the commercial relationship is always asked, because it decides meaning.
- **Unavailable options stay visible.** They are disabled with the reason and the alternative (`usability.md:4`, `:13`).

## 2.2 Question order (connect first, then confirm)

This is the vendors' order: Vantage, CloudZero and DoiT connect first and discover afterwards ([references.md](references.md) section 1).

| # | Step | AWS | Azure | GCP |
| --- | --- | --- | --- | --- |
| 1 | Cloud | — | — | — |
| 2 | Who pays {AWS / Microsoft / Google} for this account? (the cloud's own name, never "CSP") | "We pay AWS directly" or "Our customer pays us; we pay AWS". The second branch then asks for bill-transfer or Billing Conductor | "We pay Microsoft directly (EA or MCA)", "We pay a Microsoft partner", or "Our customer pays us; we are the partner" | "We pay Google directly" or "Our customer pays us; we are the reseller" |
| 3 | Who does the steps in {AWS / Azure / Google Cloud}? | "Me" or "A colleague". A colleague gets the hand-off link (3.7). The note "They must be a member of this workspace" comes with an "Invite a member" link to M01 | same | same |
| 4 | Give read access | Enter the 12-digit account ID once. Then one quick-create stack creates the read role **and** the new bucket with its policy. "Use an existing bucket" is a secondary link | Deploy to Azure plus admin consent. The tenant ID is pasted | gcloud script. The script prints one connection code, which is pasted [I, to verify] |
| 5 | Confirm what we found | Management, member or standalone; the organization; the scope options | Agreement and billing scopes | Billing account and dataset location |
| 6 | Price basis | asked only on the reseller branch | partner or customer price view | rebilling export on the reseller branch |
| 7 | Destination | already made in step 4 unless an existing bucket was chosen | new, existing or firewalled storage | multi-region (recommended) or regional |
| 8 | Create the export | numbered console checklist, because there is no prefill link [U] | console steps or template | console steps |
| 9 | Verify and wait | assume role, then manifest | consent, then manifest | dataset, then table |

Typed values coming back to our screen: AWS 1 (account ID), Azure 1 (tenant ID), GCP 1 (connection code; 2 if the code proves impossible). The order lives in the rule file, not in screen code.

# 3. Two-window usability

The admin works in our screen and in the CSP console at the same time.

1. **Open the CSP console at the exact place, prefilled.**
   - **AWS:** quick-create stack URL with `param_` values.
   - **Azure:** Deploy to Azure. It cannot prefill [D], so the values to paste are shown first, with copy buttons.
   - **GCP:** a gcloud script with a copy button. Open in Cloud Shell needs an allow-listed repository for credentials [D].
   - **Window behaviour:** links open in a new window, and our page stays where it was.
   - **Wrong-account warning:** before the stack link we warn: "Sign in to the AWS account ending ••9012 before creating the stack."
2. **Copy out, few values in.**
   - Generated values (external ID, template URL, account ID) have copy buttons, a mono display and no truncation. "Copied" is announced.
   - Pasted values are checked on paste, with an example. A pasted ARN or console URL is accepted and the ID is extracted from it.
3. **We notice completion, without moving the user.**
   - **While away:** after the user leaves for the CSP console, the step reads "Waiting for you to finish in AWS".
   - **Checks:** while the page is open, every 15 s for 30 min, then every hour. After the window closes, the server keeps checking hourly, read-only. After 7 days with no success the connection becomes "Needs attention".
   - **On success:** focus and scroll do not move while the user types. A live region announces it, the document title changes ("Access confirmed · Cloud billing data") and a "Continue" control appears.
   - **Always visible:** "Last checked 14:02" and "Check now". No "I'm done" button is needed.
4. **Explicit long-wait states.** The connection row shows one of the states below. Closing the window keeps the state.
   - Waiting for access
   - Access confirmed
   - Waiting for first export (up to 24 h for AWS, 8–72 h for Azure, a few hours for GCP, per references.md)
   - Importing
   - Receiving data
   - Needs attention, naming the specific failure from references.md section 3.5 and its fix
5. **Instructions match the CSP console.**
   - Each step quotes the CSP's labels and path, with the date the labels were checked.
   - A "Not seeing this?" disclosure shows that date and the documented alternative path.
   - Korean shows the CSP's real Korean console labels, verified and never our translation.
   - Arabic shows the English console labels first, LTR-isolated, unless an Arabic console UI is verified.
   - Screenshots of CSP consoles are not used (rights).
6. **Half-screen layout (<768 px).** The step panel stacks in this order:
   1. "Step n of N" and the step title (18/24, 600);
   2. the copy-value block (mono 14/20, full value, LTR-isolated in Arabic);
   3. the CSP instructions (prose ≤60ch);
   4. a sticky bottom bar of 44 px controls: Previous, status text, and Next or "Open in {AWS / Azure portal / Google Cloud console}".

   When an answer changes N in "Step n of N", the live region announces the new count.

   "What this means" becomes a disclosure under the options. This is verified at 640 × 800 and 720 × 900 (half of 1440), with the header included.
7. **Hand-off: "Copy setup link for a colleague".**
   - The link needs sign-in as a member of this workspace. The design does not use bearer tokens. If a non-member must use it, that is a separate tenant-reviewed step.
   - Account IDs are masked, and no secret is included. The external ID is shown only to a signed-in member.
   - The row shows who copied the link and when.
   - It is offered at step 3, so users learn early that they lack the cloud rights. The membership requirement and the "Invite a member" link are repeated beside the copy action.
   - The guide view of S01 can be read by any active member of the workspace, whatever their membership role. Every action in it still needs its own right. R2 verifies this against `gate.go:110`.
   - A colleague who opens the link sees who sent it and which step is next.
8. **Resume.** Answers and state are saved per connection. The wizard reopens at the first unfinished step.

# 4. Screen composition

All screens follow `service-screen-style.md`: full viewport width, readable text measure, neutral borders, no accent edge strips, and named references. The ui-designer role leads the visual design. These are composition decisions, not a visual PASS. Screen IDs are added per `screen-review.md`, for example `s01:wizard:question:relationship`.

| Screen | Composition | References |
| --- | --- | --- |
| **S01 Cloud billing data (hub)** | A full-width shared `.data-table` with columns CSP, Scope, State (3.4), Last delivery, **Next: action — person**, and a period selector. Selecting a row opens its detail: a side panel at ≥1280 px, its own view below. The detail holds the six-step checklist; step 1 reads "Received" for connected sources and "Upload" for manual ones. Deep links carry provider, scope and **period** | Vantage connection status (Importing → Stable, "Run Checks"); DoiT "Healthy"; AWS Data Exports Healthy/Unhealthy |
| **Wizard (in S01)** | ≥1280 px: a 240 px step list (current step by weight and `aria-current`, no coloured edge), a flexible question area (prose ≤72ch) and a ~360 px context column with the CSP steps. 1024–1279 px: a "Step n of N" header and two columns. 768–1023 px: one column, with the context in a disclosure under the options. <768 px: 3.6 | CloudZero automated setup; Vantage connecting_aws; DoiT link-account; Azure Exports create steps; GOV.UK question pages and check answers (not yet researched) |
| **S03 Upload** | The fallback for manual sources: a file and the invoice total. Provider, scope and period come from the link. Mapping fields are read-only facts | No vendor evidence yet; research before R3 |
| **S04 Mapping and runs** | Tabs "Mapping" and "Runs and review". One "Adopt AWS FOCUS 1.2 mapping" proposal. One "Normalize this month" button | No vendor evidence yet; research before R3 |
| **To-do** | Items waiting for each person, linked to the hub. The confirm link stays but is no longer the only route | Vantage MSP "Awaiting Approval → Approve & Send"; Chargebee approvals |
| **Access (M03)** | Separate columns for **membership role** and **task access**, so the two meanings of "Administrator" never share a cell. "Give task access" lists every member. Members without the Administrator role stay visible but blocked (`aria-disabled` plus `aria-describedby`: "Task access needs the Administrator role."), with an inline "Change role" link. The link opens the M01 role change, which first states in one sentence what the Administrator membership role allows on its own, then returns to M03 with that member selected. "Remove", the approval policy switch and pending requests are also here. Glossary labels, never raw keys | Vantage RBAC; Microsoft Entra PIM |

## 4.1 Terminology

- "Receiving data" replaces "Healthy".
- Glossary entries pending technical-writing review:
  - "task access" (KO and AR candidates);
  - the bundle label "Workspace administration", which replaces "Administrator" for the bundle so it cannot be confused with the membership role.
- Price-basis words differ by CSP: billed, invoiced, rebilled, pro forma. One product concept is shown with the CSP's own term in brackets, with a glossary entry per CSP.
- The glossary caution that 공개 (publish) is not public disclosure stays.

## 4.2 Estimated interactions (design estimate, to be re-counted from the build)

The case is AWS, a billed standalone or management account, and two people.

| Phase | Interactions | Typed fields |
| --- | --- | --- |
| M03: A gives B task access | about 5, or 8–9 if B first needs the Administrator role | 1 (reason) |
| Wizard in our console | about 9 | 1 (account ID) |
| AWS console | about 10 (stack 2, export about 8) | 1 (export name) |
| Monthly path | about 18 | 1 (invoice total) |

- **First month:** about 32 to 35 interactions in our console plus about 10 in AWS, and 4 typed fields.
- **Later months:** about 12 to 14 interactions and 1 typed field.
- **Today:** about 80 interactions and 27 typed fields, the audit estimate in references.md section 2.

# 5. Revised steps

Each step: one branch, one PR, a review class, and the server suite run alone. Screen steps carry a ui-designer review and the owner's screen check, which is not claimed by us.

| Step | Scope | Review |
| --- | --- | --- |
| R0 | Server: bundles, issues and `grant_bundle`, `revoke_bundle` and `renew_bundle`, the approval policy and request store, ledger kinds and replay, activation issue (ported from `3dab0704`), Hold rows, fail-closed preparer. May split into R0a (bundles, without the policy) and R0b (the policy) | security, tenant, public contract |
| R1 | Console: M03 bundles and policy, glossary labels for intake and normalize rights | ui-designer, tech-writer |
| R2 | Rule file, completeness test, wizard and hub shell, with AWS rules first | ui-designer, architect, public contract |
| 1 | AWS reader and column admission (design.md step 1, unchanged), plus the AWS wizard recipe and the quick-create template | design.md step 1 classes |
| R3 | S03 and S04 simplification and the to-do list | ui-designer, financial (S03 total), tenant |
| 2, 3 | Azure and GCP readers plus their rule entries and recipes | design.md classes, plus ui-designer |
| 4, 6, 7 | As in design.md | as in design.md |

design.md step 5 (guide screens) is absorbed into R2 and the per-CSP steps.

# 6. Questions for the owner

Each question stands alone. The recommendations are root's.

- **Q-R1. May one person alone complete the data path** (upload, publish, adopt, confirm) in a small workspace?
  - (a) No: two distinct people are needed, as today.
  - (b) An optional "single-operator" setting, off by default, under which one person approves their own data steps, each ledgered as a self-review.

  **Recommendation: (a).** (b) switches off a money control and would need its own financial and security review. Note: (a) holds only between distinct identities (1.4).
- **Q-R2. May an administrator give themselves a data bundle without approval?**
  - (a) Yes, for the data bundles only. It is refused under the policy, ledgered and shown on the banner.
  - (b) Never.

  **Recommendation: (a).** Its real limit is the second-identity case in 1.4, not self-grant itself.
- **Q-R3. Notification of grants.** There is no notification system today.
  - (a) The access history plus a banner for administrators now, with email later. The banner cannot be dismissed by the person who made the grant.
  - (b) Build email first.

  **Recommendation: (a).** With one administrator nobody sees the banner, and audit is the only control.
- **Q-R4. Should members who are not administrators be able to hold data task access?** Today the gate allows installation actions only for the membership role Administrator (`modules/gate/gate.go:110`), so everyone on the data path must be an administrator by role.
  - (a) Keep it. Everyone on the data path is an administrator by role, but holds only the bundles given.
  - (b) A gate change that admits listed data rights for members, which needs its own security review.

  **Recommendation: (a) now.** It needs no gate change. The role and the bundle are shown separately.

# 7. Risks and unknowns

- **Unverified CSP features:**
  - AWS: FOCUS with pro forma views, the CloudFormation export resource, KMS buckets, Data Exports deep links.
  - Azure: the ARM billing-scope export.
  - GCP: FOCUS for sub-accounts, and whether the script can print one connection code.

  The rule file marks each one, and the wizard falls back to console steps.
- **Console labels change.** Every guide step carries its check date. A docs check fails when a date is more than 90 days old (built in R2).
- **Polling.** The interval is bounded (3.3), and every check is read-only.
- **Single-administrator grants lower the control** compared with the four-eyes build. The policy, the audit, the banner and the 72 h delayed off are the compensating controls. A malicious sole administrator can still act alone through a second identity (1.4).
- **Downgrade.** The new ledger kinds make the ledger unreadable to older binaries (1.6).
- **A lapsed administrator misses the warning.** Under the policy, A can withhold approval of B's own renewal. B then lapses, and the 72 h off-delay applies. The banner goes to eligible administrators, which B no longer is. This is a residual until email notification exists (Q-R3).

# 8. Review

- **Security and tenant design review, round 1** (of `d8436f84`, section 1 and section 7): FAIL. Blockers were folded as follows:
  - B1, data bundles dead for non-administrators → the recipient-role rule in 1.2 and Q-R4;
  - B2, renewal and fixed IDs → issues, unique IDs, a ceiling per issue and own renewal (1.3);
  - B3, policy bypass → 1.5, with reductions on administrators under approval and the delayed off;
  - B4, `confirm_input` terms, inspect right, protection and catalog → 1.2 and 1.3;
  - B5, ledger contract and restart → 1.6.

  Conditions were folded as follows:
  - C1 → 1.4, with trust rights removed from the bundle (1.2);
  - C2 → 1.2;
  - C3 → 1.3, revocation;
  - C4 → 1.5;
  - C5 → 1.3, concurrency;
  - C6 → 1.3, tenant scope.

  Recommendations: R1 → 1.4, R2 → 1.3. A bounded re-review of section 1 is required.
- **ui-designer design review, round 1** (of `d8436f84`, sections 2 to 4): PASS WITH CONDITIONS. Folded as follows:
  - C1, connect first → 2.2;
  - C2, AWS account ID → 2.2 and 3.1;
  - C3, single option, conflict, change impact → 2.1;
  - C4, hand-off link → 3.7;
  - C5, waiting → 3.3;
  - C6, the 640 px specification → 3.6;
  - C7, hub at MSP scale → section 4;
  - C8, wizard layout and IDs → section 4;
  - C9, terminology → 4.1.

  R1 (references per screen) → section 4. R2 (pasted values, "Not seeing this?") → 3.2 and 3.5.
- **ui-designer bounded re-review** (of `c18760cc`, sections 2 to 4): PASS WITH CONDITIONS. All round-1 items were resolved. New items were folded as follows:
  - N1, colleague membership and readability of the guide → 2.2 step 3 and 3.7;
  - N2, the M03 role-first composition → section 4 M03 and 4.2;
  - N3, the wording of the payer question → 2.2 step 2;
  - recommendations R-a → section 4, R-b → 3.6, R-c → 4.1.

  These are wording and composition folds with no change to behaviour, so no further design re-review is needed. The visual review follows at build.
- **Security and tenant bounded re-review** (of `c18760cc`, section 1): PASS WITH CONDITIONS. Blockers B1, B2, B4 and B5 and conditions C1 to C6 were resolved, and B3 partly. New items were folded as follows:
  - N1, the list of reductions by effect plus the command list and enumeration test → 1.5 and 1.6;
  - N2, earlier-epoch issues and policy reset at fresh activation → 1.6;
  - N3, the lapsed-administrator residual → section 7.

  The reviewer stated these can close in R0 without another design round. The R0 change review checks them.

# 9. Implementation notes and deviations (R0a)

R0 is split as allowed in section 5. R0a implements 1.2, 1.3, 1.4 (fail closed) and the bundle part of 1.6. R0b carries 1.5, the `access_policy` and `bundle_request` kinds, the policy reset at fresh activation, the reduction enumeration test and the banner. Each deviation below is recorded for the R0 change review.

- **Activation issues are numbered.** Activation records three issues `bundle-<n>` with origin `activation`, not one literal issue `activation`:
  - administration, which adopts the existing `installation-<user>` and `installation-console` grants;
  - billing data preparer;
  - billing data approver.

  Reason: issue IDs must stay unique across restarts, because earlier-epoch issues are restored from the ledger. One bundle per issue lets revoke and renew act per bundle. Recording the administration issue is what lets a sole administrator renew on day 30 (1.3).
- **Activation path grants.** The data bundles at activation go through the bundle issuer, the one new grant site `bundles.go issueBundle AddGrant`. The step-0 `grantIntake`, `grantNormalize` and `grantReconcile` rights parameters are not ported, and those helpers and the sample seed are unchanged. Fault points are `bundle-issue` and `bundle-cascade`. Reason: `confirm_input` and evidence `view_cost` belong to the approver bundle and need the same issue, protection and revocation path.
- **No reason in the ledger.** `bundle_issue_intent` lines carry issue, bundle, recipient, grant IDs, validity, origin, renewed issue and granter, but not the reason. Reason: the existing guard `TestLedgerHoldsNoRationaleOrLogin` forbids rationale in the decision ledger. The reason stays in the in-memory issue index.
- **Kind names and format.** The kinds are `bundle_issue_intent`, `bundle_issue_confirmed` and `bundle_issue_aborted`. These lines, and `revoke_grant` lines with `ended_grants`, are written as format v3. An older binary therefore refuses to start with "written by a newer version" instead of isolating the ledger. The newer-version probe in `modules/decisionledger/identity_test.go` moved from v3 to v4.
- **Issue as target.** `revoke_bundle` and `renew_bundle` take the issue as `target_id`, not as an `issue` body field. This is the pattern of `access.request_revoke`.
- **Duplicate issues.** `grant_bundle` refuses with `invalid_stage` when the recipient already holds an active issue of that bundle; renewal extends an issue. As a result, self-grant of a data bundle (Q-R2 (a)) succeeds only when the granter holds the rights through grants outside an active issue of that bundle.
- **Renewal and partial states.** An expired issue can be renewed. A partially revoked issue can only be revoked again. A recipient who is no longer eligible at renewal is refused with `invalid_request [member]`, as at grant.
- **Self-target.** `revoke_bundle` refuses any issue whose recipient is the caller, data bundles included.
- **Failed issue.** If a grant fails after the intent line, the grants already added are revoked through `grantEffects`, which writes a `revoke_grant` line, and `bundle_issue_aborted` is written.
- **Replay.** A restored issue is `revoked` when any of its grants appears in a `revoke_grant` line, and `ended_by_restart` otherwise.
- **Access history.** Issue, revoke and renew add the kind `access_changed`, with reason `bundle_issued`, `bundle_revoked` or `bundle_renewed`, to the recipient's own access history. A workspace-wide view for administrators and the banner are not in R0a.
- **Changed existing test.** `TestInputReviewHTTPUnseededNeverPreparesOrGrants` now finds approver-bundle grants on the input-authority kind after activation. It accepts only those and closes them before its original checks.
- **Bundle ceilings in other reads.** The integrations read lists console-client grants and already hid installation actions. It now also hides `bundle-` grants, because the approver ceilings `confirm_input` and evidence `view_cost` are managed by the bundle commands (`integrations.go`). `TestInputAuthorityHTTPUnseededUnsupported` now accepts `confirm_input` grants on an unseeded server only when they are bundle grants.
- **Installation-right comparisons.** Holder records and the last-anchor check match administration grants against the administration bundle's own terms (`administers`, `bundles.go`), so `administer_installation` is still compared directly only in `accessrequests.go holdsAdmin` (`TestM03UsesTheInstallationKindPredicate`).
- **Test worlds close their servers.** The shared `setup` and `restartWith` helpers did not close their servers, so each test world kept about 17 descriptors open until the process ended. With the R0a tests the full suite reached the 61,440 per-process limit ("too many open files"). Both helpers now register `Close` as a cleanup, and `TestTestWorldsCloseTheirFiles` checks that repeated worlds, a bundle world and a restart do not grow the open descriptors. No descriptor leak was found in the server itself: a baseline probe on `3063bb77` grew by the same 17 descriptors per unclosed world.
- **Failures not caused by R0a.** On a clean export of `origin/main` `3063bb77` on this machine (go1.26.4), `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (engine digest from build info), `TestOnlySignInOpensSessions` (`demogrants.go`) and `TestAFocusChargeKeepsFourEyesAndRefusesARepublishedManifest` also fail. The last passes when run alone on this branch.

- **Change review (2026-12-07).** The independent security, tenant and public-contract change review of `9ba4a833` passed with no blocking finding. Two non-blocking findings were fixed: renewal now refuses with `invalid_stage` when the issue was already renewed or another active issue of the same bundle exists for the recipient (`TestRenewalRefusesAnIssueThatAnotherActiveIssueReplaced`), and bundle replay no longer runs after an identity replay error (`ledger.go`). Two are carried to R0b: a revocation that fails partway leaves the grants it already ended only in the `bundle_revoke_partial` log line, not in a `revoke_grant` ledger line; and expired issues whose grants are closed stay in the in-memory index (capped at 1,024) until restart.

# 10. Verification of this document

- `python3 -m unittest discover -s tests/docs_format`: to be run before review.
- No credential, real account ID or customer data appears in this document.
