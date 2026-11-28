---
title: HYB-413 shared page header verification
status: stable
ticket: HYB-413
updated: 2026-11-29
---

# Built

`apps/console/src/shared/page-header/` contains:
- `PageHeader`: a labelled breadcrumb list with the current item as plain text marked `aria-current`, separators drawn in CSS and mirrored for right-to-left, an h1, a status tag and secondary tags with non-colour cues, and actions at the inline end;
- `ObjectGone`: one message, no reason, no object data and a single link back;
- the stylesheet and a test.

Consumers:
- The planning App's screen header now uses PageHeader. The current crumb and the h1 share one computed title.
- The candidate fallback uses ObjectGone.

`tools/planning-qa.mjs` now expects the new message and checks that the requested ID is not shown.

# Verification

- `tsc` clean. Console tests: 1,541 total, 1,536 pass, 0 fail, 5 skipped.
- Header check: `/invoices`, `/billing-runs`, `/connections/OTHER-ID`, `/access` and `/home`, in KO, EN and AR, at 1440 and 320. 30 of 30 passed. It confirmed:
  - a labelled nav with a current item;
  - one h1;
  - the separator rotation per direction;
  - no overflow, cut-off or contrast loss;
  - ObjectGone shown without echoing the ID.
- The current crumb equals the h1 on 8 screens × 3 languages: 24 of 24. This covers S04, B10 and B11, which differed before C1.
- `views-qa` on the live service screens, in EN 1440, AR 320 and KO 1440: 1,490 passed, 0 failed.
- On the built preview: `entry-qa` 64 of 64; `remaining-qa` 876 of 876.
- `planning-qa`, `overview-qa`, `receipt-reader-qa` and `infrastructure-cost-qa` fail identically on a build of main. They need services or other setup that this environment lacks, so the failures pre-exist this change.

# Reviews

| Review | Outcome |
| --- | --- |
| Independent design review | Conditions 1–10. Conditions 2, 7, 8 and 9 are taken here; the rest moved to HYB-414. |
| ui-designer visual direction | References checked to exist |
| Independent change review | C1 (crumb and h1 differed on S04, B10 and B11) and C2 (design revision 2); both taken |

# Open

- **Vertical spacing.** It may differ slightly from before, because existing crumb and h1 margins still apply by load order. This is for the owner's screen check.
- **Developer-mode ID.** It sits inside the breadcrumb nav.
- **Object crumbs and header actions** arrive with per-screen object views.
- **Back-restore** is HYB-414.
