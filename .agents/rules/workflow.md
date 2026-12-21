# Mandatory ticket-to-merge workflow

This rule implements the owner's requirement to use the ticket, execution and Git integration sequence observed in HawkEye and TokenMeter. It applies to every project work item: planning, content review, documentation, design, contracts, configuration, code, tests and infrastructure. It does not select another project's product stack or model provider.

## Required sequence

1. **Ticket first.** Create or reuse a semantically matching Linear ticket in the workspace/team/project verified against `.linear.json` before substantive project work or repository edits. Minimal discovery needed to locate a matching ticket or diagnose tracking is permitted. Do not invent issue IDs or work silently without tracking.
2. **Classify and assign.** Root owns PM/planner responsibilities. Record goal, scope, acceptance criteria, dependencies, real accountable assignee, supporting role, domain and work type. Use the actual board's labels/states; record unavailable metadata explicitly rather than pretending it exists. Models inherit the execution environment.
3. **Claim the machine.** Apply the machine label registered in `.linear.json` for the current device (`machine:mac_mini` on the Mac mini, `machine:macbook_pro` on the MacBook Pro); an unregistered device is registered with the owner before it claims work. One active machine owns each ticket. Check current ownership before claiming; release it when work stops or hands off. Record the machine and handoff boundary in the ticket, commit trailer and merge/handoff evidence.
4. **Create the ticket branch.** Use `<type>/HYB-<number>-<short-description>` from current `origin/main`. One ticket per branch. Inspect Git status, preserve user changes, and use isolated worktrees for concurrent writers. Never silently move unrelated uncommitted work. If main does not yet exist, track the bootstrap explicitly before continuing; do not claim a fresh-main branch was created.
5. **Plan and review.** Define behavior, boundaries, failure cases, owned files and validation before changes. Obtain relevant independent design review for billing, tenant/permission and public-contract decisions. PM, planner, review and QA responsibilities are required; small tasks can share a root owner and do not require artificial role-count delegation. Important independent reviews must have a separate reviewer.
6. **Execute the scoped work.** Apply only the ticket's authorized changes. The owner declared planning complete on 2026-10-22 (`docs/planning/planning-completion.md`); product work is authorized only through its own ticket, and no ticket grants deployment, payment, message, merge, real-account or customer-data permission without explicit owner authorization. Git-bound artifacts, ticket descriptions, prompts, commit messages and PRs are English; user questions are answered in Korean.
7. **Verify and re-review.** Run checks appropriate to the changed artifact. Feature behavior needs meaningful test cases; document changes need source/contract/trace checks. Fix blocking findings and have important fixes independently re-reviewed. Repeat scoped review until no new blocking issue is found. Record PASS / FAIL / UNVERIFIED and actual evidence; never claim unrun tests or unavailable reviewers.
8. **Create the PR.** Inspect the actual staged diff for unrelated files, secrets and generated artifacts. Use commits such as `docs(HYB-<number>): <subject>` with `Refs: HYB-<number>` and `Machine: <machine>`. PR title: `[HYB-<number>] <description>`. Include ticket link, behavior/scope, review/validation evidence, risks, dependencies and machine. Do not push directly to main.
9. **Merge through the authorized owner.** Required checks and reviews must pass. Delegated agents cannot self-merge. Root/PM can merge only with existing user authorization for that action; the rule itself grants no merge, deployment, payment or external-message permission. Preserve any approval already given and do not introduce duplicate approval requests.
10. **Read back and complete.** Confirm the remote merge and final main contents. For a history-preserving merge, `git log --oneline <ticket-branch> --not origin/main` must be empty. For a squash merge, use the recorded merge commit and content/patch comparison; do not claim an empty ancestry check. Verify no foreign work landed and record exactly which checks ran. Only then mark the Git work Done and release the machine claim. If blocked, leave it open with evidence and next action. Read-only review work must also leave a ticket-linked Git report and follow the reviewed PR/merge sequence; do not invent an execution or merge that did not occur.

## Mandatory wiki update

After implementation and before requesting review, update the affected [wiki](../../docs/wiki/) pages in the same PR for every product addition, improvement, fix or removal. This applies to UI, backend, contracts, configuration, integrations, migrations and operations. Refresh the pages if the implementation changes during review.

- Update [menus](../../docs/wiki/menus.md) for labels, routes, actions, availability and audience changes. Update [modules](../../docs/wiki/modules.md) for changed responsibilities and [the overview](../../docs/wiki/README.md) for technical flows, setup and documentation links. Cover the resulting behavior, limitations and affected source. Remove obsolete guidance.
- Run `python3 scripts/check_wiki.py origin/main` on the committed branch. Include the changed wiki links and check result in the PR. The Wiki update job checks the proposed merge into main. Documentation, tests and contributor tooling alone do not require wiki edits.
- Review the changed sections against the final implementation. Metadata, formatting, unrelated edits or a promise to document later do not count. The automated path check cannot determine relevance. A product change outside its detected paths still requires the update.
- Block merge and completion on missing, inaccurate or unverified updates. Confirm the wiki landed during merge read-back.

## Initial repository bootstrap exception

The owner explicitly authorized HB-5 to create the first remote commit with the English project README. Because both local and remote main have no history, this one seed commit may initialize main directly. Stage README.md only, inspect its full staged diff, obtain independent document review, commit with HB-5 and machine trailers, push without force, then verify the remote commit and README content. No planning source, settings, credentials or unrelated files belong in this seed commit. Every subsequent repository change uses a ticket branch and reviewed PR. This exception does not close HB-5 before its remaining workflow and connection work is completed.

## Tracking, state and failure rules

- Use the actual board's nearest equivalent of Backlog/Ready → Planning → Review → Executing → Review/QA → Done. Never fabricate a state transition.
- Issue names such as HB-01 in planning JSON are requirement IDs, not proof that Linear tickets with those identifiers exist. Use returned Linear issue IDs and URLs for tracking.
- A credential/workspace mismatch blocks that API connection; a separately authenticated and verified UI may provide ticket tracking in the correct workspace. An unavailable ticket system or unresolved machine ownership blocks dependent project execution. Diagnose and prepare reviewable local drafts, then request the missing connection/context. Do not substitute another workspace or offline placeholder ticket.
- A local draft is not a repository change, ticket, review pass, PR, merge or completed project deliverable. Pending stages remain pending.
- CI required checks must report on every applicable PR; relevance filtering belongs inside the check. This rule does not claim that remote branch protection or CI automation has already been installed.
- Features/API/operations changes must reconcile the actual affected documents in the same ticket. Secrets and customer data never belong in prompts, tickets, files or logs.
- Final reports distinguish changed artifacts, completed validation and remaining limitations. JEV is advisory and cannot approve any step.

## Provenance

Sequence inspected in HawkEye `AGENTS.md` and `.claude/rules/workflow.md`, and TokenMeter `AGENTS.md`, `.claude/rules/linear-workflow.md` and `.claude/rules/git-workflow.md`. Adopt the shared ticket, machine, branch, review, PR and merge-read-back discipline; use Hybrid Billing's actual board, permissions, planning gate and inherited model environment.

## Final document cleanup

The owner requires superseded document and design copies to be removed after the replacement is fixed as final. Under [HB-50](https://linear.app/hybrid-billing/issue/HB-50/document-final-document-cleanup-and-no-comment-rules), finalization includes:

1. Identify the exact accepted replacement and the old files/requirements it replaces; a newer filename or a draft does not establish replacement. Preserve distinct modules and any requirements not yet carried forward.
2. Update current links, indexes, manifests and build/export inputs to the accepted version. Historical references that must identify the old evidence use an immutable Git revision/path.
3. Remove the superseded maintained documents and their obsolete generated copies from the current tree. Do not create archive/old/version-copy folders to evade removal. Record deletions in the ticket and PR; Git history supplies prior tracked versions without rewriting history.
4. Verify remaining local links and current generation inputs; confirm that no unreplaced requirements or unrelated user work were removed. Identify any untracked old artifact before deletion rather than pretending Git can recover it.

Original planning evidence, licensing notices, distinct decision/review/validation records and required third-party material are not automatically obsolete because they are older. They are retained for their independent purpose, not as duplicate versions of the final deliverable. Frozen baselines remain unchanged while active; once actually superseded for an accepted scope, this cleanup rule replaces indefinite retention in the current tree. Partial module acceptance does not delete an unreplaced complete edition.
