---
type: ImplementationPlan
title: Require a wiki update before feature completion
description: Check the PR diff for wiki changes and review the content against completed work.
status: draft
ticket: HYB-541
updated: 2026-12-22
---

# Wiki completion check

The [owner request](https://linear.app/myblueton/issue/HYB-541) extends the documentation obligation in [workflow.md](../../../.agents/rules/workflow.md) under Tracking, state and failure rules at 49a7a000. Root owns the shared instructions, contributor guide, Python check, scoped fixtures and PR workflow. A separate reviewer checks the change.

After implementation, require an affected wiki page to change in the same PR. Compare the proposed merge against its first parent in CI and the branch against its merge base locally. Include removed product files. Ignore tests, documentation and process tooling. Reject missing wiki edits and metadata-only edits. Fail on unreadable Git revisions. Reviewers verify meaning and accuracy because a diff cannot. Check both acceptance and refusal with temporary Git repositories and validate the workflow syntax. No application, data, public contract or repository permission changes.
