---
type: ImplementationPlan
title: Rebuild local agent rules, role skills and Linear helper
description: Records why the companion rules, role skills and Linear helper were rebuilt on the MacBook Pro workspace, the owner decisions of 2026-12-02, the sources used, the independent review and its corrections, and the remaining limitations.
status: draft
ticket: HYB-465
updated: 2026-12-02
---

# Rebuild local agent rules, role skills and Linear helper

## 1. Facts

- The build-out through PR 701 ran on another device (`/Users/home`, `machine:mac_mini`). Its companion rules, role skills, `.linear.json` and `scripts/linear_workspace.py` were local-only and never committed.
- On this MacBook Pro (user `sw`), `.agents/rules/` held only six tracked rules, and AGENTS.md startup reading named ten more that did not exist.
- The Linear key first supplied reached the `hybrid-billing` workspace (team HB, last issue HB-289), which refused new issues at the free active-issue limit. The second key reached team HYB in the `myblueton` workspace, where HYB-193 and HYB-453 exist.

## 2. Owner decisions (2026-12-02)

| Decision | Scope |
| --- | --- |
| Tracking uses team HYB in the `myblueton` Linear workspace | All Hybrid Billing tickets; HB-* identifiers in older documents stay as references |
| This device registers as `machine:macbook_pro` | Team HYB label created 2026-12-02; `machine:mac_mini` stays the other device |
| Role skills are sourced through the skills.sh search and adapted to this repository | The nine mappings in section 3; pm and order-brief written locally |

## 3. Changes

- **Rules.** `decision-evidence`, `memory`, `task-assignment`, `design-first`, `quality`, `no-comments`, `code-structure`, `tenant-security`, `knowledge-format` and `usability` under `.agents/rules/`, reconstructed from AGENTS.md and how existing documents cite them. Line-cited content (`usability.md:3`, `:5`; `knowledge-format.md` line 8; `tenant-security.md:3`) is kept on those lines. Each file's Provenance section names its sources and flags inferred content.
- **Skills.** `.agents/skills/<role>/` with an adapted `SKILL.md`, verbatim upstream copies in `upstream/` (the upstream `SKILL.md` stored as `SKILL.upstream.md`) and `NOTICE.md`; `.claude/skills/<role>` symlinks.

| Role | Upstream | Commit |
| --- | --- | --- |
| systematic-debugging | obra/superpowers | `22f0b463` |
| property-based-testing | trailofbits/skills (CC BY-SA 4.0) | `149d7b21` |
| review | mattpocock/skills code-review | `fe3b143d` |
| architect | mattpocock/skills improve-codebase-architecture | `fe3b143d` |
| planner | addyosmani/agent-skills planning-and-task-breakdown | `e997ac5b` |
| qa | softaworks/agent-toolkit qa-test-planner | `3027f20f` |
| dba | wshobson/agents postgresql-table-design | `c96b5f65` |
| tech-writer | github/awesome-copilot documentation-writer | `248b8a4c` |
| ui-ux | vercel-labs/agent-skills web-design-guidelines | `5a37a632` |

- **Linear.** `.linear.json` binds workspace, team, project, key file path and machine labels. `scripts/linear_workspace.py` verifies the binding before every command, refuses issues outside the team and project, refuses a key file inside the repository, refuses to claim a ticket held by another machine, and adds or removes only the machine label.
- **Policy text.** AGENTS.md machine and missing-input paragraphs, `workflow.md` machine registration and the HYB ticket prefix, THIRD_PARTY_NOTICES.md and LICENSING.md skill rows.

## 4. Review

An independent read-only review returned CHANGES REQUIRED with one blocking finding.

| Finding | Resolution |
| --- | --- |
| B: ui-ux pointed at a removed `upstream/references/command.md` | Reads the pinned raw URL and checks its SHA-256 before use (bounded re-review found the first fix used the HTML page URL; corrected) |
| `--release-other` could displace another machine silently | Removed |
| Issues were not checked against the project | Issue reads and writes and `list` are bound to the project |
| Whole label set replaced on claim and release | Uses `addedLabelIds` and `removedLabelIds` (confirmed by schema introspection) |
| Raw tracebacks on unexpected input | Caught with a fixed message; unknown issues are reported |
| Key file could point into the repository | Refused |
| pm skill commands lacked required arguments | Corrected |
| knowledge-format stated an unenforced required field set | Stated as the convention for new documents and flagged as inferred |
| tech-writer type examples differed from knowledge-format | Aligned |
| Owner decisions not recorded in Git | This document |
| AGENTS.md said companion inputs may be absent | Narrowed to the inputs still missing |

## 5. Verification

Run on 2026-12-02 on `machine:macbook_pro`, branch `chore/HYB-465-agent-baseline` from `origin/main` 43a78b8c, uncommitted working tree.

- `python3 -I scripts/linear_workspace.py verify`, `show`, `list`: PASS against team HYB. Unknown issue, foreign machine claim and an in-repository key path are refused.
- The raw pinned `command.md` hashes to `d246b026f4f29b5823a9cc857f9edf3d2507002e055e32040cadeaf3b38e0234`, matching the value in the ui-ux skill.
- Secret scan of the tree for `lin_api_`: no match.
- No maintained file exceeds 1,500 lines.
- `python3 -m unittest discover -s tests/docs_format`: FAIL, pre-existing on `origin/main` 43a78b8c (seven HYB-341 documents use `active` or `implemented` status). Not changed here.

## 6. Limitations

- The original rule texts are lost; reconstructed rules state only grounded content plus flagged inferences.
- ui-ux vendors no upstream text because the pinned wrapper publishes no copyright or permission notice.
- `.agents/skills/dba/NOTICE.md` keeps the trailing space of the upstream MIT text.
- `.claude/skills/*` are symlinks; a clone with `core.symlinks=false` gets text files instead.
- `docs/artifact-layout.md`, `docs/git-policy.md`, `docs/environment-provenance.json` and `scripts/jev_hook.py` remain absent.
- Claiming checks labels and then adds one in a separate call; Linear has no compare-and-set, so two machines claiming at the same moment could both succeed.
- `scripts/linear_workspace.py` has no automated tests; it was exercised against the live team with read commands and refusals only.
