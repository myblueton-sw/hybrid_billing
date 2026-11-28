---
title: HYB-411 shared state view verification
status: stable
ticket: HYB-411
updated: 2026-11-28
---

# Built

- `apps/console/src/shared/state-view/`:
  - `vocabulary.ts`: the eleven state kinds, the evidence types and `JobState`;
  - `copy.ts`: the copy, with KO terms from the plan and EN/AR as candidate copy;
  - `StateView.tsx` and `ValueMark.tsx`: the panel and the inline value marker;
  - `preview.ts` and `state-view.css`;
  - two test files.
- First consumer: `planning/CandidateWorkbench.tsx`. Its preview states now render through `StateView`. Revoked and unconnected keep their own honest sections, and revoked offers sign-in again.
- The developer preview selector (`App.tsx`) lists thirteen scenarios with localized labels. The old keys are kept.
- Design: [design.md](design.md). Visual specification with confirmed external references: [visual.md](visual.md).

# Verification

- `tsc` clean. Console tests: 1,528 total, 1,523 pass, 0 fail, 5 skipped. The ten state-view tests cover:
  - eleven distinct titles and guidance texts in three languages;
  - missing evidence named, never filled;
  - a varied-evidence check that every digit run in the output comes from the evidence or the fixed copy. It was proved by planting an invented number, which made the test fail;
  - the stale value kept;
  - no reissue for an unknown outcome;
  - `denied` out of scope showing nothing;
  - unbalanced partial counts reported, not corrected;
  - `JobState` excluding `partial`, checked at compile time;
  - cancel offered only when cancellable;
  - status by default and alert only for the user's own action;
  - six value marks rendering six different texts and markers.
- Rendered on the candidate fallback for every preview kind and revoked, in KO, EN and AR at 1440 and 320: 72 of 72. Each had role `status`, a title, no coloured edge, no invented control, no overflow or clipping, and contrast held.

# Reviews

| Review | Result |
| --- | --- |
| Independent design review | Conditions C1–C6, all taken in [design.md](design.md) |
| ui-designer visual direction | Recorded in [visual.md](visual.md); the external references were checked to exist |
| Independent change review | Conditions; see below |

The change review's conditions:
- **C-a:** the property test could not fail. Rewritten.
- **C-b:** the job-state test was vacuous. Replaced by a compile-time check.
- **C-c:** "new preview kinds reach screens that ignore them". Answered from the code:
  - only the candidate fallback receives the global preview scenario (`App.tsx`, the single `scenario={scenario}`);
  - the screens cited (core-index-close, WorkQueue) use their own local state;
  - screens that ignore the selector already ignored the old options, so nothing widened.

# Open

- Owner choices:
  - the red title on `failure`;
  - showing the basis of a verified zero inline.
- Native review of the EN and AR candidate copy, and a glossary check of "재시도 불안전" and "측정불가".
- `aria-busy` sits on the view's own value line. A caller cannot yet name another region.
- Other screens keep their own state wording. Migrating them is later work, one ticket per group.
