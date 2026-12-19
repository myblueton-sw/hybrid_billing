---
name: hb-product-fit
description: Compare the original Hybrid Billing product plan with current services, menus, screens and APIs. Use for product purpose, requirements coverage, missing workflows and whether users can complete settlement. Use review for a code diff and ui-ux for visual design.
---

# Hybrid Billing product fit

Start with the owner's requested outcome. A question about the service as a whole remains a product review even when the previous turn concerned a single page. Respect explicit exclusions. Review is read-only for product code. Keep findings in the ticket's existing assessment when available.

## Establish the baseline

- Read the actual source document the owner names. For v1.16 locate the DOCX from `docs/planning/v1.16/source-inventory.json` in the repository root. Match Unicode-normalized filenames and verify the recorded SHA-256. Read paragraphs and tables in body order. B numbers are zero-based XML body positions, not pages. Cite chapter and heading. If absent or mismatched, identify the limitation and label any secondary evidence.
- For product purpose start at Product goals and chapters 02, 03, 48 and 94. Use 16 and 108–111 for the operator experience, 12 and 76–82 for delivery, 118–120 for exceptions. Follow the inventory to the requested domain. Check later owner decisions separately, including HYB-492 §1.2 for delivery sequence. Distinguish first milestone, full target and explicit exclusions.
- Preserve the self-hosted MSP, enterprise and group profiles. Keep supplier costs, customer sales and internal allocation distinct. Test applicable cases from the document, e.g. direct purchase versus resale in 03 or unused commitments in 45. Do not assume every profile issues an external invoice.

## Select relevant expertise

For a whole-service review combine ui-ux for operator and recipient journeys, hb-billing-platform for contract-to-document logic and hb-cmp for source-to-cost integrity. Narrow the roles to the requested scope. Use the same evidence across perspectives. For MSP reviews use chapter 30 table B0383 (ADM01–ADM08) and chapter 31 as the common workflow. Pair each applicable control with observed UI, server behavior, business consequence and relevant external comparison in the same finding. Apply chapter 79 export tests and chapter 94 success criteria where relevant. Label external examples as comparisons and preserve the owner's existing requirements.

## Trace actual work

Pin revision, profile, actor, data origin and period. Follow the relevant customer, service, account, contract revision, currency and amount through the UI, command or read API, persisted result and next action. Use the actual route and tab dispatch, including interim panels. Check whether a reviewer can explain a line back to evidence and whether a recipient can see only their own statement. Carry the same identifiers across steps. Record any break instead of joining unrelated sample records.

Separate provider ingestion and reconciliation from sell-price computation. Distinguish a calculated amount, approval, pre-issue document, issued document, file handoff, ERP confirmation, delivery and correction. For internal settlement check allocations, residuals and policy approval. FOCUS support requires evidence for a named version, dataset and validation scope.

Reuse applicable rendered and test evidence. Inspect the minimum missing states with authorized synthetic data. Avoid mutating business records during a review. A list, route, design, isolated API, local draft or sample is evidence only for what it demonstrates. An empty result alone cannot prove a feature is missing. Label deployment, scale, real-provider and ERP claims unverified unless independently evidenced.

## Report

Lead with whether the intended user can finish and the first blocker. For each material finding pair the original chapter with a route, source location or observed result, business consequence and evidence limit. Separate verified behavior, gaps, unknowns and recommendations. Avoid invented completion percentages. Use the user's language in conversation and English for Git-bound reports. Hand implementation planning to planner only if requested.
