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
