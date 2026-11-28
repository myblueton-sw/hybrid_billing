---
title: HYB-413 shared page header design
status: stable
ticket: HYB-413
updated: 2026-11-28
---

# Revision 2: what this step delivers (2026-11-29)

The independent design review set ten conditions. Root then decided the following.

**Back-restore moved to HYB-414.** The list place was split out with conditions 1, 3–6 and 10 recorded on that ticket:
- re-resolving the restored address;
- storing only an allowlist of keys;
- keying storage by user and workspace, and clearing it;
- the list of scope-change events;
- restoring only once the list is ready;
- browser Back.

Everything below about the list place is superseded by HYB-414.

**No object crumb in this step.** The live screens ignore the object in the route, so an object crumb would name a page that is not shown. It also must not differ between missing and unpermitted objects (condition 2).

**Breadcrumb and title.** The breadcrumb is section › screen title. The current crumb and the h1 use the same computed title; the change review's C1 found that S04, B10 and B11 differed.

**Conditions taken in this step:** 2, 7 (CSS-only separators, mirrored for right-to-left, `bdi` for identifiers), 8 (planning-qa updated) and 9 (App.tsx stays under 1,500 lines).

**ObjectGone.** It is used by the candidate fallback, with one message, no reason given, no echo of the object ID and one link back.

**Visual direction.** It comes from the ui-designer. External references, checked to exist:
- GOV.UK Design System, [Breadcrumbs](https://design-system.service.gov.uk/components/breadcrumbs/);
- Cloudscape, [Breadcrumb group](https://cloudscape.design/components/breadcrumb-group/);
- Atlassian, [Page header](https://atlassian.design/components/page-header).

# Goal

One shared page header for every screen. The source is the Page header contract in `docs/features/HB-72/screen-structure.md`.

The contract requires:
- a breadcrumb path: list → object → sub-view;
- a title;
- an object status tag;
- primary actions at the inline end;
- going back restores the allowed filters, snapshot and scroll;
- when an object was deleted, unpublished or became unpermitted, its content is not shown, and only a route back to the permitted list is offered.

Today the planning App shows the section name and an h1, with no breadcrumb path (`app/App.tsx` around line 823). The candidate fallback's "Object unavailable" offers no route back (`planning/CandidateWorkbench.tsx` around line 205).

# Shape

`apps/console/src/shared/page-header/`:
- `PageHeader.tsx`, `ObjectGone.tsx` and `list-place.ts`;
- `page-header.css`, imported by consumers;
- tests.

## PageHeader

The component takes:
- `crumbs`: a list of `{ label, href? }`;
- `title`;
- `status?`: `{ label, cue }`;
- `actions?`: nodes;
- `tags?`: secondary tags, such as the developer "Review candidate".

It renders, in order:
1. A breadcrumb `nav`:
   - labelled "Breadcrumb", localized;
   - an ordered list of links;
   - the last item is plain text with `aria-current="page"`;
   - separators are CSS, never text;
   - a crumb without an `href` is plain text.
2. A title row:
   - an `h1`;
   - the status tag, when given, as a word with a non-colour cue (the HYB-411 tag metrics);
   - the actions at the inline end. They wrap below the title at narrow widths and never shrink the title.

Screen identifiers in developer mode stay as they are today: a `bdi` crumb text, never a link.

## ObjectGone

It shows one message for every reason: "This item can't be shown here. Return to the list in the current scope." It does not say whether the item was deleted, unpublished or is not permitted, so it never reveals that an unpermitted object exists.

- It shows no object content and no counts.
- The only control is a link back to the permitted list. The caller passes the href.

## List place (back restore)

- **Remember.** Before moving from a list to an object, the list's full address is remembered per screen in `sessionStorage`, together with its scroll position. The address already carries the filters and snapshot cursor; the address-bound paging is in the hash.
- **Restore.** The breadcrumb's list crumb links to that remembered address. On arriving through it, the scroll position is restored once, then cleared.
- **What is stored.** Only the address and a scroll number. Never form input, never object content.
- **When the scope changes**, the remembered address is dropped, because the filters may no longer be allowed.

# First consumers

1. **The planning App header.**
   - Section › screen title, and then on an object route, › object ID › sub-view tab.
   - The screen crumb links to the remembered list address.
   - The title is unchanged; so is the developer "Review candidate" tag.
2. **The candidate fallback's object-unavailable branch.** It becomes `ObjectGone`, linking to the screen's list address.

Live screens keep their bodies. Their actions and status tags move into the header in later per-screen work.

# Verification plan

**Unit tests:**
- The crumb rendering: the current item is not a link, it carries `aria-current`, the list has its label.
- `ObjectGone` names no reason and has a single link.
- The list place: remembering, restoring and clearing; it is dropped on scope change; only the address and scroll are stored.

**Rendered checks,** in KO, EN and AR at 1440 and 320:
- the breadcrumb path on a list route and on an object route;
- no overflow;
- an RTL mirror;
- keyboard order: crumbs, then title, then actions;
- the candidate fallback for a missing object shows only the message and the link back;
- back through the crumb restores the scroll position.

**Regression:** the existing `views-qa`, `remaining-qa` and `entry-qa` pass.

**Reviews:**
- ui-designer visual direction with external references (service-screen rule);
- an independent design review before implementation;
- a change review after.
