# Mandatory service-screen style constraints

The owner explicitly prohibited decorative colored borders in service screens. This is a MUST constraint, not an optional interpretation of brand tokens. Using canonical colors does not establish compliance.

- MUST NOT add brand/accent-colored edge strips to notices, colored selection outlines to cards, or decorative colored borders to tabs and panels.
- MUST use neutral separators, spacing, typography and explicit selection controls for hierarchy. A selected radio/checkbox, label, weight or underline must communicate state without a colored outline.
- MUST preserve visible keyboard focus. Focus indication is a transient accessibility state, not permission to add persistent decorative outlines.
- Before implementation, map these constraints to the affected components. Do not assume a copied baseline component is exempt from the owner's correction.
- During rendered verification, inspect normal, selected and feedback states at desktop/mobile sizes in KO/EN/AR. Verify actual computed borders as well as screenshots. Record the inspected scope; do not claim unchanged legacy screens were audited.
- A violation fails visual acceptance even if build, functional tests or token checks pass. Correct it before presenting the changed screen as compliant.

HB-67 entry regression checks cover notice/feedback edge removal, neutral selected-workspace borders and neutral active-tab borders. This coverage does not certify every legacy screen. Canonical logo geometry remains unchanged.

## Full viewport and external reference evidence — MUST

- MUST use the available viewport width as the service layout baseline. Do not silently add a centered, fixed maximum-width page container. Responsive columns and readable field/text grouping must work inside the full-width layout.
- MUST consult relevant external professional service screens or official service design guides before implementing or revising a screen layout. Record exact sources, the observed pattern, what is adopted, what is rejected and why. External patterns do not override owner instructions, existing IA or brand rules.
- MUST verify the rendered result against that evidence and the owner's constraints at desktop/mobile widths. A familiar convention, personal preference or token reuse is insufficient evidence.
- MUST retain neutral borders and explicit state indicators when adapting references. No new dependency or copied third-party asset is implied by research.

## External design skills

Owner decision, 2026-12-22 · HYB-538 · base `ab59d71c`. Apply these external skills to new and revised operator and customer screens, including submenus, dialogs and shared components. Use them together in the existing design and review cycle.

- [Interface Design](https://skills.sh/dammyjay93/interface-design/interface-design) leads composition. Start with the user's decision, put the primary amount or outcome beside the action, and use spacing and alignment before adding containers.
- [UX Inputs and Forms](https://skills.sh/uxcel-lab/product-skills/ux-inputs-and-forms) guides input flows. Keep labels visible, validate near the field and reveal advanced options on demand. Check what the first action actually opens. Avoid making the user start the same task twice.
- [Data Table Design](https://skills.sh/baufest/skills/data-table-design) guides lists, comparisons and line items. Align amounts by currency, keep service names and totals easy to scan and expose identifiers in detail. Preserve context during edits.
- [Impeccable](https://skills.sh/pbakaus/impeccable/impeccable) guides critique of the proposal and actual renders. Check for repetitive boxes, competing actions, excess whitespace and awkward transitions between reading and editing.

Root reads the applicable skill instructions from an installed copy or the linked upstream source and supplies the relevant guidance to the visual lead. If unavailable, state the gap and apply the principles above. Distinguish source consultation from actual skill execution. These references provide design guidance only. They grant no permission to install packages, run external scripts or share project data.

Internal skills verify product requirements, billing accuracy, CSP scope, tenant isolation, permissions, approvals, accessibility and regression behavior. Preserve mandatory project constraints and independent reviews. For example, opening an adjustment should reveal the editable fields or explain a specific blocker. A preview must stay distinct from an approved amount, and simplifying the form must preserve required evidence and confirmation.

## Owner-assigned visual design lead

Use the Claude CLI ui-designer role for new service-screen visual composition and material visual revisions. Supply the actual current renders, applicable external skill guidance, professional service references and mandatory constraints before requesting a design. Root implements the returned specification and verifies behavior. Claude CLI compares final renders against its design. The root PM retains scope and integration responsibility.

Do not substitute a same-environment role assignment and call it Claude CLI work. Record actual invocation success/failure, reviewed artifacts and returned findings. CLI availability is not a completed review. If the CLI/skill is unavailable, disclose that fact without fabricating a designer result. No recursive CLI invocation or production authority is granted. This is development tooling, not an OS-specific product installation dependency.
