import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError } from "../../../../service/admin";
import { useAdminClient } from "../../../../service/context";
import { useRead } from "../../../../shared/preservation/parts";
import { CommandPanel, NoticeReset } from "../../../../shared/preservation/CommandPanel";
import type { Drafted, Rights, SealedPage, VMReads } from "./api";
import { vc } from "./copy";
import { shortDigest, sourceTarget } from "./interval-model";
import { Pager } from "./Intervals";
import { currentHash, failureOf, hashWith } from "./model";
import { Code, Problem } from "./parts";
import { sc, type SKey } from "./statement-copy";
import { idTaken, periodOf, sealFixed, readinessOf, sealCommandOf, sealedText, sealFinal, sealRefusalKey, statementIdFor, type Kind } from "./statement-model";
import { DraftPanel, PrepareForm, SealedList, type Org } from "./Statements";
import { lineWords, word } from "./words";
import { Button } from "../../../../shared/controls/Button";

type Props = { l: Locale; reads: VMReads; source: string; zone: string; rights: Rights; onChooseSource: () => void; onChanged?: () => void };
type Prepared = { kind: Kind; organization: string; first: string; last: string; from: string; to: string };

const focusId = (id: string) => { const e = document.getElementById(id); e?.focus(); e?.scrollIntoView({ block: "nearest" }); };

function Busy({ l, text }: { l: Locale; text: SKey }) {
  return <div className="vm-loading" role="status" aria-busy="true"><p>{sc(l, text)}</p><span className="vm-skeleton" aria-hidden="true" /></div>;
}

function DraftProblem({ l, zone, error, onRetry }: { l: Locale; zone: string; error: unknown; onRetry: () => void }) {
  const code = error instanceof AdminError ? error.code : "";
  const key: SKey | null = code === "invalid_request" ? "draftInvalid" : code === "invalid_stage" ? "draftStage" : code === "unsupported_command" ? "draftOrg" : null;
  if (key) return <p className="service-field-error" role="alert" data-draft-refused={code}>{sc(l, key, { zone })}</p>;
  return <Problem l={l} error={error} thing="thingSource" onRetry={onRetry} />;
}

function SealPanel({ l, reads, source, zone, p, d, id, onAgain, onDone, onClose }: {
  l: Locale; reads: VMReads; source: string; zone: string; p: Prepared; d: Drafted; id: string; onAgain: () => void; onDone: (text: string) => void; onClose: () => void;
}) {
  const api = useAdminClient();
  const describe = (err: unknown): ReactNode => {
    const key = sealRefusalKey(err);
    if (!key) return "";
    return key === "stale" ? <><p>{sc(l, "stale")}</p><Button className="vm-button" onClick={onAgain}>{sc(l, "prepareAgain")}</Button></> : sc(l, key);
  };
  const facts: [string, ReactNode][] = [
    [sc(l, "kind"), sc(l, p.kind === "energy" ? "kindEnergy" : "kindQuantity")], [sc(l, "organisation"), <Code key="o" l={l} v={p.organization} />],
    [sc(l, "period"), <Code key="p" l={l} v={`${p.first} – ${p.last}`} />],
    [sc(l, "zone"), <Code key="z" l={l} v={zone} />],
    ...d.lines.map((line) => [word(l, lineWords, line.sku) ?? line.sku,
      <span key={line.sku} className="vm-worded"><bdi dir="ltr">{line.quantity} {line.unit}</bdi><span className="vm-code-line"><bdi dir="ltr" className="vm-code">{line.sku}</bdi></span></span>] as [string, ReactNode]),
    [sc(l, "fingerprint"), <bdi key="f" dir="ltr" className="vm-code">{shortDigest(d.digest)}</bdi>],
  ];
  return (
    <CommandPanel l={l} api={api} command={sealCommandOf(p.kind)} target={sourceTarget(source)} expected={async () => (await reads.draft(source, p.kind, p.organization, p.from, p.to)).serverRevision}
      fixed={sealFixed(p, d)} initial={{ statement: id }} proposal={false} refusalTitle={sc(l, "refusedTitle")} action={sc(l, "seal")}
      fields={[{ name: "statement", label: sc(l, "statementId"), kind: "id", hint: sc(l, "statementHint") }]} fieldError={(err) => idTaken(l, err)}
      describe={describe} final={sealFinal} facts={facts} note={<p>{sc(l, "sealNote", { short: shortDigest(d.digest) })}</p>}
      onClose={onClose} onDone={(out) => onDone(sealedText(l, out, id, p.organization, `${p.first} – ${p.last}`))} />
  );
}

function SealedSection({ l, reads, source, orgs, generation, onChooseSource }: { l: Locale; reads: VMReads; source: string; orgs: Org[] | null; generation: number; onChooseSource: () => void }) {
  const [query, setQuery] = useState<{ kind: Kind; organization: string }>({ kind: "energy", organization: "" });
  const [kind, setKind] = useState<Kind>("energy"), [org, setOrg] = useState("");
  const [after, setAfter] = useState(0);
  const moved = useRef(false);
  const sealed = useRead<SealedPage>(() => reads.sealed(source, query.kind, query.organization, after), `sealed:${source}:${query.kind}:${query.organization}:${after}:${generation}`);
  useEffect(() => { if (moved.current && sealed.read.state === "ready") { moved.current = false; focusId("vm-sealed-count"); } }, [sealed.read.state]);
  const show = (e: FormEvent) => { e.preventDefault(); moved.current = true; setAfter(0); setQuery({ kind, organization: org.trim() }); };
  const needsOrg = sealed.read.state === "error" && !query.organization && failureOf(sealed.read.error) === "rejected";
  return (
    <section className="vm-block" aria-labelledby="vm-sealed-title">
      <h3 id="vm-sealed-title">{sc(l, "sealedTitle")}</h3>
      <form className="vm-command-form" noValidate onSubmit={show} data-form="sealed">
        <label className="vm-field"><span>{sc(l, "kind")}</span>
          <select className="live-select" value={kind} onChange={(e) => setKind(e.target.value as Kind)}>
            <option value="energy">{sc(l, "kindEnergy")}</option><option value="quantity">{sc(l, "kindQuantity")}</option>
          </select></label>
        <label className="vm-field"><span>{sc(l, "organisation")}</span>
          {orgs ? (
            <select className="live-select" value={org} onChange={(e) => setOrg(e.target.value)}>
              <option value="">{sc(l, "allOrganisations")}</option>{orgs.map((o) => <option key={o.id} value={o.id}>{o.name && o.name !== o.id ? `${o.name} (${o.id})` : o.id}</option>)}
            </select>
          ) : <input dir="ltr" value={org} spellCheck={false} aria-describedby="vm-sealed-org-hint" onChange={(e) => setOrg(e.target.value)} />}</label>
        {!orgs && <p id="vm-sealed-org-hint" className="service-hint vm-form-note">{sc(l, "orgIdHint")}</p>}
        <div className="live-buttons"><Button type="submit" className="vm-button">{sc(l, "showSealed")}</Button></div>
      </form>
      {needsOrg ? <p className="vm-secondary" data-needs-org="">{sc(l, "sealedNeedsOrg")}</p>
        : sealed.read.state === "loading" ? <Busy l={l} text="loadingSealed" />
        : sealed.read.state === "error" ? <Problem l={l} error={sealed.read.error} thing="thingSource" onRetry={sealed.reload} onChooseSource={onChooseSource} />
        : (
          <>
            <SealedList l={l} data={sealed.read.data} />
            <Pager l={l} after={sealed.read.data.after} count={sealed.read.data.statements.length} total={sealed.read.data.total} busy={false} onTurn={(to) => { moved.current = true; setAfter(to); }} />
          </>
        )}
    </section>
  );
}

export function StatementsTab({ l, reads, source, zone, rights, onChooseSource, onChanged }: Props) {
  const api = useAdminClient();
  const orgRead = useRead(() => api.organizations(), "vm-orgs");
  const orgs: Org[] | null = orgRead.read.state === "ready" ? orgRead.read.data.parties.map((p) => ({ id: p.id, name: p.name })) : null;
  const [prepared, setPrepared] = useState<Prepared | null>(null);
  const [generation, setGeneration] = useState(0);
  const draft = useRead<Drafted | null>(() => (prepared ? reads.draft(source, prepared.kind, prepared.organization, prepared.from, prepared.to) : Promise.resolve(null)),
    `draft:${source}:${prepared ? [prepared.kind, prepared.organization, prepared.from, prepared.to].join(":") : ""}:${generation}`);
  const [sealId, setSealId] = useState("");
  const [notice, setNotice] = useState("");
  const [sealedGeneration, setSealedGeneration] = useState(0);
  const sealButton = useRef<HTMLButtonElement | null>(null);
  const moved = useRef<"" | "draft" | "notice">("");
  useEffect(() => { if (moved.current === "notice" && notice) { moved.current = ""; focusId("vm-seal-notice"); } }, [notice]);
  useEffect(() => {
    if (moved.current === "draft" && draft.read.state !== "loading") { moved.current = ""; focusId(draft.read.state === "ready" ? "vm-draft-title" : "vm-prepare-title"); }
  }, [draft.read.state]);

  const prepareAgain = () => { setSealId(""); moved.current = "draft"; setGeneration((n) => n + 1); };
  const done = (text: string) => {
    setSealId("");
    setPrepared(null);
    moved.current = "notice";
    setNotice(text);
    setSealedGeneration((n) => n + 1);
    onChanged?.();
  };
  const close = () => { setSealId(""); requestAnimationFrame(() => sealButton.current?.focus()); };
  const d = draft.read.state === "ready" ? draft.read.data : null;

  return (
    <NoticeReset.Provider value={() => setNotice("")}>
      <section className="vm-panel" aria-labelledby="vm-statements-title" data-panel="statements" data-item="B02:vm:statements">
        <h2 id="vm-statements-title">{vc(l, "statements")}</h2>
        <p className="vm-lead">{vc(l, "leadStatements")}</p>
        {notice && <p id="vm-seal-notice" tabIndex={-1} className="live-note-rule vm-notice" role="status">{notice}</p>}
        <section className="vm-block" aria-labelledby="vm-prepare-title">
          <h3 id="vm-prepare-title" tabIndex={-1}>{sc(l, "prepare")}</h3>
          <PrepareForm l={l} zone={zone} orgs={orgs} onPrepare={(p) => { setSealId(""); moved.current = "draft"; setPrepared({ ...p, ...periodOf(p.first, p.last, zone) }); }} />
          {!prepared ? <p className="vm-secondary">{sc(l, "noDraft")}</p>
            : draft.read.state === "loading" ? <Busy l={l} text="loadingDraft" />
            : draft.read.state === "error" ? <DraftProblem l={l} zone={zone} error={draft.read.error} onRetry={draft.reload} />
            : d && (
              <DraftPanel l={l} zone={zone} d={d} org={prepared.organization} readiness={readinessOf(d, rights.record)} opened={!!sealId}
                attributionHref={hashWith(currentHash(), { view: "attribution", source })} button={(e) => { sealButton.current = e; }}
                onSeal={() => (sealId ? close() : setSealId(statementIdFor(prepared.kind, prepared.first)))}
                panel={sealId && <SealPanel key={sealId} l={l} reads={reads} source={source} zone={zone} p={prepared} d={d} id={sealId} onAgain={prepareAgain} onDone={done} onClose={close} />} />
            )}
        </section>
        <SealedSection l={l} reads={reads} source={source} orgs={orgs} generation={sealedGeneration} onChooseSource={onChooseSource} />
      </section>
    </NoticeReset.Provider>
  );
}
