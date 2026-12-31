---
type: Report
title: Finding and resuming a service connection
description: The Korean demo separates setup and monitoring in ways that obscure the next action.
status: draft
ticket: HYB-571
updated: 2026-12-30
---

# Finding and resuming a service connection

[HYB-571](https://linear.app/myblueton/issue/HYB-571/review-all-local-administrator-menu-destinations-and-improve) · fix/HYB-571-menu-layout at ba0b8632 against origin/main dcf39ec7 · mac_mini · 2026-12-30

FAIL for the owner’s follow-up on complexity and visual hierarchy. Root compared the supplied Korean Connections image with the earlier Korean administrator Service setup capture at 1440 px and traced the source. The [earlier verification](verification.md) covered disclosure behavior. This review adds task discovery across S01 and S02. Capture revisions are unverified. Paths below start at apps/console/src.

## Task findings

1. Blocking. A user looking for AWS encounters two different starts. S02 is prominent in Costs and offers a synthetic catalog including AWS. S01 sits inside additional tools and offers the AWS wizard. The S01 demo shortcut leads back to onboarding. The user has to understand both routes before choosing. See app/service-ia.ts:95–96, app/App.tsx:1173–1177, app/DemoFocus.tsx:698–720 and modules/onboarding/setup/Hub.tsx:31–44.
2. Blocking. The unfinished row tells the user to continue setup in a plain table cell. The name opens a detail panel where the actual action depends on editability. See modules/onboarding/setup/Hub.tsx:96,139 and Detail.tsx:41,93–100. Provide an explicit row action. When editability is unknown, offer inspection and resolve access in detail. Preserve masked, closed and removed-provider restrictions.

## Visual standard

FAIL for grouping against the Content section of the [design system](../../design-system.md). The owner image shows demo navigation above the list heading, collection timing before the rows, then settlement, registration and invoice automation in one continuous surface. Collapsing these sections reduced height while retaining the competing tasks. See modules/onboarding/setup/CloudConnections.tsx:301,364–402 and Hub.tsx:45–51,108–141.

## Independent review and recommendation

The initial CLI request failed for insufficient API credit. Claude CLI ui-designer on the existing subscription returned FAIL with claude-fable-5-2. It inspected the owner image, earlier S02 captures at 1440 and 390 px and relevant source. It independently identified the missing resume control, competing starts and repeated setup controls. The 390 px capture is 4,926 image pixels tall. The displayed 21 available services describe this fixture only. Fable could not retrieve the ticket design. Root checked the [design](design.md) separately.

Use one visible Connections entry with the existing IDs and deep links. Lead with the list and one add action. Keep S02 as the focused setup destination, with a clearly marked demo area separate from the AWS wizard. Keep collection history and scheduling adjacent as navigation. Preserve existing support, security and diagnostics access. Move settlement and invoicing out of the list body while preserving access, draft state and direct links. Show name, status, last collection and the relevant action first. Retain holds and failures inline. Move secondary timestamps, versions and counts into detail.

Fable proposed making the service name the setup action. It already expands information (app/DemoFocus.tsx:939–947,1008–1028). Preserve that distinction with a separate disclosure and a compact, clearly named setup control. On mobile, prioritize name and status over repeated empty fields.

## Verification boundary

Root checked the three-dot diff, traced the paths above and verified the pinned UI checklist digest. No product edits. New browser checks, live accounts, permissions enforcement, keyboard use, other locales and owner acceptance remain UNVERIFIED. The owner image is cropped and cannot establish horizontal overflow. The absent environment provenance file was unnecessary for this source and image review.

For a future revision, verify that a user can choose the intended setup path, resume an eligible draft from its row, inspect the latest collection and return without losing context. Check read-only access, mixed states, demo separation, deep links and keyboard focus in Korean, English and Arabic at desktop and mobile widths.
