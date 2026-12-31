---
type: Design
title: Connection management and service setup
description: One entry for adding, resuming and monitoring connections in the administrator console.
status: draft
ticket: HYB-574
updated: 2026-12-31
---

# Connection management and service setup

[HYB-574](https://linear.app/myblueton/issue/HYB-574/redesign-connections-and-service-setup-around-one-entry-and-actionable) follows the owner's instruction to implement the [joint findings](../HYB-571/journey-review.md) at 0bebc9e7, lines 15–33. Change pending for S01 and S02. Root owns console app navigation, onboarding setup, demo catalog, focused tests, wiki, glossary and this folder. Claude Fable ui-designer leads composition and independent review. Technical writing reviews wording separately.

## Tasks

- S01:hub:table and S01:hub:delivery. Promote Connections in Costs when both screens are available. Nest setup under one add action. Preserve direct routes, scoped links, support, security, diagnostic and registration views. Align collection history and permitted automatic collection with list navigation. Keep the distinct private account, portfolio, developer and local service flows. See ServiceNavigation.tsx:68–110 and App.tsx:201–218,1178–1185 under apps/console/src/app.
- S01:action:next. Lead with name and provider, state and scope, last collection and action. Route unfinished open choices directly to the existing wizard, which reloads detail and enforces masked access. Never infer edit rights. Unknown or removed rows lead to detail. Preserve holds, refusals, errors, empty states, paging and retry. Move metadata into detail and cadence after the table. See Hub.tsx:88–146 and CloudConnections.tsx:196–220 under apps/console/src/modules/onboarding/setup.
- S01:hub:panel. Move registration, monthly settlement and invoicing to separate focused views on the same navigation row, maintaining mounted draft state on view switches. Preserve automatic invoice and recurring behavior and their original visibility. No API, amount, authorization, storage or tenant changes.
- S02:scope:connection and S02:demo:connect. From add, offer the AWS wizard separately from the clearly labelled synthetic catalog only where available. Preserve manual, exercise, schedule and collected links. S02:demo:capacity and S02:demo:fields. Prioritize provider choice and compact setup, keep distinct expansion, active status and exceptions. Move optional technical facts and utilities below or inside detail. See DemoFocus.tsx:683–802,926–1038.

## Reference and checks

On 2026-12-31 consult [Carbon tabs](https://carbondesignsystem.com/components/tabs/usage/) for peer views and [GOV.UK details](https://design-system.service.gov.uk/components/details/) for optional information. Keep native links for routes, neutral selection, visible focus, full width and explicit primary tasks. Avoid hiding essential actions inside disclosures. Check KO/EN/AR, RTL, 1440 and 390 px, keyboard and mobile targets, draft retention, unavailable data and direct entry. Run console tests, style and contrast guards, build and wiki check. Owner retains browser acceptance.

## Resolution of Fable design findings

Adopt one full-width, horizontally scrollable row of native links, with the current link marked with `aria-current="page"`, underlined in neutral text and scrolled into view in either direction. Use 40 px minimum height and 44 px on small or coarse devices. Order by task: list, received inputs and automatic collection where allowed, then registration, support, security, diagnostics, settlement and invoicing. Explicit registration links open registration alone. Billing panels retain their existing access probes and controls. Show a truthful unavailable state when neither invoice tool is available. Preserve in-page settlement drafts when switching between list and secondary panels. Keep secondary work off the default list. Private administrator screens keep their own destinations.

Use 24/32 title, 16/24 heading, 32 px minimum add action, 44 px on narrow or coarse devices. Four columns at desktop: name and provider (240 px target), status and scope, last delivery when applicable, 128 px action. Stack below 880 px with content-width controls. Keep a single timestamp, holds and refusals visible. Move cadence below with 16 px separation. Two equal setup choices at 1024 px and up, stacked below, 16 px gap, 60ch maximum prose. Primary AWS and neutral demo entry. Catalog uses name/version, status and action. Aim for a 64 px catalog row at 390 with 44 px control and natural expansion for wrapping. Use the shared chevron, 320 px maximum picker, expanded technical facts and optional utilities below, keeping blocked storage recovery visible.

## Change pending following the provider review

The [blocking review](provider-review.md) supersedes the AWS and demo chooser decision. The owner requires commercial use. Root owns app navigation, setup, schedule, directory, localized copy, styles, tests and documentation. Claude Fable leads composition and reviews the changed renders. Independent review covers authorization reuse and terminology. No change to permissions, billing, worker, public contracts or persistence.

- S01:hub:table. Keep the setup records and one add action. Include a separate compact operational list of authorized scheduled accounts with masked scope, state, last receipt, next check and direct management. Never infer equivalence between setup and schedule IDs. Keep primary navigation short and group secondary work. Separate simulated data explicitly.
- S02:scope:connection. Start with a searchable, full-width list of all 21 providers and collection methods. Selecting one opens focused setup with purpose, method, requirements, approval or explicit masked account choices, existing schedule controls and the optional AWS export wizard. Hide practice outside demo. For private accounts retain existing discovery and file workflows. Never ask for secrets. Provide a copyable administrator checklist without claiming server task issuance, grant or delivery. Expiring server tasks require backend work outside this screen revision.
- S02:schedule:control and S02:schedule:receipt. Reuse current role gates and session-bound schedule GET and commands. For ambiguous scopes require selection. Handle unavailable, loading, denied, failed and empty states with recovery. Preserve validated exercise context. Show actual timing. Keep start explicit.
- Adopt search above rows and consistent columns from [Carbon tables](https://carbondesignsystem.com/components/data-table/usage/) and secondary disclosure from [GOV.UK](https://design-system.service.gov.uk/components/details/). Avoid bulk operations on live accounts and avoid hiding essential approval actions. Neutral dividers, visible focus, square geometry, no accent borders. Check localized desktop and narrow views plus synthetic accounts, context, denied and inactive states.

### Resolution for implementation

Fable 5.2 reviewed the two prior renders and specified Connections, Automatic collection, Received inputs and More. Use a native disclosure for the six secondary links. Put scheduled accounts before export setup, with provider and masked account, state, last verified, next check and action (280, 160, 200, 200 and 128 px preferred, fluid on smaller screens). Stack rows on narrow screens. Use neutral 1 px separators and zero radius on changed controls and surfaces. Group the searchable provider list by four collection methods, cap search at 480 px, use 40 px desktop controls and 44 px narrow controls. Use a focused form and 360 px checklist from 1024 px. Account links explicitly choose a single ID before any command. Independent design review requires sample-admin or native admin for the new overview, owner endpoint only in private sessions, no stale or unapproved rows, no secrets in links and server revalidation on commands.
