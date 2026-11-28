---
title: HYB-70 and HYB-71 entry field errors linked to their inputs
status: stable
ticket: HYB-70
updated: 2026-11-28
---

# Problem

HB-67 recorded a review item for sign-in (HYB-70) and invitation (HYB-71): "Field errors are not linked to inputs". Measured on the shared access entry (L01–L03) in all views:
- The check marked failing fields with `aria-invalid`, but gave them no `aria-describedby`.
- The note said "Check the highlighted fields", which relies on the highlight alone.

# Change

- **Field descriptions** (`screen-ui/primitives.tsx`). Each failing field is now described by the note (`security-invalid-note`) and by its own item in the summary list (`security-error-<field>`). The item gives the field's label.
- **Existing descriptions.** Any description the field already had is kept: it is recorded once in `data-described`.
- **Clearing.** The link is removed when the user types, and when the form is cleared.
- **Rule.** `describedIds` holds the rule and has a unit test.
- **Wording.** The note now reads "Check the fields listed below…" in English, Korean and Arabic.

# Verification

- `tsc` clean. Console tests: 1,518 total, 1,513 pass, 0 fail, 5 skipped.
- Rendered on sign-in (method and multi-factor views), invitation and recovery, in English, Korean and Arabic at 1440, with empty and malformed values:
  - 36 invalid fields, every one described by the note and its labelled item.
  - The links are removed after typing.

# Remaining for the owner's screen review

- HYB-70: the field column (now 440 px, HYB-69), the placement of "Recover access" and the hierarchy of the preview links.
- HYB-71: review against the L02 baseline.
