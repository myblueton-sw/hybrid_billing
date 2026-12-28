import { useMemo, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { CommandPanel, type FieldSpec } from "../../../../shared/preservation/CommandPanel";
import type { LiveRun, Rights } from "./api";
import { categoryText } from "./copy";
import { cc } from "./command-copy";
import { suggestedRunId, type RunActionKind } from "./model";
import { Code, Joined } from "./parts";
import { ActionsSection, commandId, describeFor, doneText, listRevision, NoOpenRight, reconcileTarget, runRevision, runTarget, type CommandContext } from "./command-parts";
import { Button } from "../../../../shared/controls/Button";

const lineCategories = ["tax", "support", "credit", "commitment_purchase", "marketplace"];

function fieldsFor(l: Locale, kind: RunActionKind): FieldSpec[] {
  switch (kind) {
    case "lineAdd":
      return [
        { name: "line", label: cc(l, "line"), kind: "id" },
        { name: "category", label: cc(l, "category"), kind: "select", options: lineCategories.map((c) => ({ value: c, label: categoryText(l, c) })) },
        { name: "amount", label: cc(l, "amount"), kind: "id", hint: cc(l, "amountHint") },
        { name: "item", label: cc(l, "item"), kind: "id" },
        { name: "evidence", label: cc(l, "evidence"), kind: "id" },
      ];
    case "lineCheck":
      return [{ name: "line", label: cc(l, "line"), kind: "id" }];
    default:
      return [];
  }
}

function RunPanel({ ctx, d, kind, onClose, addedLine }: { addedLine?: string; ctx: CommandContext; d: LiveRun; kind: RunActionKind; onClose: () => void }) {
  const { l, api, reads } = ctx;
  const describe = useMemo(() => describeFor(ctx, kind, d.run), [ctx, kind, d.run]);
  const facts: [string, ReactNode][] = [
    [cc(l, "run"), <Code v={d.run} />],
    [cc(l, "subject"), <Joined items={[<Code v={d.issuer} />, <Code v={d.account} />, <Code v={d.document} />, <Code v={"r" + d.revision} />, <Code v={d.currency} />]} />],
  ];
  return (
    <CommandPanel l={l} api={api} command={commandId(kind)} target={runTarget(d.run)} expected={runRevision(reads, d.run)} proposal={false} refusalTitle={cc(l, "refusedTitle")}
      action={cc(l, kind)} describe={describe} fields={fieldsFor(l, kind)} facts={facts} note={<p>{cc(l, `${kind}Note`)}</p>}
      initial={kind === "lineCheck" && addedLine ? { line: addedLine } : undefined}
      fixed={kind === "lineAdd" ? { currency: d.currency, item_type: "document_line" } : undefined}
      onClose={onClose} onSignedOut={ctx.onSignOut} onDone={(out) => ctx.onDone(doneText(l, kind, out, d.run, d.currency), d.run, [d.run, out.fields.line ?? "", out.fields.verdict ?? ""], kind === "lineAdd" ? out.fields.line : undefined)} />
  );
}

export function RunActions({ ctx, d, rights, addedLine }: { addedLine?: string; ctx: CommandContext; d: LiveRun; rights: Rights | null }) {
  const { l } = ctx;
  const [opened, setOpened] = useState<RunActionKind | null>(null);
  return (
    <ActionsSection l={l} d={d} rights={rights} opened={opened} onToggle={(kind) => setOpened(opened === kind ? null : kind)}
      panel={(kind) => <RunPanel addedLine={addedLine} ctx={ctx} d={d} kind={kind} onClose={() => { setOpened(null); ctx.onClosed(); }} />} />
  );
}

export function OpenRun({ ctx, rights }: { ctx: CommandContext; rights: Rights | null }) {
  const { l, api, reads } = ctx;
  const [open, setOpen] = useState(false);
  const suggestion = useMemo(() => suggestedRunId(), []);
  const describe = useMemo(() => describeFor(ctx, "open", ""), [ctx]);
  if (rights && !rights.run) return <NoOpenRight l={l} />;
  const fields: FieldSpec[] = [
    { name: "run", label: cc(l, "runId"), kind: "id", hint: cc(l, "runHint", { id: suggestion }) },
    { name: "issuer", label: cc(l, "issuer"), kind: "id" },
    { name: "account", label: cc(l, "account"), kind: "id" },
    { name: "document", label: cc(l, "document"), kind: "id" },
    { name: "revision", label: cc(l, "revision"), kind: "id", hint: cc(l, "revisionHint") },
    { name: "currency", label: cc(l, "currency"), kind: "id" },
    { name: "period", label: cc(l, "period"), kind: "id", hint: cc(l, "periodHint") },
  ];
  return (
    <div className="rs-open" data-review-item="S06:recon:action:open">
      <Button variant="primary" className="rs-button" aria-expanded={open} aria-controls={open ? "rs-panel-open" : undefined} onClick={() => setOpen(!open)}>{cc(l, "open")}</Button>
      {open && (
        <div id="rs-panel-open">
          <CommandPanel l={l} api={api} command={commandId("open")} target={reconcileTarget} expected={listRevision(reads)} proposal={false}
            refusalTitle={cc(l, "refusedTitle")} action={cc(l, "open")} describe={describe} fields={fields} note={<p>{cc(l, "openNote")}</p>}
            onClose={() => setOpen(false)} onSignedOut={ctx.onSignOut}
            onDone={(out) => { setOpen(false); ctx.onDone(doneText(l, "open", out, "", ""), out.fields.run ?? "", [out.fields.run ?? "", out.fields.internal_refusal ?? ""]); }} />
        </div>
      )}
    </div>
  );
}
