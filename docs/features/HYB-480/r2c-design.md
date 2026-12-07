---
type: Design
title: HYB-480 R2c, the AWS connection hub, detail and wizard screens
description: Specifies the S01 cloud connection hub, the connection detail and the AWS setup wizard, built on the R2a rules and the R2b store. Before step 1, states that need a cloud call are shown honestly as not yet available.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, onboarding, screens, aws, usability]
sources:
  - resource: redesign.md
  - resource: references.md
  - resource: r2a-design.md
---

# HYB-480 R2c: AWS connection hub, detail and wizard

Parents:

- [redesign.md](redesign.md) sections 2 to 4, as folded;
- [r2a-design.md](r2a-design.md), the rules and evaluators;
- `r2b-design.md` on branch `feat/HYB-480-r2b-store`, the store, commands and reads, which merge before R2c code.

The visual design lead (ui-designer role) drafted this specification on 2026-12-07. It is based on source code and rules only: **no current S01 render exists**, so a comparison against the render follows the build. Owner screen acceptance is not claimed.

# 0. Root decisions on points raised by the designer

- **D1, step-up.** Step-up is a 15-minute window since the last sign-in, not a check on every command (`apps/api/server/stepup.go:18`, `:89-91`). A wizard session therefore needs at most one re-authentication, and only after 15 minutes. The wizard keeps the user's place through the re-authentication by the route (setup ID and step) and in-memory state only; a typed account ID is never written to Web Storage.
- **D2, scope in the hub list.** R2c adds `scope` to the R2b list projection: the `aws.scope` answer, explicit or implicit. This is a one-field change to the R2b read, owned by R2c and covered by the R2c change review.
- **D2b, masked account in the list.** The list read also gains `account_last4`, always masked (`••9012`) whatever the caller's rights, marked `x-additive` and `x-masking`. `scope` comes from the same evaluation as the detail read, so it follows `rules_changed` and is null when the cloud was removed or the scope is not yet determined.
- **D5, labels.** A label containing a run of 12 or more digits (any Unicode decimal digits, `\p{Nd}`, counted across spaces and hyphens) is refused, inline at W0 and on the server (`validLabel`), so a name like "Prod 123456789012" cannot defeat masking.
- **D3, the hand-off record.** Not stored; no precedent records the recipient (references R4). The hand-off is a copied URL with no record, and "who copied the link and when" (redesign 3.7) is deferred. This is a residual (section 9).
- **D4, membership note.** The R2b read needs the Administrator membership role plus an installation right; changing a setup also needs `administer_installation`. The hand-off note says: "They need the Administrator role and Workspace administration task access to continue; with the Administrator role and access to a data task they can read the AWS steps."
- **Mask format.** The display mask is `••9012`, as in redesign 3.7. design.md 5.6 keeps the log rule (no ID in logs).

# 1. Screen inventory and layout

S01 keeps its ID, route `/connections`, tabs and the Python local-connection content. R2c adds a "Cloud connections" section at the top of the connections tab, above the existing content and separated from it by a section rule. The routes below are proposals, and the build confirms them against the router.

| Screen | ID prefix | Route |
| --- | --- | --- |
| Hub | `S01:hub:*` | `/connections` |
| Detail | `S01:detail:*` | `/connections/cloud/{id}` |
| Wizard | `S01:wizard:*` | `/connections/cloud/{id}/setup?step={key}` |
| New setup | `S01:wizard:start` | `/connections/cloud/new` |

- **Routes.** The existing S01 links `#/connections/{connectionId}` (`Screen.tsx:173`). The build proves that no local connection ID can equal `cloud`, or adds a router test that `cloud` is matched first and a connection named `cloud` stays reachable through its encoded form.
- **Tab bar.** The detail keeps the S01 tab bar with the connections tab selected. The wizard hides it and shows "Back to connections".
- **Implementation IDs** follow the existing `S01:area:item` form (`Screen.tsx:59-65`). Every unit lists its item IDs in section 11 before code.

**Page frame.**

- Layouts switch on the **content pane width** (container queries on the main pane), not the viewport, because the console rail takes 246 px, or 210 px below 1280 (`apps/console/src/shared/styles.css:28`, `:1017`).
- Gutters are 32 px (pane ≥ 1200), 24 px (880–1199) and 16 px (< 880). There is no centred container.
- Prose is at most 72ch (60ch in Arabic), and so is the option list.
- Buttons size to their label, at least 120 px wide. They stretch only in the sticky bar in the one-column layout.

**Pane ≥ 1200 px** (a viewport of about 1510 px or wider; three wizard columns start there).

- **Hub:** a full-width `.data-table`. Selecting a row opens the detail in a 400 px panel at the inline end, with a 1 px neutral border on its start side only. Opening moves focus to the panel heading; Escape and the close control return focus to the row link; the panel state is in the URL (`/connections/cloud/{id}`).
- **Wizard:** three columns, 32 px apart: a 240 px step list, the question area (`minmax(0,1fr)`, at least 560 px), and a 320 px "In AWS" context column.

**Pane 880–1199 px** (about 1150–1510 px viewports, and 1280 px).

- **Hub:** no side panel; the detail is its own view, with "Back to connections".
- **Wizard:** a header with "Step n of N" and the title (18/24, 600), then two columns: the question and a 320 px context column. The step list moves into an "All steps" disclosure.

**Pane < 880 px** (about 1150 px viewports and narrower, including 1024 px).

- **Hub:** the table scrolls horizontally inside `.table-wrap`, with Name and Cloud first; `.row-list` at a pane of 640 px or narrower.
- **Wizard** (redesign 3.6), one column, verified at 640 × 800 and 720 × 900 viewports including the header:
  1. "Step n of N" and the title (20/28);
  2. the copy-value block (mono 14/20, never truncated);
  3. the prose and the options;
  4. an "In AWS" disclosure;
  5. a sticky 44 px bar: Previous, status text, Continue. On W10 it is "Previous · Steps listed · Back to connections".

**Detail.**

- The title is the setup label (24/32).
- A definition list shows Cloud, AWS account (mono), State and Next step.
- An answer summary follows, one row per path step. Implicit steps begin with "Fact:", and asked steps have a "Change" link.
- Actions: "Continue setup" (primary), "Copy setup link for a colleague" and "Retire".
- **Viewers without `administer_installation`:** the line "You can view this setup. Changing it needs Workspace administration task access." appears under the title. No edit control and no "Copy setup link" is shown, and the account ID is masked. They see the recipe read-only ("In AWS" content with copy buttons for the setting values), because that is what a colleague receiving a hand-off came for.
- **Retire** asks for confirmation: "Retire this setup? Its answers stay readable; it can't be continued." with "Retire" and "Cancel".
- **Label.** After W4 the default label becomes "AWS ••9012" unless the user changed it; it can be renamed in the detail (R2b `setup_answer` cannot rename, so renaming is deferred until a rename command exists; until then the default is set at start from the prefill only and the hub shows the masked account beside the name).

# 2. Wizard steps (AWS)

The order follows the rules, with screen steps W3 and W4 after the payer branch (redesign 2.2 steps 3–4).

Every option is a radio row:

- at least 44 px high, with a 16/24 label and a neutral 1 px divider;
- the selection is shown by the radio and weight 600, never by a coloured outline;
- **nothing is preselected unless it was answered or detected.**

**W0, start.**

- AWS is the only cloud, so it is shown as the fact "Cloud: AWS".
- The Name field takes 1–80 characters and is prefilled with "AWS".
- "Start" sends `setup_start`.

**W1, `aws.payer`.**

- Options: `direct`, `resell` and `partner_bills_us`.
- `partner_bills_us` leads to W12.

**W2, `aws.resale`** (shown on the resell branch only). Options: `transfer` and `conductor`.

**W3, who does the AWS steps** (screen step, not stored).

- "I'll do them" is the primary action. "Copy setup link for a colleague" sits beside it.
- The note is the D4 text, with an "Invite a member" link to M01 and a "Give task access" link to M03.
- Copying announces "Link copied". The link is **built**, not copied from `location.href`: the page origin and path (kept for sub-path hosting), the search `?service=api` that opens service mode, and `#/connections/cloud/{id}/setup?step={key}`. No other parameter is added. A test asserts that the search is exactly `service=api`, that the hash carries only `step`, and that the link has no run of 12 digits. The hub uses no `scope` query parameter, because `App.tsx:125` already reads `scope`.
- When the setup is resumed, W3 counts as done once the account ID or any later answer exists.

**W4, the account ID** (value `aws_account_id`).

- **Field.** Label: "AWS account ID". Help: "12 digits. Open the account menu at the top right of the AWS console; the number is next to Account" [D, references R5].
- **Input.** `inputmode="numeric"`, mono, 14ch wide, `dir="ltr"`.
- **Paste and blur.**
  - Spaces and hyphens are stripped.
  - If the text contains `arn:aws:…::NNNNNNNNNNNN:`, the 12 digits are taken from it.
  - Otherwise a single run of 12 digits is taken.
  - Only the 12 extracted digits enter state, the request, the live region or error text. The raw paste is never stored or sent.
- Taking the ID from pasted text is said inline: "Account ID taken from the pasted text."
- When W4 opens, focus goes to the step heading and the announcement is followed by focus on the field, so paste needs no extra click.
- **Error.** "Enter the 12-digit account ID, for example 123456789012." It is shown inline, with `aria-invalid` and `aria-describedby`.
- **Saving and masking.** The value is saved through `setup_answer` `values`. It is shown in full only to holders of `administer_installation`, and as `••9012` to everyone else.

**W5, `aws.kind`** (confirm mode).

- With no fact, the question is asked with all three options: standalone, management and member.
- From step 1, a detected value is preselected with the line "Detected in AWS: {value}. Change it if this is wrong."

**W6, `aws.scope`.**

- `organization` is enabled only for a management account or a billing transfer. `account` is always enabled. `billing_group` is enabled only for Billing Conductor or a billing transfer.
- **Disabled options** stay visible: `aria-disabled="true"`, focusable and muted. The reason and the alternative copy appear under the label and are referenced by `aria-describedby`.
- **A single enabled option** is answered implicitly, with no screen. The summary shows "Only option: This account only". "Detected in AWS:" is used only for facts from step 1. For a member account it adds: "A member account's data starts from the date it joined the organization."
- **`billing_group`** carries the text tag "Not verified in AWS documentation" and, on the option itself, "Can't be connected yet; see why". It leads to W12. `partner_bills_us` on W1 carries the same line.

**W7, `aws.basis`.**

- Always implicit "Billed", with no screen.
- The summary shows "Only option: Billed: the prices AWS charges". A "Why only this?" disclosure holds the pro-forma reason and alternative.

**W8, `aws.destination`.** Options: `new_bucket` (recommended) and `existing_bucket`, with the warning that the bucket policy is overwritten. Nothing is preselected.

**W9, `aws.kms`** (shown after `existing_bucket` only). Options: `sse_s3` and `kms_cmk`. `kms_cmk` carries "Not verified" and leads to `aws.billed_kms`.

**W10, recipe.**

1. "Sign in to the AWS account ending ••9012 before you start." For `administer_installation` holders the full ID, in mono, has a Copy button. When the server returns the value masked, only `••9012` is shown, with no Copy button. The display always comes from the server's value; the client never masks or unmasks.
2. **Setup stack (R2c).** There is no template or quick-create URL until step 1. The section reads: "The setup stack is not available yet. We have not created anything in your AWS account." No button is shown.
3. **Data export.** The path label comes from the dated guide file (`csp-guides.json`, "Billing and Cost Management → Data Exports → Create") and is LTR-isolated, followed by the settings [D, references R6]:
   - Export type: Standard data export;
   - FOCUS 1.2 with AWS columns;
   - gzip – text/csv;
   - Create new data export file;
   - do not choose an Athena or Redshift integration;
   - notes, without a Copy button: "The export runs in US East (N. Virginia); your S3 bucket can be in any Region." and "At most 2 FOCUS 1.2 exports." Time granularity is left out until the AWS documentation conflict is resolved.

   Every value has a Copy button, and a suggested export name (`hybrid-billing-focus`) is given with a Copy button. The link is "Open Billing and Cost Management in AWS (opens in a new window)", pointing at the documented `https://console.aws.amazon.com/costmanagement/`. No deep link to Data Exports is documented, so none is used.

   In R2c every recipe section is headed "What you will do in AWS", with the line "We can't read this export yet." This applies to an existing bucket too.
4. **Key policy** (`billed_kms` only). The section shows the alternative copy, because the guide has no console label.

Every guide step has a "Not seeing this?" disclosure, holding the check date ("Labels checked 2026-12-07"), the alternative and the source link. When `ko` or `ar` is null, the English label is shown with "AWS console label in English."

**W11, checking access.**

- **R2c.** W11 counts in N and appears in the step list as future text with its reason. It reads: "Checking access is not available yet. We have not contacted AWS." There is no polling, no "Last checked", no "Check now" and no Continue.
- **Step 1 (specified now).**
  - The step reads "Waiting for you to finish in AWS".
  - It checks every 15 s for 30 min, then every hour, and always shows "Last checked HH:MM" and "Check now".
  - On success, a live region announces it, the title becomes "Access confirmed · Cloud billing data" and Continue appears. Focus and scroll do not move.

**W12, not supported** (`aws.bill_source`, `aws.group_pro_forma`).

- The heading is "This setup can't be connected", followed by the reason and the alternative.
- Actions: "Change answer", which returns to the question that led here, and "Retire this setup".

**W13, conflict** (`aws.kind_conflict`; reachable from step 1 and tested by seeding the store).

- "You chose: …" and "AWS reports: …" are shown side by side.
- Actions: "Use the AWS value" (primary, `use_detected`) and "Go back and choose again" (`go_back`), with the impact line from `invalidated`.

**W14, cannot show** (evaluator errors `no_enabled_option`, `invalid_input`, `unknown_cloud`). "This setup can't be shown." with "Back to connections". It fails closed and never guesses a step.

**Changing an earlier answer.**

- `rules.ts` evaluates the candidate answer locally and shows "Changes 2 later answers: …" before the user continues.
- A change to N in "Step n of N" is announced.

**Resume.**

- The wizard opens at `evaluation.current`, or at the outcome screen.
- If the payer question is answered but there is no account ID, it opens at W4.
- `rules_changed` shows "The setup questions changed; {n} answers need choosing again."

# 3. Hub table

- **Columns:** Name (the row header, a link), Cloud, Scope, State, Next step, Created.
- **States that are real in R2c:**
  - Choosing setup options (open, with a current question);
  - AWS steps listed (a recipe was reached; Next step: "Nothing to do yet: access checks are not available");
  - Not supported;
  - Retired.
- **Possible but not reachable in R2c:** Needs your choice (a conflict).
- **States from step 1 on:** Waiting for access, Access confirmed, Waiting for first export, Importing, Receiving data and Needs attention. They are not shown and are not offered as filters.
- **Before step 1:** Last delivery and the period selector are left out. One notice sits above the table: "Cloud data is not read yet. Setups save your choices only; no cloud is contacted."
- **Next step** names the action only. The person is added when hand-off records exist (D3).
- **Empty state:** "No cloud connections yet.", one sentence of purpose, and "Connect a cloud".
- **Errors:**
  - access denied: the shared denied state;
  - 503: "Setups can't be loaded or saved right now." with "Try again". The last saved answers stay, and a failed save stays visible;
  - `approval_stale`: "This setup changed in another window." with "Load latest";
  - 404: "This setup doesn't exist or isn't in this workspace."
- **Loading:** `aria-busy` with text on the hub, detail and wizard; never an empty table.
- **Paging:** 50 at a time, ordered by ID. The line reads "50 shown; more may exist" with "Show more", or "{n} shown; end of list".

# 4. Interaction details

- **Focus.**
  - A step change moves focus to the step `h2` (`tabindex="-1"`).
  - A validation error moves it to the first invalid field.
  - A save sets `aria-busy` on Continue without moving focus.
- **Radio groups and the step list.**
  - Radio groups use the arrow keys, and disabled radios stay reachable.
  - In the step list, the current step is shown by weight and `aria-current="step"`. Answered steps are links; future steps are text.
- **Live regions.**
  - One polite live region per screen, for "Copied", the step count, "Saved" and failed saves.
  - Errors use `role="alert"`.
- **Copy buttons** (references R3). Success and failure are announced only after the clipboard write resolves, and the live region is cleared after about 2 s. At least 44 px, or 36 px in a row with a fine pointer. The accessible name is "Copy AWS account ID". The full value always sits beside the button.
- **Disabled contrast.** Muted `aria-disabled` labels and their reasons use `--text-muted` (6.3:1) and must meet 4.5:1; rows grow rather than clip in Arabic.
- **Arabic.**
  - "Step n of N" uses Western Arabic numerals, as elsewhere in the console.
  - These are LTR-isolated with `<bdi dir="ltr">`: masked and full account IDs, ARNs, AWS labels and paths, product names and dates.
  - These are mono 14/20: account IDs, the setup ID, export settings and the region.
- **Reused components:** `shared/table/table.css` (`.data-table`, `.table-wrap`, `.row-list`), `StatusWord`, `Denied`/`SignedOut`, the focus token and the `--space-*` scale.
- **Sections.** The connections tab has parallel h2s, "Cloud connections" and the existing manual CSV section, separated by a neutral rule.
- **External links.** They open in a new window with `rel="noopener noreferrer"` and the visible suffix "(opens in a new window)".

# 5. External references

- **Hub states:** Vantage Importing → Stable with "Run Checks"; DoiT "Healthy"; AWS Data Exports Healthy/Unhealthy. All [D], from references.md section 1.
- **Wizard flow:** CloudZero automated setup; Vantage connecting_aws; DoiT link-account; the AWS quick-create URL. All [D].
- **References R1–R6 (2026-12-07), researched before code:**
  - side panel: Cloudscape split view, with Created moved into the panel so the hub keeps 5 key columns;
  - questions: GOV.UK question pages and check answers. "Previous" in the sticky bar is a recorded divergence;
  - copy buttons: Primer and Cloudscape;
  - hand-off: no recipient record;
  - AWS: the account ID location and the export settings.

# 6. Copy and terminology for technical-writing review

- **New copy.**
  - Wizard chrome: "Step n of N", step names, Continue and Previous.
  - W3: the hand-off and the Administrator-role note.
  - W4: the label, help, error and extraction text.
  - The wrong-account warning.
  - Not-supported, conflict, impact and rules-changed text.
  - Hub states, the empty state, the error states and the "not available yet" lines.
  - The member-account start date, the export quota, us-east-1, and the notes on FOCUS 1.2, gzip and "Create new".
- **Glossary terms (KO and AR):**
  - billing transfer, billing group, pro forma, billing view, "Receiving data";
  - "setup" against "connection";
  - "Workspace administration" against the membership role Administrator;
  - whether S01's Korean title changes.
- **Existing copy.** The `setup/copy.ts` copy is an AI draft that still needs native KO and AR review.

# 7. Interaction count (R2c only)

The case: AWS, paid directly, a standalone account, "I'll do them", and a new bucket.

| Step | Interactions |
| --- | --- |
| Connect a cloud | 1 |
| Start | 1 |
| Payer | 2 |
| I'll do them | 1 |
| Account ID (paste and Continue; the field is focused) | 2 |
| Kind | 2 |
| Scope and basis | 0 (implicit) |
| Destination | 2 |
| **Total** | **11, with 1 typed field** |

Variations:

- A management account adds 2, because scope is asked.
- Resale through a billing transfer adds 4.
- Once step 1 detects the kind, the total drops to 9 (redesign 4.2).

# 8. What R2c must not do

- No cloud, STS, S3 or console call, no polling and no template URL.
- No access, detection, "Last checked" or "Receiving data" state shown as real, and no simulated success.
- No preselection unless the answer was given or detected.
- No account ID or label in logs, errors, URLs, `localStorage` or the hand-off link.
- No external ID, because none exists before step 1.
- No coloured borders, no accent strips, and no stretched controls on desktop.

# 9. Residuals

- The hand-off record (who copied the link and when) is deferred (D3).
- Members without the Administrator role cannot open a setup (Q-R4).
- There is no render comparison until the build. The owner performs screen verification.
- LOW: at a content pane of 1200 px or wider, the lower S01 section (manual CSV or retained connections) unmounts while the detail panel is open and remounts when it closes, so it reads again.

# 10. Review class and owned files

- **Review:**
  - ui-designer design review of this document, before code;
  - security and tenant review of the masking, the hand-off link and the D2 read change;
  - technical-writing review of the copy.
- **Owned files:**
  - `apps/console/src/modules/onboarding/` (the S01 connections tab section, new `setup/` screens, routes, `screens.json` entries and copy), retiring `store.ts` and `profiles.ts` AWS fields where the wizard replaces them;
  - in `apps/api/server/setupcmds.go` and `modules/onboarding/setupstore`, the list fields `scope` and `account_last4` and the label digit-run rule only, with admission, masking and label tests;
  - `docs/ui/screen-binding-register.md` (the S01 block);
  - this document.

# 11. Item IDs

The build lists, before code, every item ID in `screens.json` and the screen-binding register under `S01:hub:*` (table, notice, empty, loading, error, denied, paging, panel, screen-review control), `S01:detail:*` (summary, actions, retire confirm, read-only line, recipe) and `S01:wizard:*` (W0 to W14, step list, sticky bar, live region, errors, screen-review control).

# 12. Review record

- **Round 1** (ui-designer, independent, of `ff96933e`): PASS WITH CONDITIONS. Folded:
  - C1, HIGH: breakpoints ignored the rail → layouts switch on pane width (section 1);
  - C2, HIGH: hand-off rights → D4 text, M03 link, read-only recipe for viewers (sections 0, 1, 2);
  - C3: route collision and tab bar → `/connections/cloud/{id}` with a router test (section 1);
  - C4: item IDs → `S01:area:item` and section 11;
  - N1 honesty, N2 "Only option" and W14, N3 two-window recipe, N4 references before code, N5 focus and label, N6 panel focus and retire confirm, N7 sections, N8 Arabic and contrast, N9 reused components.

- **Round 1, security and tenant** (of `1fccf651` against R2b `32f48ed8`): PASS WITH CONDITIONS. Folded: M1 label digit runs (D5), M2 masked list field (D2b), L1 built hand-off link, L2 no Copy for masked IDs, L3 paste stays on the client, L4 no Web Storage, L5 `noreferrer`. The build adds tests that "Last checked" and "Detected in AWS" never render with an empty fact set, and that setup IDs and UUIDs are never sent to each other's reads.

  Not folded from the UI review: sending `setup_start` with the first answer (N5) — W0 stays, because the R2b contract starts a setup separately. Renaming waits for a rename command.

- **Round 1 change review** (ui-designer, independent, of `d277fd0e`): PASS WITH CONDITIONS. Folded in one correction pass:
  - the side panel is its own inline-size container; facts, answers and settings rows stack at 480 px or narrower, and export values wrap instead of truncating;
  - "Step n of N" sits directly above the step `h2` (14/20, muted, weight 400); the `h2` is 20/28 below 880 px and 18/24/600 from 880 px; "All steps" sits below the title;
  - Start, question steps and W4 are forms, so Enter submits; Previous in the sticky bar is 44 px high; busy buttons keep `aria-busy` without `aria-disabled`;
  - the panel close control sits at the inline end; implicit steps in the step list show only the name and "Only option:", and "Why only this?" stays in the detail summary; the empty hub drops the repeated purpose line; Cancel on the retire confirmation returns focus to Retire; a failed save is announced once by its alert; "Try again" resends the same save with the same idempotency key; the option fieldset has `role="radiogroup"`;
  - the hand-off link keeps the page path and `?service=api` (section 2, W3); W10 uses the dated guide label (section 2); the disabled-text token is `--text-muted` (section 4); viewport estimates gain about 64 px (section 1); the D4 note and the W4 and name help texts are corrected; the hub's missing-scope cell reads "Open the setup to see its scope";
  - residual LOW recorded in section 9.
- **Round 1 security change review** (of `bde41298`): PASS WITH CONDITIONS. Folded: C2, a retried start reuses the first attempt's revision and idempotency key; the returned setup ID is checked before it enters the URL; the label rule counts Unicode digits across spaces and hyphens (D5).
- **Round 2 bounded security change review** (of `07485f0d`, the server part: list `scope` and `account_last4`, label digit-run rule): PASS. No blocking findings. Folded: a removed cloud's list row has no scope (test). Residuals:
  - Go (Unicode 15.0) and Node (Unicode 17.0) differ for digits added in Unicode 16 and 17, so the server is the less strict side for those scripts.
  - Replay calls `validLabel`, so any later tightening of the label rule after release needs a migration path.
  - Both read operations share one `x-masking` text.
