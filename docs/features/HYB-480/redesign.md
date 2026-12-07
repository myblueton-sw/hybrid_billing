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
| First administrator | The installer becomes the first administrator at activation. On a non-sample installation, activation also grants the path rights (1.2), as `3dab0704` on the step-0 branch already does | Vantage, CloudZero and DoiT bootstrap one owner [D] |
| Granting roles | Any administrator grants or revokes a **role bundle** for a member in one action, with a reason. No second person is needed by default | Single-administrator RBAC everywhere in the references [D] |
| Optional approval | A workspace setting, **"Grants require approval"**, off by default. When on, a grant becomes a request that a *different* administrator approves. The requester and the recipient cannot approve, and requests expire after 24 h | Microsoft Entra PIM model [D] |
| Audit | Every grant, revoke, setting change and approval is ledgered and shown in the access history, readable by every administrator | Compensates for single-administrator grants |
| Money and data actions | The existing separation of duties stays: uploader ≠ publisher (`intakecmds.go:325-329`), mapping proposer ≠ adopter, input preparer ≠ confirmer, and every financial approval already designed | Approval before money goes out [D: Vantage, Chargebee]; owner decision |
| Access across tenants | Unchanged: request and approve | Microsoft GDAP [D] |

## 1.2 Role bundles

A bundle is a fixed list of existing rights. There are no new rights.

| Bundle (UI label to be reviewed with the glossary) | Rights | Purpose |
| --- | --- | --- |
| Administrator | `administer_installation` and the installation, trust, bulk and integration rights that activation grants (`signin.go:511-529`) | Manage people and settings |
| Billing data preparer | `import_sources`, `declare_mappings`, `run_normalization`, `run_reconciliation` | Upload, map, normalize, prepare the input review |
| Billing data approver | `verify_extractions`, `publish_inputs`, `adopt_mappings`, `confirm_input` | Publish, adopt, confirm |

- One person may hold both data bundles. The per-action separation in 1.1 still stops them from approving their own work.
- A two-person workspace therefore works like this: A holds Administrator and both data bundles, and B holds both data bundles. Each of them can act and each can check the other.
- One person alone cannot complete the path. That is deliberate (Q-R1).

## 1.3 Changes against the code

- **New command `access.grant_bundle`** with permission `administer_installation`. Fields: member, bundle, validity of at most the installation grant period (`installationGrants`), and a reason. It writes one console-client grant (conflict tolerated) and one person grant per right, at a new allowed grant site, and it is ledgered.
  - Its Hold row is "refuse", because it is an increase.
  - Under the approval policy it creates a request instead.
- **New command `access.revoke_bundle`** ends the bundle's person grants through `s.changes.Revoke`, the same pattern as `access.revoke_delegation`. Its Hold row is "allow", because it is a reduction.
- **The approval policy is a workspace setting, ledgered.**
  - Turning it on is allowed during a hold.
  - Turning it off is refused during a hold.
  - Turning it off needs a second administrator if one exists. The reason is that a single administrator must not silently remove a control that another administrator relies on.
- **`confirm_input` is granted directly by the bundle.** The input authority's two-person grant flow stays sample-only.
- **Removed against `971c778e`:**
  - the governor bootstrap;
  - the `path_authority` domain;
  - input authority construction on non-sample installations;
  - the `co_governor` ledger value.
- **Kept and ported from `3dab0704`:** activation path grants, `grantReconcile(user, now, rights...)`, and the fault and caller tests.
- **The existing access request flow is unchanged.** Bundles do not use it.

## 1.4 Tenant and security checks the review must cover

- **Scope:**
  - the workspace comes from the session only;
  - the member must be active and human in that workspace;
  - a bundle grant never crosses the workspace.
- **Escalation:**
  - an administrator cannot grant a bundle to themselves under the approval policy;
  - without the policy, self-grant is allowed only for the data bundles, never for Administrator (Q-R2).
- **Validity:** grants last at most 30 days. Renewal is one action, and the hub shows an expiry warning 7 days before.
- **Replay:** bundle grants are installation-kind grants, protected from request revocation (`ledger.go:138-139`). A test must show replay neutrality.

# 2. Connection wizard

## 2.1 One rule table, many screens

- The per-CSP decision tables in [references.md](references.md) section 3 become one versioned rule file. The proposed path is `packages/contracts/onboarding/csp-rules.json`, and the location will be confirmed by the architect role.
- Each question lists its options and the condition under which each option is valid, using earlier answers or detected facts. Each option leads to one of three outcomes:
  - a next question;
  - a setup recipe;
  - a **not-supported outcome**, with the reason and the alternative.
- The console renders only from this file, and the server validates submitted answers against the same file.
- **Completeness test.** It enumerates every reachable answer combination. Each must end in a recipe or a not-supported outcome, with no dead end and no option shown that is invalid. Every not-supported outcome in references.md section 3 must be reachable.
- **Detect, don't ask.** Facts the CSP can tell us after access is granted are not asked. Examples: AWS management account or member account; Azure agreement type; GCP dataset location; whether an export exists.
  - A question whose answer is detected is shown as a confirmed fact, which the user can correct.
  - We always ask the commercial relationship (reseller or end customer, billed or pro forma), because it decides meaning ([references.md](references.md) section 3).
- **Unavailable options stay visible.** They are disabled, with the reason and what to do instead (`usability.md:4`, `:13`).

## 2.2 Question order

| # | Question | AWS | Azure | GCP |
| --- | --- | --- | --- | --- |
| 1 | Cloud | — | — | — |
| 2 | Your relationship | Billed customer, or reseller (bill-transfer or Billing Conductor) | Direct (EA/MCA), partner (MPA), or customer of a partner | Direct, or reseller |
| 3 | Account or agreement | Management, member or standalone; detected after step 7 when possible | EA, MCA, MPA, MOSP, classic CSP; detected after consent | Billing account |
| 4 | Scope | Organization, account, billing group | Enrollment, billing account, billing profile, customer, subscription | Billing account |
| 5 | Price basis | Billed, pro forma | Invoiced, retail | Billed, rebilled |
| 6 | Destination | New bucket (recommended), existing | New storage, existing, firewalled | US/EU multi-region (recommended), regional |
| 7 | Give us read access | Quick-create stack | Deploy to Azure + consent | gcloud script in Cloud Shell |
| 8 | Create the export | Console steps (there is no prefill link [U]) | Console steps or the template | Console steps |
| 9 | Verify and wait | assume role, manifest | consent, manifest | dataset, table |

Steps 7 and 8 swap when the CSP needs the destination to exist first. The order lives in the rule file, not in the screen code.

# 3. Two-window usability

The admin works in our screen and in the CSP console at the same time. The rules for that:

1. **Open the CSP console at the exact place, prefilled.**
   - AWS: a quick-create stack URL with `param_` values.
   - Azure: Deploy to Azure, which cannot prefill parameters [D], so the parameters to paste are shown first, with copy buttons.
   - GCP: Open in Cloud Shell, or a gcloud script with a copy button, because Cloud Shell needs an allow-listed repository for credential access [D].
   - Links open in a new window. Our page stays where it was.
2. **Copy out, few values in.**
   - Every value we generate has a copy button and a monospace display: external ID, account ID, template URL.
   - Values the user must bring back are kept to the minimum. AWS needs none: a deterministic role name lets us build the ARN and poll `AssumeRole` [I]. Azure needs the tenant ID. GCP needs the billing account ID and the project.
   - Each pasted value is checked for format on paste, with an example of the correct form.
3. **We notice completion.**
   - After the user leaves for the CSP console, the step shows "Waiting for you to finish in AWS".
   - The screen checks every 15 s for up to 30 min, then hourly.
   - It moves on by itself when access works. A manual "Check now" button is always present.
   - No "I'm done" button is required.
4. **Explicit long-wait states.** The connection card shows one of these states:
   - Waiting for access
   - Access confirmed
   - Waiting for first export (up to 24 h for AWS, 8–72 h for Azure, a few hours for GCP, each from references.md)
   - Importing
   - Healthy
   - Needs attention, with the specific failure from references.md section 3.5 and the fix

   Closing the window keeps the state. The hub shows it on return.
5. **Instructions match the CSP console.**
   - Each step quotes the CSP's own labels and path, for example "Billing and Cost Management → Data Exports → Create".
   - Each step carries the date the labels were checked against the CSP documentation.
   - When the CSP UI language may differ, the English label is shown alongside the localized one.
6. **Half-screen layout.**
   - The guide must work at 640 px width beside a CSP console, verified at 640, 960 and 1440 px.
   - At narrow width, the step list collapses to the current step, with "Step 3 of 7" and next and previous controls. Copy buttons and the status stay in view without scrolling.
7. **Hand-off.** "Send setup steps to a colleague" creates a read-only link to this connection's guide, with our generated values but no secret. The colleague who has CSP console access follows it. The connection card shows who was sent what, and when.
8. **Resume.** Every answer and state is saved per connection. The wizard reopens at the first unfinished step.

# 4. Screen composition

All screens follow `service-screen-style.md`: full viewport width, readable text measure, neutral borders, no accent edge strips, and named external references. The ui-designer role leads the visual design. These are composition decisions to review, not a visual PASS.

| Screen | Composition | Replaces |
| --- | --- | --- |
| **S01 Cloud billing data (hub)** | A list of connection cards, with CSP, scope, state from 3.4, last delivery and next action. "Connect a cloud" opens the wizard. Under each connection there is a six-step checklist: upload, publish, mapping, normalize, prepare review, confirm. Each step shows its state, who acts next, and a deep link that carries provider, scope and period | The status page with sample disclaimers ([references.md](references.md) section 2, item 9) |
| **Wizard (inside S01)** | Left: questions from the rule file. Right: what this choice means, and the CSP-side steps. Collapses to one column at half width (3.6) | — |
| **S03 Upload** | The file and the invoice total for the month. Provider, scope and period come from the hub link. Mapping fields come from the adopted mapping and are shown read-only | 12 fields, 10 of them required |
| **S04 Mapping and runs** | Tabs renamed to "Mapping" and "Runs and review". "Adopt AWS FOCUS 1.2 mapping" is one proposal. "Normalize this month" is one button with derived IDs | Hand-typed IDs |
| **To-do list** | For each person: items waiting for them (publish, adopt, confirm), linked to the hub. The confirm link stays, but is no longer the only route | Hand-offs that nobody can see |
| **Access (M03)** | A member list with their bundles, "Give role" (bundle, days, reason) and "Remove". The approval policy switch, and pending requests when the policy is on. Rights show glossary labels, never raw keys | One request per right, with raw keys |

Target, to be re-counted from the build: about 20 interactions and 4 typed fields for one month, against about 80 and 27 today ([references.md](references.md) section 2).

# 5. Revised steps

Each step: one branch, one PR, a review class, and the server suite run alone. Screen steps carry a ui-designer review and the owner's screen check, which is not claimed by us.

| Step | Scope | Review |
| --- | --- | --- |
| R0 | Server: bundles, `access.grant_bundle` and `access.revoke_bundle`, the approval policy, activation path grants (ported from `3dab0704`), ledger and Hold rows | security, tenant |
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
  - (a) No: two people are always needed, as today.
  - (b) An optional "single-operator" workspace setting, off by default, that lets one person approve their own data steps, with each step ledgered as a self-review.

  **Recommendation: (a) now, (b) as a later step if a real customer needs it.** Vantage lets one owner approve invoices [D], but our rules keep two-person review for money.
- **Q-R2. May an administrator give themselves a data bundle without approval?**
  - (a) Yes for the data bundles, never for Administrator.
  - (b) Never.

  **Recommendation: (a)**, because the per-action separation still applies.
- **Q-R3. Notification of grants.** There is no in-app or email notification system today.
  - (a) The access history and a hub banner for other administrators now, with email later.
  - (b) Build email first.

  **Recommendation: (a).**

# 7. Risks and unknowns

- **Unverified CSP features:**
  - AWS: FOCUS with pro forma views, CloudFormation support for the export resource, KMS buckets, Data Exports deep links.
  - Azure: the ARM billing-scope export.
  - GCP: FOCUS for sub-accounts.

  The rule file marks each as unverified. The wizard then offers the console steps and does not promise the feature.
- **CSP console labels change.** Each guide step carries its check date, and a stale date of more than 90 days fails a docs check (to be built in R2).
- **Polling cost.** The intervals in 3.3 are bounded. Every check is read-only.
- **Single-administrator grants lower the control** compared with the four-eyes build. The approval policy and the audit are the compensating controls, and the review must judge them.

# 8. Review

Required before any code: an independent security and tenant design review of section 1, and a ui-designer review of sections 2 to 4 against named external references. Not yet held.

# 9. Verification of this document

- `python3 -m unittest discover -s tests/docs_format`: to be run before review.
- No credential, real account ID or customer data appears in this document.
