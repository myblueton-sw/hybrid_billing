import { useId, useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { Pending, Proposals, Records, Results, Rights } from "./api";
import { ic, type IKey } from "./interval-copy";
import { offerFor, shortDigest, validAsset, validDay } from "./interval-model";
import { Code, Stamp, Worded } from "./parts";
import { recordStateWords, resultWords, standingWords } from "./words";

export const cols = (widths: number[]) => <colgroup>{widths.map((w, n) => <col key={n} className={"vm-w" + w} />)}</colgroup>;

export function Fingerprint({ l, digest }: { l: Locale; digest: string }) {
  return (
    <div className="vm-fingerprint" data-fingerprint="">
      <p>{ic(l, "fingerprint")}: <bdi dir="ltr" className="vm-code">{shortDigest(digest)}</bdi> · {ic(l, "fingerprintHint")}</p>
      {digest.length > 12 && <details><summary>{ic(l, "showFingerprint")}</summary><p><bdi dir="ltr" className="vm-code">{digest}</bdi></p></details>}
    </div>
  );
}

export function ResultLines({ l, r }: { l: Locale; r: Results }) {
  const one = (label: IKey, code: string) => <span className="vm-result-line">{ic(l, label)} {code ? <Worded l={l} words={resultWords} code={code} /> : ic(l, "notStated")}</span>;
  return <>{one("configuration", r.configuration)}{one("energy", r.energy)}</>;
}

const result = (l: Locale, code: string) => (code ? <Worded l={l} words={resultWords} code={code} /> : ic(l, "notStated"));

export function PageLine({ l, id, after, count, total }: { l: Locale; id: string; after: number; count: number; total: number }) {
  return <p id={id} tabIndex={-1} className="vm-count" role="status">{ic(l, "shown", { from: after + 1, to: after + count, total })}</p>;
}

export function Pager({ l, after, count, total, busy, onTurn }: { l: Locale; after: number; count: number; total: number; busy: boolean; onTurn: (after: number) => void }) {
  const more = after + count < total;
  if (after === 0 && !more) return null;
  const act = (to: number) => () => { if (!busy) onTurn(to); };
  return (
    <div className="vm-pager">
      {after > 0 && <button type="button" className="live-secondary vm-button" aria-disabled={busy ? "true" : undefined} onClick={act(0)}>{ic(l, "firstPage")}</button>}
      {more && <button type="button" className="live-secondary vm-button" aria-disabled={busy ? "true" : undefined} onClick={act(after + count)}>{ic(l, "nextPage")}</button>}
    </div>
  );
}

function ActionCell({ l, p, me, rights, opened, onToggle, button }: {
  l: Locale; p: Pending; me: string; rights: Rights; opened: boolean; onToggle: () => void; button: (e: HTMLButtonElement | null) => void;
}) {
  const offer = offerFor(p, me, rights);
  const label = offer.step === "withdraw" ? ic(l, "withdrawLabel", { id: p.proposal }) : ic(l, "reviewLabel", { id: p.proposal });
  return (
    <>
      {offer.own && <p className="vm-secondary" data-own="">{ic(l, "own")}</p>}
      {offer.step ? (
        <button ref={button} type="button" className="live-secondary vm-button" data-step={offer.step} aria-label={label} aria-expanded={opened} aria-controls={opened ? "vm-decision" : undefined} onClick={onToggle}>
          {ic(l, offer.step === "withdraw" ? "withdraw" : "review")}
        </button>
      ) : offer.why && <p className="vm-secondary" data-why="">{ic(l, offer.why)}</p>}
    </>
  );
}

export function Awaiting({ l, zone, data, me, rights, opened, onToggle, button, panel }: {
  l: Locale; zone: string; data: Proposals; me: string; rights: Rights; opened: string; onToggle: (proposal: string) => void; button: (proposal: string) => (e: HTMLButtonElement | null) => void; panel: (p: Pending) => ReactNode;
}) {
  if (data.proposals.length === 0) return <p id="vm-awaiting-count" tabIndex={-1} className="vm-empty">{ic(l, "awaitingNone")}</p>;
  const open = data.proposals.find((p) => p.proposal === opened);
  return (
    <>
      <PageLine l={l} id="vm-awaiting-count" after={data.after} count={data.proposals.length} total={data.total} />
      <div className="table-wrap">
        <table className="data-table row-list vm-awaiting">
          <caption className="visually-hidden">{ic(l, "awaiting")}</caption>
          {cols([16, 16, 10, 12, 14, 16, 16])}
          <thead><tr>{(["colProposal", "colAsset", "colDayZone", "colProposedBy", "colProposedAt", "colResult", "colAction"] as IKey[]).map((k) => <th key={k} scope="col">{ic(l, k, { zone })}</th>)}</tr></thead>
          <tbody>{data.proposals.map((p) => (
            <tr key={p.proposal} data-proposal={p.proposal} aria-current={p.proposal === opened ? "true" : undefined}>
              <th scope="row" data-label={ic(l, "colProposal")}><Code l={l} v={p.proposal} /></th>
              <td data-label={ic(l, "colAsset")}><Code l={l} v={p.asset} /></td>
              <td data-label={ic(l, "colDayZone", { zone })}><Code l={l} v={p.day} /></td>
              <td data-label={ic(l, "colProposedBy")}><Code l={l} v={p.proposer} /></td>
              <td data-label={ic(l, "colProposedAt")}>{p.proposed ? <Stamp l={l} at={p.proposed} /> : ic(l, "notStated")}</td>
              <td data-label={ic(l, "colResult")}><ResultLines l={l} r={p.results} /></td>
              <td data-label={ic(l, "colAction")}>
                <ActionCell l={l} p={p} me={me} rights={rights} opened={p.proposal === opened} onToggle={() => onToggle(p.proposal)} button={button(p.proposal)} />
              </td>
            </tr>
          ))}</tbody>
        </table>
      </div>
      {open && <div id="vm-decision" className="vm-command" data-decision={open.proposal}>{panel(open)}</div>}
    </>
  );
}

export function Field({ label, value, hint, error, set }: { label: string; value: string; hint: string; error: string; set: (v: string) => void }) {
  const id = useId();
  return (
    <div className="service-field vm-command-field">
      <label htmlFor={id}>{label}</label>
      {error && <p className="service-field-error" id={id + "-error"}>{error}</p>}
      <input id={id} dir="ltr" value={value} spellCheck={false} autoComplete="off" aria-invalid={error ? "true" : undefined}
        aria-describedby={[id + "-hint", error ? id + "-error" : ""].filter(Boolean).join(" ")} onChange={(e) => set(e.target.value)} />
      <p className="service-hint" id={id + "-hint"}>{hint}</p>
    </div>
  );
}

export function ProposeForm({ l, zone, asset, day, onReview }: { l: Locale; zone: string; asset: string; day: string; onReview: (asset: string, day: string) => void }) {
  const [a, setA] = useState(asset), [d, setD] = useState(day);
  const [errors, setErrors] = useState<{ asset?: IKey; day?: IKey }>({});
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const found = { ...(validAsset(a.trim()) ? {} : { asset: "assetError" as IKey }), ...(validDay(d.trim()) ? {} : { day: "dayError" as IKey }) };
    setErrors(found);
    if (!found.asset && !found.day) onReview(a.trim(), d.trim());
  };
  return (
    <form className="vm-command-form" noValidate onSubmit={submit} data-form="propose">
      <Field label={ic(l, "asset")} value={a} hint={ic(l, "assetHint")} error={errors.asset ? ic(l, errors.asset) : ""} set={(v) => { setA(v); setErrors((x) => ({ ...x, asset: undefined })); }} />
      <Field label={ic(l, "day")} value={d} hint={ic(l, "dayHint", { zone })} error={errors.day ? ic(l, errors.day) : ""} set={(v) => { setD(v); setErrors((x) => ({ ...x, day: undefined })); }} />
      <div className="live-buttons"><button type="submit" className="live-primary vm-button">{ic(l, "reviewProposal")}</button></div>
    </form>
  );
}

export function RecordsForm({ l, asset, onShow }: { l: Locale; asset: string; onShow: (asset: string) => void }) {
  const [a, setA] = useState(asset);
  const [wrong, setWrong] = useState(false);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const ok = validAsset(a.trim());
    setWrong(!ok);
    if (ok) onShow(a.trim());
  };
  return (
    <form className="vm-command-form" noValidate onSubmit={submit} data-form="records">
      <Field label={ic(l, "asset")} value={a} hint={ic(l, "assetHint")} error={wrong ? ic(l, "assetError") : ""} set={(v) => { setA(v); setWrong(false); }} />
      <div className="live-buttons"><button type="submit" className="live-secondary vm-button">{ic(l, "showRecords")}</button></div>
    </form>
  );
}

export function RecordsTable({ l, zone, data }: { l: Locale; zone: string; data: Records }) {
  if (data.records.length === 0) return <p id="vm-records-count" tabIndex={-1} className="vm-empty">{ic(l, "recordsNone")}</p>;
  const heads: IKey[] = ["colDayZone", "colRevision", "colState", "colStanding", "colConfiguration", "colEnergy", "colApprovedBy", "colApprovedAt"];
  return (
    <>
      <PageLine l={l} id="vm-records-count" after={data.after} count={data.records.length} total={data.total} />
      <div className="table-wrap">
        <table className="data-table row-list vm-records">
          <caption className="visually-hidden">{ic(l, "records")}</caption>
          {cols([10, 8, 14, 22, 14, 14, 8, 10])}
          <thead><tr>{heads.map((k) => <th key={k} scope="col" className={k === "colRevision" ? "cell-num" : undefined}>{ic(l, k, { zone })}</th>)}</tr></thead>
          <tbody>{data.records.map((r) => (
            <tr key={r.id} data-record={r.id} data-standing={r.standing || undefined}>
              <th scope="row" data-label={ic(l, "colDayZone", { zone })}><Code l={l} v={r.day} />{r.zone && r.zone !== zone && <span className="vm-code-line">{ic(l, "zone")}: <bdi dir="ltr" className="vm-code">{r.zone}</bdi></span>}</th>
              <td data-label={ic(l, "colRevision")} className="cell-num">{r.revision ? <bdi dir="ltr">{r.revision.toLocaleString("en-US")}</bdi> : ic(l, "notStated")}</td>
              <td data-label={ic(l, "colState")}><Worded l={l} words={recordStateWords} code={r.state} /></td>
              <td data-label={ic(l, "colStanding")}>{r.standing ? <Worded l={l} words={standingWords} code={r.standing} /> : r.state === "superseded" ? ic(l, "replaced") : ic(l, "inUse")}</td>
              <td data-label={ic(l, "colConfiguration")}>{result(l, r.results.configuration)}</td>
              <td data-label={ic(l, "colEnergy")}>{result(l, r.results.energy)}</td>
              <td data-label={ic(l, "colApprovedBy")}><Code l={l} v={r.approver} /></td>
              <td data-label={ic(l, "colApprovedAt")}>{r.approved ? <Stamp l={l} at={r.approved} /> : ic(l, "notStated")}</td>
            </tr>
          ))}</tbody>
        </table>
      </div>
    </>
  );
}
