import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { attempt, type AdminClient } from "../../../../service/admin";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { Mono } from "../../../../shared/preservation/parts";
import type { Kind, Summary } from "./api";
import { b, k, members, problemText } from "./copy";
import { useDetail } from "../fx-records/parts";
import { defaultPicks, emptyPicks, focusVersion, mergeSpec, parses, picksFromSpec, picksProblem, readTargets, type Picks } from "./target-fields";
import { Columns, pickError } from "./ColumnPicker";
import { example } from "./examples";
import { commandOf, preparedOf, pretty, proposeValues, refusalOf, specField, specProblem, suggestedId, type Prepared } from "./model";

export type Draft = { kind: Kind; spec: string; supersedes: Summary | null };

const idValid = (v: string) => /^[A-Za-z0-9._:-]{1,128}$/.test(v);

export function describe(l: Locale, link = false) {
  return (err: unknown): ReactNode => {
    const key = refusalOf(err);
    if (!key) return "";
    if (!link) return b.refusal(l, key);
    if (key !== "prerequisite") return b.linkRefusal(l, key);
    return <><p>{b.linkRefusal(l, key)}</p><p><a href={`#/source-data?lang=${l}`}>{b.openRuns(l)}</a></p></>;
  };
}

export async function inspectText(api: AdminClient, kind: Kind, id: string): Promise<string> {
  const out = await api.command(commandOf(kind, "inspect"), id, "", "", {}, { request: attempt().request, key: "" });
  return pretty((kind === "binding" ? out.fields.mapping : out.fields.spec) ?? "");
}

export function SpecView({ l, text }: { l: Locale; text: string }) {
  return <pre dir="ltr" className="live-mono bs-pre" tabIndex={0} aria-label={b.specTitle(l)}>{text}</pre>;
}

export function ProposeForm({ l, api, draft, templates, approved, workspace, revision, onDone, onClose, onSignedOut }: {
  l: Locale; api: AdminClient; draft: Draft; templates: Summary[]; approved: Summary[]; workspace: string; revision: () => Promise<string>; onDone: (id: string) => void; onClose: () => void; onSignedOut: () => void;
}) {
  const { kind } = draft;
  const base = `bs-propose-${kind}`;
  const title = useRef<HTMLHeadingElement>(null);
  const [id, setId] = useState(() => suggestedId(kind, new Date()));
  const [spec, setSpec] = useState(draft.spec);
  const [template, setTemplate] = useState("");
  const [source, setSource] = useState("");
  const [errors, setErrors] = useState<{ id?: string; spec?: string }>({});
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<ReactNode>(null);
  const [prepared, setPrepared] = useState<Prepared | null>(null);
  const binding = kind === "binding";
  const [targets, retryTargets] = useDetail(binding ? "binding-targets" : null, () => readTargets(api));
  const ready = targets.status === "ready" ? targets.value : null;
  const [picks, setPicks] = useState<Picks>(emptyPicks());
  const [pickErr, setPickErr] = useState<{ name: string; text: string } | null>(null);
  const [waiting, setWaiting] = useState(false);
  const [exampleSource, setExampleSource] = useState<string>(focusVersion);
  const seeded = useRef(false);
  useEffect(() => {
    if (!ready || seeded.current) return;
    seeded.current = true;
    if (draft.spec) setPicks(picksFromSpec(draft.spec, ready));
  }, [ready, draft.spec]);
  useEffect(() => { title.current?.focus(); }, [prepared]);
  const chosen = templates.find((x) => x.id === template) ?? null;
  const prepare = async () => {
    if (busy) return;
    const found = { id: idValid(id) ? undefined : b.idInvalid(l), spec: problemText(l, specProblem(spec, kind)) };
    const pickProblem = binding ? picksProblem(ready, picks) : "";
    setErrors(found);
    setPickErr(pickError(l, pickProblem));
    setWaiting(pickProblem === "loading");
    setRefused(null);
    if (found.id || found.spec || pickProblem) return;
    const text = binding ? mergeSpec(spec.trim(), picks) : spec.trim();
    setBusy(true);
    try {
      const out = await api.command(commandOf(kind, "prepare"), id, "", "", { [specField[kind]]: text }, { request: attempt().request, key: "" });
      const got = preparedOf(kind, id, text, out.fields);
      if (got) setPrepared(got); else setRefused(b.unexpected(l));
    } catch (err) {
      setRefused(describe(l)(err) || b.readFailed(l));
    } finally {
      setBusy(false);
    }
  };
  const startFrom = async () => {
    if (!source || busy) return;
    setBusy(true);
    setRefused(null);
    try {
      const text = await inspectText(api, kind, source);
      setSpec(text);
      if (binding && ready) setPicks(picksFromSpec(text, ready));
      setErrors((x) => ({ ...x, spec: undefined }));
    } catch (err) {
      setRefused(describe(l)(err) || b.readFailed(l));
    } finally {
      setBusy(false);
    }
  };
  const heading = draft.supersedes ? `${b.newVersion(l)} · ${draft.supersedes.id}` : b.propose(l, kind);
  const described = (name: string, error?: string) => [`${base}-${name}-hint`, error ? `${base}-${name}-error` : ""].filter(Boolean).join(" ");
  if (prepared) {
    const facts: [string, ReactNode][] = [[b.recordId(l), <Mono v={prepared.id} />], [b.preparation(l), <Mono v={prepared.digest} />]];
    if (kind === "policy") facts.push([b.targetFacts(l), <Mono v={`${prepared.target.contract_revision} · ${prepared.target.billing_revision} · ${prepared.target.target_fingerprint}`} />]);
    if (draft.supersedes) facts.push([b.replaces(l), <Mono v={`${draft.supersedes.id} v${draft.supersedes.version || 1}`} />]);
    if (kind === "policy") facts.push([b.usesTemplate(l), chosen ? <Mono v={chosen.id} /> : b.noTemplate(l)]);
    return (
      <div className="bs-propose">
        <h4 className="pv-panel-title" ref={title} tabIndex={-1}>{heading}</h4>
        <p className="live-note-rule" role="status">{b.prepared(l)}</p>
        <CommandPanel l={l} api={api} command={commandOf(kind, "propose")} target={prepared.id} expected={revision} proposal action={b.propose(l, kind)} refusalTitle={b.refusedTitle(l)}
          fixed={proposeValues(prepared, { supersedes: draft.supersedes, template: chosen })} facts={facts} note={<><p>{b.proposeNote(l)}</p><SpecView l={l} text={pretty(prepared.spec)} /></>} describe={describe(l)}
          final={(err) => refusalOf(err) === "stale"} onSignedOut={onSignedOut} onClose={() => setPrepared(null)} onDone={() => onDone(prepared.id)} />
        <div className="live-buttons"><button type="button" className="service-button-link" onClick={() => setPrepared(null)}>{b.edit(l)}</button></div>
      </div>
    );
  }
  return (
    <form className="pv-panel bs-propose" noValidate aria-busy={busy || undefined} onSubmit={(e) => { e.preventDefault(); void prepare(); }}>
      <h4 className="pv-panel-title" ref={title} tabIndex={-1}>{heading}</h4>
      {refused && <div className="service-summary pv-refusal" role="alert"><h5 className="pv-refusal-title">{b.refusedTitle(l)}</h5>{typeof refused === "string" ? <p>{refused}</p> : refused}</div>}
      <div className="service-field">
        <label htmlFor={`${base}-id`}>{b.recordId(l)}</label>
        {errors.id && <p className="service-field-error" id={`${base}-id-error`}>{errors.id}</p>}
        <input id={`${base}-id`} dir="ltr" value={id} autoComplete="off" spellCheck={false} aria-invalid={!!errors.id || undefined} aria-describedby={described("id", errors.id)} onChange={(e) => { setId(e.target.value); setErrors((x) => ({ ...x, id: undefined })); }} />
        <p className="service-hint" id={`${base}-id-hint`}>{b.recordIdHint(l)}</p>
      </div>
      {kind === "policy" && (
        <div className="service-field">
          <label htmlFor={`${base}-template`}>{b.usesTemplate(l)}</label>
          <select id={`${base}-template`} className="live-select" value={template} aria-describedby={`${base}-template-hint`} onChange={(e) => setTemplate(e.target.value)}>
            <option value="">{b.noTemplate(l)}</option>
            {templates.map((x) => <option key={x.id} value={x.id}>{`⁨${x.id}⁩ v${x.version || 1}`}</option>)}
          </select>
          <p className="service-hint" id={`${base}-template-hint`}>{b.templateHint(l)}</p>
        </div>
      )}
      {!draft.supersedes && approved.length > 0 && (
        <div className="service-field">
          <label htmlFor={`${base}-source`}>{b.startFrom(l)}</label>
          <div className="bs-inline">
            <select id={`${base}-source`} className="live-select" value={source} aria-describedby={`${base}-source-hint`} onChange={(e) => setSource(e.target.value)}>
              <option value="">{b.none(l)}</option>
              {approved.map((x) => <option key={x.id} value={x.id}>{`⁨${x.id}⁩ v${x.version || 1}`}</option>)}
            </select>
            <button type="button" className="live-secondary" aria-disabled={!source || busy || undefined} onClick={() => void startFrom()}>{b.useRecord(l)}</button>
          </div>
          <p className="service-hint" id={`${base}-source-hint`}>{b.startHint(l)}</p>
        </div>
      )}
      {binding && <Columns l={l} base={base} state={targets} onRetry={retryTargets} picks={picks} onPicks={(p) => { setPicks(p); setPickErr(null); if (parses(spec)) setSpec(mergeSpec(spec, p)); }} error={pickErr} />}
      <div className="service-field bs-spec">
        <label htmlFor={`${base}-spec`}>{b.spec(l)}</label>
        {errors.spec && <p className="service-field-error" id={`${base}-spec-error`}>{errors.spec}</p>}
        <textarea id={`${base}-spec`} dir="ltr" rows={16} className="live-mono" value={spec} spellCheck={false} aria-invalid={!!errors.spec || undefined} aria-describedby={described("spec", errors.spec)} onChange={(e) => { setSpec(e.target.value); setErrors((x) => ({ ...x, spec: undefined })); }} />
        <div className="service-hint">
          <p id={`${base}-spec-hint`}>{b.specHint(l, kind)}</p>
          {kind !== "template" && <p>{b.afterToday(l)}</p>}
          {binding && <p>{k.mergeNote(l)}</p>}
          <p className="bs-members-title">{b.required(l)}</p>
          <dl className="bs-members">{members(l, kind).map(([n, d]) => <div key={n}><dt><bdi dir="ltr" className="live-mono">{n}</bdi></dt><dd>{d}</dd></div>)}</dl>
        </div>
        {!spec.trim() && (
          <div className="bs-example">
            {kind === "policy" && (
              <div className="service-field">
                <label htmlFor={`${base}-example-for`}>{b.exampleData(l)}</label>
                <select id={`${base}-example-for`} className="live-select" aria-describedby={`${base}-example-for-hint`} value={exampleSource} onChange={(e) => setExampleSource(e.target.value)}>
                  <option value={focusVersion}>{b.exampleFocus(l)}</option>
                  <option value="synthetic-source-v1">{b.exampleSynthetic(l)}</option>
                </select>
                <p className="service-hint" id={`${base}-example-for-hint`}>{exampleSource === focusVersion ? b.exampleFocusHint(l) : b.exampleSyntheticHint(l)}</p>
              </div>
            )}
            <button type="button" className="live-secondary" onClick={() => {
              if (!binding || !ready) { setSpec(example(kind, workspace, kind === "policy" && exampleSource === focusVersion)); return; }
              const p = picks.version ? picks : defaultPicks(ready);
              setPicks(p);
              setSpec(mergeSpec(example(kind, workspace, p.version === focusVersion), p));
            }}>{b.insertExample(l)}</button>
            <p className="service-hint">{b.exampleNote(l)}</p>
            {binding && <p className="service-hint">{b.exampleFollows(l)}</p>}
          </div>
        )}
      </div>
      {binding && waiting && targets.status !== "ready" && <p className="live-note-rule" role="status">{targets.status === "error" ? k.blockedFailed(l) : k.blockedLoading(l)}</p>}
      <div className="live-buttons">
        <button type="submit" className="live-secondary" aria-disabled={busy || undefined}>{busy ? b.preparing(l) : b.prepare(l)}</button>
        <button type="button" className="service-button-link" onClick={onClose}>{b.close(l)}</button>
      </div>
    </form>
  );
}
