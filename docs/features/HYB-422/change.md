---
title: HYB-422 O02 further member pages stop when the plan changed
status: stable
ticket: HYB-422
updated: 2026-11-29
---

# Decision

Further changed-member pages do not each show their own read time. Their rows come from the plan's sealed change set (`relplanmembers.go`, `ChangedMembers`). The server returns them only while the plan is sealed or activated, so they do not drift between pages.

One case still needs handling. If the plan is discarded after its detail was shown, a further page silently returns no members.

The global `revision` cannot detect this, because it changes on any write.

# Change

**Server** (`relplanmembers.go`). The member page gains `state`: the plan's state, the same value as the plans row `state`. The field is additive. Under the owner's rule of 2026-11-24, it proceeds with independent review.

**Console** (`admin.ts`, `changes/Live.tsx`).
- The parser keeps `state`.
- A new pure function, `appendFurther`, decides each page:
  - **appends it** when the state is unchanged, when it is absent, or when the plan moved between sealed and activated, which both still serve the same rows;
  - **otherwise** leaves the rows as they are and marks the kind as changed.
- For a changed kind, the footer replaces the more button with a note. It says the plan changed after it was shown, the members shown are from the earlier read, and a reload shows the current state. The note is in EN, KO and AR.
- The marker resets with the plan or page revision.

# Verification

- **Go.** Plan tests pass. They now check two cases:
  - the member page `state` equals the plans row state;
  - a discarded plan's page states `discarded` and lists no members.
- **Console.**
  - `tsc` clean.
  - 1,560 tests, 1,555 pass, 0 fail.
  - New tests cover the parser and `appendFurther`: same state, changed state, sealed to activated, and absent state.
- **Rendered.** `organization-changes-qa`: 313 passed, 0 failed. The sample data has too few members to need a further page, so the note was not rendered in the browser.
- **Independent review: pass.**
  - Taken: findings 2 (sealed and activated are compatible) and 4 (the server test for the discarded case).
  - Not taken: finding 7. Marking every kind at once is optional.
  - The KO and AR wording still needs terminology review.
