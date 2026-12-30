---
type: Reference
title: Git scope and publication
description: Evidence-backed staging and integration rules for the Hybrid Billing repository.
status: draft
ticket: HYB-555
updated: 2026-12-30
---

# Git scope and publication

This [HYB-555](https://linear.app/myblueton/issue/HYB-555) English baseline restates [AGENTS.md](../AGENTS.md) and the [ticket workflow](../.agents/rules/workflow.md) at bf56aab7. The original local-only policy was unavailable. These sources govern any detail omitted here.

1. Verify the Linear project, accountable owner and machine claim. Start one ticket branch from current origin/main. Preserve other work and isolate concurrent writers.
2. Select explicit ticket paths in the [artifact layout](artifact-layout.md). Include affected wiki pages and evidence. Inspect the staged paths and actual staged diff for secrets, customer data, generated assets, rights and unrelated changes. Exclude unrelated work, credentials and customer data. Publication rights cannot be inferred from local availability.
3. Record English changes with ticket and machine trailers. Run relevant checks, including the committed wiki check for product changes. Publish through a reviewed PR. Do not push directly to main.
4. Require owner authorization and passing required checks before merge. Verify the remote result and wiki contents before closing the ticket and releasing the machine. Record open work on handoff.

This reconstruction grants no access, deployment, payment, external messaging or merge authority.
