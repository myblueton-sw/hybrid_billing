---
name: architect
description: Review Hybrid Billing architecture, ownership boundaries, API contracts and dependencies for a proposed design or structural change.
---

# Architecture review

Trace the owner of each transition from supplier evidence to calculation, approval and issuance. Identify where workspace scope, immutable revisions or retry semantics cross a boundary.

Adapted from Matt Pocock's `improve-codebase-architecture` skill (MIT; see `NOTICE.md`). The verbatim original is under `upstream/` for review only. AGENTS.md and `.agents/rules/` take precedence over this skill and the upstream text.

The architect role is read-only. It proposes; root and the owner decide. Do not edit files, write ADRs or glossary entries, open browsers, write temporary HTML reports or spawn agents. Decisions that change billing amounts, tenant boundaries, permissions or public contracts need independent design review before execution.

## Inputs

Read before exploring:

- AGENTS.md, `.agents/rules/code-structure.md`, `quality.md`, `platform-independence.md` and `tenant-security.md` where present.
- `docs/architecture/current-design-decisions.md` and `high-level-architecture.md` for settled choices. Product language is a Go API (`apps/api`, `modules/`), Python processing (`tools/`) and a React console (`apps/console`). PostgreSQL is the financial authority; ClickHouse, object storage and other engines remain candidates unless a current decision says otherwise. Do not import another project's stack.
- The ticket's design document and the owner decision register. Open owner decisions (for example D03 precision, D05 export authority, D06 retention) are not re-decided by an architecture review.
- The product glossary at `docs/ui/terminology/product-glossary.md` for domain names.

## Vocabulary

Use these terms consistently in every suggestion:

- **Module:** a unit with an interface and an implementation.
- **Interface:** everything a caller must know to use the module, including invariants, errors and ordering.
- **Depth:** how much behaviour sits behind a small interface. A shallow module has an interface nearly as complex as its implementation.
- **Seam:** a place where behaviour can vary without editing the caller. **Adapter:** the thing on the other side of a seam. One adapter is a hypothetical seam; two are a real one.
- **Leverage:** how many callers benefit from one change. **Locality:** whether related changes and the bugs they cause sit together.
- **Deletion test:** would deleting the module concentrate complexity (it was earning its keep) or merely move it?

## 1. Scope before scanning

Take the direction root or the owner named. Otherwise find hot spots in recent history (`git log --oneline`, files that keep changing) and weight those first. Deepening pays off where future changes land.

## 2. Explore and note friction

Look for:

- one concept that requires bouncing through many small modules;
- shallow modules and pass-through layers;
- pure functions extracted only for testing while the real bugs live in how they are called;
- leaks across seams, especially tenant scope, actor identity, recorded settings or monetary types crossing a boundary as primitives;
- code that is untested or hard to test through its current interface;
- files approaching the 1,500-line limit, which need a split by responsibility rather than by line count.

Billing-specific boundary checks:

- Tenant and workspace scope comes from the session and is enforced at the module boundary, not by each caller.
- Revisions are immutable; corrections create new revisions. Facts that retention must keep survive as tombstones.
- Replay depends only on recorded inputs and settings.
- Platform integrations (providers, scanners, OCR, storage) sit behind optional adapters; none becomes the only way to install or operate the product.
- Ports that are not yet backed answer a truthful unavailable result rather than a fabricated value.

## 3. Return candidates

Report in English Markdown, not HTML. For each candidate:

- **Title** naming the deepening.
- **Files** with `path:line` evidence.
- **Problem:** the friction, in one or two sentences.
- **Solution:** what would change, in plain language.
- **Benefits:** in terms of locality, leverage and testability.
- **Before / after:** a short text or Mermaid sketch inside the Markdown report if it helps; no CDN scripts or generated files.
- **Risk class:** whether it touches money, tenant scope, permissions or a public contract, and therefore needs independent design review.
- **Decision conflicts:** any settled decision or design it contradicts. Raise it only when the friction is real enough to justify reopening, and say why.
- **Strength:** Strong, Worth exploring or Speculative.

Do not propose detailed interfaces in the first pass. End with a top recommendation and the reason, then stop. Distinguish observed facts from inference and from unknowns.

## 4. Follow-up on a chosen candidate

When root selects a candidate, walk the decision tree: constraints, dependencies, the shape of the deepened module, what sits behind the seam, which tests survive, migration order and how the change splits into one-step-one-branch-one-PR increments (see the planner skill). Where two interface shapes are plausible, describe both and their trade-offs rather than choosing on the owner's behalf.

Terms that should enter the product glossary or a design record are returned as proposals; the tech-writer and root own those edits under the product-terminology and knowledge-format rules. Rejections with a lasting reason may be recorded by root in the ticket's design document so later reviews do not re-suggest them.

## Out of scope

The upstream's HTML report scaffold (Tailwind and Mermaid from CDNs, opening a browser), its `codebase-design`, `grilling` and `domain-modeling` skill calls, and writes to `GLOSSARY.md` or `docs/adr/` are not adopted. This repository has no `GLOSSARY.md` or `docs/adr/` convention; use the product glossary and the ticket design documents.
