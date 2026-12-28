import { LiveFilterForm } from "../../../../shared/controls/LiveFilterForm";
import { useState, type FormEvent, type ReactNode } from "react";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { pc } from "../../../../shared/preservation/copy";
import { idPattern } from "../../../../shared/preservation/model";
import { Mono, ReadState, Stamp, useRead } from "../../../../shared/preservation/parts";
import type { Outcome } from "../../../../service/admin";
import type { AdoptionEntry, Adoptions } from "./api";
import { nc } from "./copy";
import { declarableSourceVersion } from "./model";
import { describeFor, normalizeTarget } from "./parts";
import type { NormalizeContext } from "./Screen";
import { Button } from "../../../../shared/controls/Button";

type Key = { provider: string; source_version: string };

export function Mappings({ ctx }: { ctx: NormalizeContext }) {
  const { l, subject } = ctx;
  const [draft, setDraft] = useState<Key>({ provider: subject?.provider ?? "", source_version: declarableSourceVersion });
  const [key, setKey] = useState<Key | null>(subject ? { provider: subject.provider, source_version: declarableSourceVersion } : null);
  const [error, setError] = useState(false);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const k = { provider: draft.provider.trim(), source_version: draft.source_version.trim() };
    if (!idPattern.test(k.provider) || !idPattern.test(k.source_version)) { setError(true); return; }
    setError(false);
    setKey(k);
  };
  return (
    <section className="pv-section" aria-labelledby="nz-mappings">
      <h3 id="nz-mappings">{nc.mappings(l)}</h3>
      <p className="pv-note">{nc.mappingsLead(l)}</p>
      <LiveFilterForm className="list-filters ik-subject" noValidate onSubmit={submit}>
        {error && <p className="service-field-error" role="alert">{pc.field.invalid(l)}</p>}
        <div className="list-filter-grid">
          {(["provider", "source_version"] as const).map((name) => (
            <div className="service-field" key={name}>
              <label htmlFor={"nz-map-" + name}>{name === "provider" ? nc.provider(l) : nc.sourceVersion(l)}</label>
              <input id={"nz-map-" + name} dir="ltr" autoComplete="off" spellCheck={false} value={draft[name]} aria-invalid={error || undefined} onChange={(e) => setDraft({ ...draft, [name]: e.target.value })} />
            </div>
          ))}
        </div>
      </LiveFilterForm>
      {key && <AdoptionView ctx={ctx} k={key} key={key.provider + "|" + key.source_version + "|" + ctx.generation} />}
    </section>
  );
}

function Entry({ l, a }: { l: NormalizeContext["l"]; a: AdoptionEntry | null }) {
  if (!a) return <>{nc.none(l)}</>;
  return (
    <>
      {nc.revision(l)} <Mono v={String(a.revision)} />
      <span className="pv-sub">{nc.proposer(l)} <Mono v={a.proposer} /> · <Stamp l={l} at={a.proposed} /></span>
      {a.approver && <span className="pv-sub">{nc.approvedBy(l)} <Mono v={a.approver} /> · <Stamp l={l} at={a.adopted} /></span>}
    </>
  );
}

function AdoptionView({ ctx, k }: { ctx: NormalizeContext; k: Key }) {
  const { l, reads } = ctx;
  const got = useRead(() => reads.adoptions(k.provider, k.source_version), "adoptions");
  return (
    <ReadState l={l} title={nc.mappings(l)} read={got.read} onRetry={got.reload}>
      {(a) => (
        <>
          <dl className="pv-facts nz-facts">
            <div><dt>{nc.target(l)}</dt><dd>{a.target === "focus-1.5-subset" ? <bdi>FOCUS 1.5 · Usage</bdi> : a.target === "focus-1.2-subset" ? <bdi>FOCUS 1.2</bdi> : nc.syntheticTarget(l)}<TechnicalRef l={l} code={a.target} /></dd></div>
            <div><dt>{nc.declared(l)}</dt><dd>{a.declared ? <Mono v={String(a.declared)} /> : nc.none(l)}</dd></div>
            <div><dt>{nc.adopted(l)}</dt><dd><Entry l={l} a={a.adopted} /></dd></div>
            <div><dt>{nc.pending(l)}</dt><dd><Entry l={l} a={a.pending} /></dd></div>
          </dl>
          <Actions ctx={ctx} k={k} a={a} />
        </>
      )}
    </ReadState>
  );
}

function Actions({ ctx, k, a }: { ctx: NormalizeContext; k: Key; a: Adoptions }) {
  const { l, api, revision, onDone, onSignOut, session } = ctx;
  const [open, setOpen] = useState("");
  const toggle = (name: string) => setOpen(open === name ? "" : name);
  const pending = a.pending;
  const mine = !!pending && pending.proposer === session.user;
  const canPropose = a.declared > 0 && !pending && a.adopted?.revision !== a.declared;
  const facts: [string, ReactNode][] = [[nc.provider(l), <Mono v={k.provider} />], [nc.sourceVersion(l), <Mono v={k.source_version} />]];
  const common = { l, api, target: normalizeTarget, expected: revision, refusalTitle: nc.refusedTitle(l), onSignedOut: onSignOut, onClose: () => setOpen("") };
  return (
    <>
      <div className="live-buttons nz-actions">
        {(k.source_version === declarableSourceVersion || (k.source_version === "focus-1.5-usage" && a.target === "focus-1.5-subset")) && <Button aria-expanded={open === "declare"} onClick={() => toggle("declare")}>{nc.declare(l)}</Button>}
        {canPropose && <Button aria-expanded={open === "propose"} onClick={() => toggle("propose")}>{nc.proposeAdopt(l)}</Button>}
        {pending && !mine && <Button aria-expanded={open === "approve"} onClick={() => toggle("approve")}>{nc.approveAdopt(l)}</Button>}
        {pending && mine && <Button aria-expanded={open === "withdraw"} onClick={() => toggle("withdraw")}>{nc.withdrawProposal(l)}</Button>}
      </div>
      {pending && mine && <p className="pv-note live-strong">{nc.proposerCannot(l)}</p>}
      {open === "declare" && (
        <CommandPanel {...common} command="normalization.mapping_declare" proposal={false} action={nc.declare(l)} describe={describeFor(l, "normalization.mapping_declare")}
          note={<p>{nc.declareNote(l)}</p>} facts={[...facts, [nc.declared(l), a.declared ? <Mono v={String(a.declared)} /> : nc.none(l)]]}
          fixed={{ provider: k.provider, source_version: k.source_version, expected: String(a.declared) }}
          onDone={(out: Outcome) => { setOpen(""); onDone(nc.declaredDone(l, out.fields.revision ?? "")); }} />
      )}
      {open === "propose" && (
        <CommandPanel {...common} command="normalization.mapping_adopt_propose" proposal action={nc.proposeAdopt(l)} describe={describeFor(l, "normalization.mapping_adopt_propose")}
          facts={[...facts, [nc.revision(l), <Mono v={String(a.declared)} />]]} fixed={{ provider: k.provider, source_version: k.source_version, revision: String(a.declared) }}
          onDone={() => { setOpen(""); onDone(nc.proposed(l)); }} />
      )}
      {open === "approve" && pending && (
        <CommandPanel {...common} command="normalization.mapping_adopt_approve" proposal={false} approving action={nc.approveAdopt(l)}
          describe={describeFor(l, "normalization.mapping_adopt_approve")} note={<p className="live-strong">{nc.proposerCannot(l)}</p>}
          facts={[...facts, [nc.revision(l), <Mono v={String(pending.revision)} />], [nc.proposer(l), <Mono v={pending.proposer} />], [nc.approver(l), <Mono v={session.user} />]]}
          fixed={{ provider: k.provider, source_version: k.source_version, revision: String(pending.revision) }}
          onDone={() => { setOpen(""); onDone(nc.approvedDone(l)); }} />
      )}
      {open === "withdraw" && pending && (
        <CommandPanel {...common} command="normalization.mapping_adopt_withdraw" proposal={false} action={nc.withdrawProposal(l)}
          describe={describeFor(l, "normalization.mapping_adopt_withdraw")} facts={[...facts, [nc.revision(l), <Mono v={String(pending.revision)} />]]}
          fixed={{ provider: k.provider, source_version: k.source_version, revision: String(pending.revision) }}
          onDone={() => { setOpen(""); onDone(nc.withdrawn(l)); }} />
      )}
    </>
  );
}
