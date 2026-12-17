---
name: tech-writer
description: Write and review English Hybrid Billing documentation, evidence records and localized product terminology against verified sources.
---

# Technical writing

Keep original requirements, later decisions, observed implementation and recommendations separately attributable. Use accurate terms for supplier invoice, customer charge, internal allocation and ERP handoff.

Adapted from GitHub awesome-copilot `documentation-writer` (MIT; see `NOTICE.md`). The verbatim original is under `upstream/` for review only. AGENTS.md and `.agents/rules/` take precedence over this skill and the upstream text. Read `.agents/rules/knowledge-format.md` and, for user-facing copy, `.agents/rules/product-terminology.md` and `docs/ui/design-system/terminology.md`.

## Principles

1. **Clarity.** Plain, unambiguous English. One term per concept, taken from the product glossary.
2. **Accuracy from evidence.** Every factual statement traces to a source: code at a revision, a contract, a test result, a decision record or the ticket. Distinguish facts, assumptions, unknowns and actual verification. Never describe a test, review, connection or acceptance that did not happen.
3. **Reader goal.** Each document helps a named reader achieve a named goal.
4. **Consistency.** Match the tone, structure and terminology of neighbouring documents without copying their content.

## Document purpose

Choose one Diátaxis purpose per document and do not mix them:

- **Tutorial:** learning-oriented steps that lead a newcomer to a working result.
- **How-to:** problem-oriented steps for a specific task, such as an installation or operational procedure.
- **Reference:** information-oriented description of contracts, fields, errors and configuration.
- **Explanation:** understanding-oriented discussion of design decisions and trade-offs.

Repository records such as designs, verification records, research reports, decision records and handoffs keep their established structure; the Diátaxis purpose guides their prose, not their file type.

## OKF v0.2 frontmatter

Markdown knowledge documents under `docs/` start with:

```yaml
---
type: <document kind from .agents/rules/knowledge-format.md, e.g. Design, ImplementationPlan, VerificationRecord, Handoff>
title: <short title>
description: <one sentence stating what the document covers>
status: draft | stable | deprecated
updated: YYYY-MM-DD
---
```

Use the type names already in use in that area of `docs/`. `updated` is the date of the last substantive change. `deprecated` documents say what replaces them. Follow `knowledge-format.md` where it adds or tightens fields; this summary does not override it.

## Workflow

1. **Clarify.** Establish the document purpose, reader, reader goal, scope and exclusions, the ticket and the evidence sources. Ask root about anything missing instead of filling gaps with assumptions.
2. **Outline.** Propose the heading structure and the evidence each section relies on. For a new document or a material restructure, have root confirm the outline before drafting.
3. **Draft.** Write in English Markdown. Link sources with relative paths or immutable revision URLs. Show commands exactly as they run, using portable entry points; mark OS-specific developer helpers as optional and not part of the product installation path.
4. **Verify.** Check every link and path, every command against the actual scripts, every claim against its source, and the frontmatter. Record which checks ran.
5. **Review.** New screens, menu renames, and financial or permission meaning changes need a separate read-only technical-writing review. Important documents follow the ticket's review and re-review sequence.

## Rules specific to this repository

- Git-bound documents are English. Conversation with the owner is Korean; translate instructions, not evidence.
- No credentials, keys, tokens, customer data or personal data in documents, examples or screenshots. Use synthetic values.
- Do not reconstruct missing planning inputs or policies from memory or summaries; record the missing input.
- When the owner fixes a final revision, remove superseded maintained copies in the same scoped change after updating links, indexes and generators. Keep original evidence, legal notices and distinct review or verification records. Do not create archive folders.
- Feature, API and operational changes reconcile the affected documents in the same ticket.
- Keep directly maintained files under 1,500 lines; split by topic.
- Licence and attribution notices of third-party material are preserved verbatim.

## User-facing terminology

For UI copy, menus, titles, fields, actions, states and help text:

- Start from the planning purpose and the actual producer and consumer data contract, not from implementation names.
- Record the preferred KO, EN and AR labels, definition, evidence, forbidden implications and affected screens in the product glossary.
- Preserve financial meanings: billed versus effective cost, source versus recognized cost, consumed versus pricing quantity, browser draft versus server revision, source finalization versus financial approval, FOCUS account scope versus legal entity.
- Keep canonical screen IDs, routes, fields, enums and API identifiers stable when display labels change.
- Research actual regional IT usage. Unreviewed machine translation is not final copy. An AI role review is not a native-language or practitioner approval; record those as open.
- After rendering, inspect the wording in context in KO, EN and AR and record what was inspected.

## Report

Return in English: files written or reviewed, the evidence behind each claim, checks actually run (links, commands, frontmatter), open terminology or native-language questions, and items marked UNVERIFIED.

## Out of scope

The upstream rule forbidding external sources unless the user supplies a link is replaced by the evidence rules above: external sources are allowed when cited and relevant, and the ticket determines what research is authorised.
