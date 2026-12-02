# Knowledge document format

Markdown knowledge documents under `docs/` follow OKF v0.2 front matter, so tools and readers can classify them without opening the body.

## Front matter

- Every knowledge document starts with YAML front matter between an opening `---` line and the next `---` line. New documents carry `type`, `title`, `description` and `status`, the observed convention; older documents may lack some of them.
- `status` uses `draft`, `stable` or `deprecated`. No other value, such as `final` or `reviewed`, is allowed.
- `type` names the document kind. Reuse an existing kind, for example `Design`, `ImplementationPlan`, `VerificationRecord`, `Handoff` or `Decision Record`, rather than coining a near-duplicate.
- `title` is a short name; `description` is one or two sentences stating what the document records and its outcome.
- Optional fields: `ticket` (Linear ID), `updated` (ISO date `YYYY-MM-DD`), `tags` (inline list, ticket first) and `sources`.
- `sources` lists inputs as `- resource: <relative path or URL>` items. Relative paths resolve from the document's own folder and must exist.

## Body

- English. One `#` heading opens the body; sections follow the document's purpose.
- State facts with their source and revision, and keep assumptions, unknowns and verification separate (`decision-evidence.md`).
- Record verification as PASS, FAIL or UNVERIFIED with the commands actually run.
- Use relative links to repository files; use immutable revisions when a link must identify old evidence.
- Do not embed credentials, customer data or secret-bearing URLs.

## Lifecycle

- New and in-review documents are `draft`; accepted ones are `stable`; superseded ones are `deprecated` or removed under the final document cleanup rule in `workflow.md`.
- Update `updated` when content changes materially. Changing front matter does not change body text.

## Checks

- `tests/docs_format/test_okf_status.py` scans every tracked `*.md` front matter and fails on any other `status` value. Run `python3 -m unittest discover -s tests/docs_format -v`.
- Before review, also check front matter presence, local link targets, balanced code fences and credential patterns on changed documents, and `git diff --check`.

## Provenance

Reconstructed under HYB-465 on 2026-12-02 because the original local-only file was unavailable. Line 8 keeps the status rule cited as `knowledge-format.md` line 8 in `docs/features/HYB-326/verification.md:16` and `docs/features/HYB-295/verification.md:103`. Sources: `AGENTS.md:19`, `:27`; `tests/docs_format/test_okf_status.py`; front matter of `docs/handoff/2026-12-02-build-out-handoff.md:1-7`, `docs/features/HYB-193/design.md:1-8`, `docs/features/HYB-326/verification.md:1-10`, `docs/planning/planning-completion.md:1-6`; a count of front matter keys across tracked `docs/*.md` (title, status, type, description, sources, updated, ticket, tags); document QA records such as `docs/reviews/HB-23-followup-closure/verification.md:70` and `docs/reviews/HB-12-kubernetes/verification.md:19`. The OKF v0.2 specification itself is not in the repository (`docs/reviews/HB-19-high-level-architecture/verification.md:18`), so only conventions observed here are stated; the lifecycle mapping, the `tags` ordering and the field set for new documents are inferred.
