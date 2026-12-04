import { useId, useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { StatusWord } from "../../../../shared/state-view/StatusWord";
import type { Drafted, Excluded, SealedPage } from "./api";
import { shiftDecimal } from "./format";
import { shortDigest } from "./interval-model";
import { cols, Field, PageLine } from "./Intervals";
import { Code, Count, Facts, Num, Stamp, Worded } from "./parts";
import { vc } from "./copy";
import { sc, type SKey } from "./statement-copy";
import { blocks, prepareProblems, remainderText, type Kind, type PrepareProblem, type Readiness } from "./statement-model";
import { exclusionWords, lineWords } from "./words";

export type Org = { id: string; name: string };
type Prepared = { kind: Kind; organization: string; first: string; last: string };

function OrgField({ l, orgs, value, error, set }: { l: Locale; orgs: Org[] | null; value: string; error: string; set: (v: string) => void }) {
  const id = useId();
  if (!orgs) return <Field label={sc(l, "organisation")} value={value} hint={sc(l, "orgIdHint")} error={error} set={set} />;
  return (
    <div className="service-field vm-command-field">
      <label htmlFor={id}>{sc(l, "organisation")}</label>
      {error && <p className="service-field-error" id={id + "-error"}>{error}</p>}
      <select id={id} className="live-select" value={value} aria-invalid={error ? "true" : undefined} aria-describedby={[id + "-hint", error ? id + "-error" : ""].filter(Boolean).join(" ")}
        onChange={(e) => set(e.target.value)}>
        <option value="">{sc(l, "choose")}</option>
        {orgs.map((o) => <option key={o.id} value={o.id}>{o.name && o.name !== o.id ? `${o.name} (${o.id})` : o.id}</option>)}
      </select>
      <p className="service-hint" id={id + "-hint"}>{sc(l, "orgHint")}</p>
    </div>
  );
}

export function PrepareForm({ l, zone, orgs, onPrepare }: { l: Locale; zone: string; orgs: Org[] | null; onPrepare: (p: Prepared) => void }) {
  const [kind, setKind] = useState<Kind>("energy");
  const [org, setOrg] = useState(""), [first, setFirst] = useState(""), [last, setLast] = useState("");
  const [errors, setErrors] = useState<PrepareProblem>({});
  const name = useId();
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const found = prepareProblems(org.trim(), first.trim(), last.trim());
    setErrors(found);
    if (!found.organization && !found.first && !found.last) onPrepare({ kind, organization: org.trim(), first: first.trim(), last: last.trim() });
  };
  const clear = (k: keyof PrepareProblem, set: (v: string) => void) => (v: string) => { set(v); setErrors((x) => ({ ...x, [k]: undefined })); };
  const err = (k: keyof PrepareProblem) => (errors[k] ? sc(l, errors[k]!) : "");
  return (
    <form className="vm-command-form" noValidate onSubmit={submit} data-form="prepare">
      <fieldset className="vm-kinds">
        <legend>{sc(l, "kind")}</legend>
        {(["energy", "quantity"] as Kind[]).map((k) => (
          <label key={k}><input type="radio" name={name} value={k} checked={kind === k} onChange={() => setKind(k)} /> {sc(l, k === "energy" ? "kindEnergy" : "kindQuantity")}</label>
        ))}
      </fieldset>
      <OrgField l={l} orgs={orgs} value={org} error={err("organization")} set={clear("organization", setOrg)} />
      <Field label={sc(l, "first")} value={first} hint={sc(l, "dayHint", { zone })} error={err("first")} set={clear("first", setFirst)} />
      <Field label={sc(l, "last")} value={last} hint={sc(l, "dayHint", { zone })} error={err("last")} set={clear("last", setLast)} />
      <div className="live-buttons"><button type="submit" className="live-primary vm-button">{sc(l, "prepareDraft")}</button></div>
    </form>
  );
}

export function Fingerprint({ l, digest }: { l: Locale; digest: string }) {
  return (
    <div className="vm-fingerprint" data-fingerprint={digest}>
      <p>{sc(l, "fingerprint")}: <bdi dir="ltr" className="vm-code">{shortDigest(digest)}</bdi> · {sc(l, "fingerprintHint")}</p>
      {digest.length > 12 && <details><summary>{sc(l, "showFingerprint")}</summary><p><bdi dir="ltr" className="vm-code">{digest}</bdi></p></details>}
    </div>
  );
}

const totalsOf = (l: Locale, d: Drafted): [string, ReactNode][] => d.kind === "energy"
  ? [[sc(l, "totalEnergy"), <Num key="e" l={l} v={d.totals[0] ? shiftDecimal(d.totals[0], 12) : ""} />]]
  : (["totalCPU", "totalMemory", "totalDisk"] as SKey[]).map((k, n) => [sc(l, k), <Num key={k} l={l} v={d.totals[n]} />]);

const period = (l: Locale, d: { from: string; to: string }) => (d.from ? <><Stamp l={l} at={d.from} /> – {d.to ? <Stamp l={l} at={d.to} /> : vc(l, "notStated")}</> : vc(l, "notStated"));

export function Lines({ l, d }: { l: Locale; d: Drafted }) {
  if (d.lines.length === 0) return <p>{sc(l, "noLine")}</p>;
  return (
    <div className="table-wrap">
      <table className="data-table row-list vm-lines">
        <caption className="visually-hidden">{sc(l, "lines")}</caption>
        {cols([24, 16, 12, 48])}
        <thead><tr><th scope="col">{sc(l, "colLine")}</th><th scope="col" className="cell-num">{sc(l, "colQuantity")}</th><th scope="col">{sc(l, "colUnit")}</th><th scope="col">{sc(l, "colRemainder")}</th></tr></thead>
        <tbody>{d.lines.map((line) => (
          <tr key={line.sku} data-sku={line.sku}>
            <th scope="row" data-label={sc(l, "colLine")}><Worded l={l} words={lineWords} code={line.sku} />{line.sku === "vm.disk_gib_hour" && <p className="vm-secondary" data-disk="">{sc(l, "diskNote")}</p>}</th>
            <td data-label={sc(l, "colQuantity")} className="cell-num"><Num l={l} v={line.quantity} /></td>
            <td data-label={sc(l, "colUnit")}><Code l={l} v={line.unit} /></td>
            <td data-label={sc(l, "colRemainder")}><Num l={l} v={remainderText(l, line.sku, line.remainder, d.kind)} />
              <span className="vm-code-line">{sc(l, "remainderNote", { unit: line.unit })}</span></td>
          </tr>
        ))}</tbody>
      </table>
    </div>
  );
}

function Reasons({ l, kind, e }: { l: Locale; kind: Kind; e: Excluded }) {
  return (
    <>
      {blocks(kind, e) && <p className="vm-blocks"><StatusWord l={l} kind="blocked" />{sc(l, "blocksSealing")}</p>}
      <ul className="vm-codes">{e.reasons.map((r) => <li key={r}><Worded l={l} words={exclusionWords} code={r} /></li>)}</ul>
    </>
  );
}

export function Evidence({ l, zone, d }: { l: Locale; zone: string; d: Drafted }) {
  const energy = d.kind === "energy";
  const subject = sc(l, energy ? "colHost" : "colVM");
  const amountHeads: SKey[] = energy ? ["totalEnergy"] : ["totalCPU", "totalMemory", "totalDisk"];
  const amount = (a: string[]) => (energy ? [<Num key="e" l={l} v={a[0] ? shiftDecimal(a[0], 12) : ""} />] : a.map((v, n) => <Num key={n} l={l} v={v} />));
  const when = (x: { day: string; from: string; to: string }) => (energy && x.day ? <Code l={l} v={x.day} /> : period(l, x));
  const anyBlocks = d.excluded.some((e) => blocks(d.kind, e));
  return (
    <>
      <details className="vm-evidence" data-citations={d.citations.length}>
        <summary>{sc(l, "citations", { n: d.citations.length })}</summary>
        {d.citations.length === 0 ? <p>{sc(l, "none")}</p> : (
          <div className="table-wrap"><table className="data-table row-list">
            <caption className="visually-hidden">{sc(l, "citations", { n: d.citations.length })}</caption>
            <thead><tr><th scope="col">{subject}</th><th scope="col">{energy ? sc(l, "colDay", { zone }) : sc(l, "period")}</th><th scope="col">{energy ? sc(l, "colRecord") : sc(l, "colKey")}</th>
              {amountHeads.map((k) => <th key={k} scope="col" className="cell-num">{sc(l, k)}</th>)}</tr></thead>
            <tbody>{d.citations.map((c, n) => (
              <tr key={n}>
                <th scope="row" data-label={subject}><Code l={l} v={c.subject} /></th>
                <td data-label={sc(l, "period")}>{when(c)}</td>
                <td data-label={energy ? sc(l, "colRecord") : sc(l, "colKey")}>{energy ? <><Code l={l} v={c.record} /> <span className="vm-secondary">{sc(l, "colRevision")} {c.revision}</span></> : <Code l={l} v={c.key} />}</td>
                {amount(c.amounts).map((v, i) => <td key={i} data-label={sc(l, amountHeads[i])} className="cell-num">{v}</td>)}
              </tr>
            ))}</tbody>
          </table></div>
        )}
      </details>
      <details className="vm-evidence" data-exclusions={d.excluded.length} open={anyBlocks || undefined}>
        <summary>{sc(l, "exclusions", { n: d.excluded.length })}</summary>
        {d.excluded.length === 0 ? <p>{sc(l, "none")}</p> : (
          <div className="table-wrap"><table className="data-table row-list">
            <caption className="visually-hidden">{sc(l, "exclusions", { n: d.excluded.length })}</caption>
            {cols([24, 28, 48])}
            <thead><tr><th scope="col">{subject}</th><th scope="col">{energy ? sc(l, "colDay", { zone }) : sc(l, "period")}</th><th scope="col">{sc(l, "colReasons")}</th></tr></thead>
            <tbody>{d.excluded.map((e, n) => (
              <tr key={n} data-blocks={blocks(d.kind, e) ? "" : undefined}>
                <th scope="row" data-label={subject}><Code l={l} v={e.subject} />{!energy && e.key && <span className="vm-code-line">{sc(l, "colKey")}: <bdi dir="ltr" className="vm-code">{e.key}</bdi></span>}</th>
                <td data-label={sc(l, "period")}>{when(e)}</td>
                <td data-label={sc(l, "colReasons")}><Reasons l={l} kind={d.kind} e={e} /></td>
              </tr>
            ))}</tbody>
          </table></div>
        )}
      </details>
    </>
  );
}

export function DraftPanel({ l, zone, d, org, readiness, attributionHref, opened, onSeal, button, panel }: {
  l: Locale; zone: string; d: Drafted; org: string; readiness: Readiness; attributionHref: string; opened: boolean; onSeal: () => void; button: (e: HTMLButtonElement | null) => void; panel: ReactNode;
}) {
  const reason = useId();
  return (
    <section className="vm-draft" aria-labelledby="vm-draft-title" data-draft={d.digest}>
      <h4 id="vm-draft-title" tabIndex={-1}>{sc(l, "draftTitle")}</h4>
      <Facts rows={[
        [sc(l, "kind"), sc(l, d.kind === "energy" ? "kindEnergy" : "kindQuantity")], [sc(l, "organisation"), <Code key="o" l={l} v={org} />], [sc(l, "period"), period(l, d)],
        [sc(l, "zone"), <Code key="z" l={l} v={zone} />], ...totalsOf(l, d), [sc(l, "citedCount"), <Count key="c" l={l} n={d.citations.length} />], [sc(l, "excludedCount"), <Count key="x" l={l} n={d.excluded.length} />],
      ]} />
      <Fingerprint l={l} digest={d.digest} />
      <h5>{sc(l, "lines")}</h5>
      <Lines l={l} d={d} />
      <Evidence l={l} zone={zone} d={d} />
      <div className="vm-readiness" data-ready={readiness.ready ? "yes" : "no"}>
        {readiness.ready ? <p>{sc(l, "ready")}</p> : <p id={reason}><StatusWord l={l} kind="blocked" />{sc(l, readiness.why!)}</p>}
        {readiness.usePending && <p><a href={attributionHref}>{sc(l, "toAttribution")}</a></p>}
        <button ref={button} type="button" className="live-primary vm-button" data-seal="" aria-disabled={readiness.ready ? undefined : "true"} aria-describedby={readiness.ready ? undefined : reason}
          aria-expanded={readiness.ready ? opened : undefined} aria-controls={opened ? "vm-seal-command" : undefined} onClick={() => { if (readiness.ready) onSeal(); }}>
          {sc(l, "seal")}
        </button>
      </div>
      {opened && <div id="vm-seal-command" className="vm-command">{panel}</div>}
    </section>
  );
}

export function SealedList({ l, data }: { l: Locale; data: SealedPage }) {
  if (data.statements.length === 0) return <p id="vm-sealed-count" tabIndex={-1} className="vm-empty">{sc(l, "sealedNone")}</p>;
  return (
    <>
      <PageLine l={l} id="vm-sealed-count" after={data.after} count={data.statements.length} total={data.total} />
      <div className="table-wrap">
        <table className="data-table row-list vm-sealed">
          <caption className="visually-hidden">{sc(l, "sealedTitle")}</caption>
          {cols([16, 14, 20, 28, 22])}
          <thead><tr>{(["colStatement", "organisation", "period", "colAmount", "colSealed"] as SKey[]).map((k) => <th key={k} scope="col">{sc(l, k)}</th>)}</tr></thead>
          <tbody>{data.statements.map((s) => (
            <tr key={s.id} data-statement={s.id}>
              <th scope="row" data-label={sc(l, "colStatement")}><Code l={l} v={s.id} />
                {s.digest ? <span className="vm-code-line">{sc(l, "fingerprint")}: <bdi dir="ltr" className="vm-code">{shortDigest(s.digest)}</bdi></span> : null}</th>
              <td data-label={sc(l, "organisation")}><Code l={l} v={s.organization} /></td>
              <td data-label={sc(l, "period")}>{period(l, s)}</td>
              <td data-label={sc(l, "colAmount")}>
                {s.lines.length === 0 ? sc(l, "noLine") : s.lines.map((line) => <span key={line.sku} className="vm-result-line"><bdi dir="ltr">{line.quantity} {line.unit}</bdi> <Worded l={l} words={lineWords} code={line.sku} /></span>)}
                {s.withheld > 0 && <p className="vm-secondary" data-withheld="">{sc(l, "withheld", { n: s.withheld })}</p>}
                {s.superseded > 0 && <p data-superseded=""><StatusWord l={l} kind="note" />{sc(l, "superseded", { n: s.superseded })}</p>}
              </td>
              <td data-label={sc(l, "colSealed")}>{s.sealed ? <Stamp l={l} at={s.sealed} /> : vc(l, "notStated")}<span className="vm-code-line"><Code l={l} v={s.actor} /></span></td>
            </tr>
          ))}</tbody>
        </table>
      </div>
    </>
  );
}
