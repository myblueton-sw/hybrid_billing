---
title: HYB-431 planning-qa runs again; browser-qa is retired
status: stable
ticket: HYB-431
updated: 2026-11-29
---

# Problem

`tools/planning-qa.mjs` and `tools/browser-qa.mjs` timed out at their first step, on main as well as on branches.

The cause: since HB-76 (28cfa3e7), the design directory and the audience preview render only in review mode (`review=1`), through `designTools` in `App.tsx`. Neither tool passed that parameter.

Once `review=1` was added, `planning-qa` reached later checks. Several of those targeted the candidate preview of screens that have since become live:
- B04 rates;
- I01 invoices;
- B09 approvals;
- O01 organizations;
- M03 access.

# Change

## `planning-qa`

**Review mode.** Every navigation now carries `review=1`.

**Audience reset.** When the audience control is missing, `setAudience` reloads the document into the design directory. The control disappears after a pre-login audience, because the audience is held in React state.

**Checks moved to screens that still render a candidate.** Both screens were found by visiting every screen in review mode.
- The unsaved-input guard now uses S02 Onboarding. It is the only screen that still shows "Review draft".
- These checks now use S06 Reconciliation:
  - the object-unavailable view, including that it does not repeat the requested ID;
  - closing a detail on a scope change;
  - the collapsed mobile scope and the header.
- The S01, S05 and S06 object views were checked as well, and none of them leaks the ID.

**B04 review items.** The expected items for the B04 review dialog now use B04's current item IDs (`B04:scope:source-row`, `B04:data:source-row-identity`). The old `B04:field:search` and `B04:data:rate` no longer exist.

**Removed blocks.** Two candidate-only blocks were removed, because those screens no longer render a candidate:
- the B09 inbox sample (`DEMO-B09-2`), whose live screen is covered by `approval-inbox-qa`;
- the O01 tree keyboard check, whose live screen is covered by `organizations-qa`.

**Re-click dialog.** A second click on "Review draft" no longer prompts, so its dialog handler is now optional. The kept input value is still asserted.

## `browser-qa`

`browser-qa` is retired. It asserted HB-67 structures (`#contents` and the `.tnb` top tabs) that HB-76 removed, and HYB-79 had already noted that it addressed unmounted screens.
- The `qa` script is removed from `apps/console/package.json`.
- The README now points to `qa:planning` and says how to run it.

Git history keeps the old tool.

# Verification

- `planning-qa`, full run against the vite dev server without a service: pass, with 294 screen renders and 166 tab switches.
- Quick run: pass.
- Not independently reviewed. This is a test-tool and README change, with no product code touched.
