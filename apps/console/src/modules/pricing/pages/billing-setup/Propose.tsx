import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { attempt, type AdminClient } from "../../../../service/admin";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { Mono } from "../../../../shared/preservation/parts";
import type { Kind, Summary } from "./api";
import { b, k, members, problemText } from "./copy";
import { useDetail } from "../fx-records/parts";
import { defaultPicks, emptyPicks, focusVersion, usageVersion, mergeSpec, parses, picksFromSpec, picksProblem, readTargets, type Picks } from "./target-fields";
import { Columns, pickError } from "./ColumnPicker";
import { example } from "./examples";
import { commandOf, preparedOf, pretty, proposeValues, refusalOf, specField, specProblem, suggestedId, type Prepared } from "./model";
import { Button } from "../../../../shared/controls/Button";

import { contractSpec, resale, type Rate } from "./contract-rate";
import { RateFields } from "./RateFields";

export type Draft = { contract?: string; kind: Kind; spec: string; supersedes: Summary | null };

const idValid = (v: string) => /^[A-Za-z0-9._:-]{1,128}$/.test(v);

export function describe(l: Locale, link = false) {
  return (err: unknown): ReactNode => {
    const key = refusalOf(err);
    if (!key) return "";
    if (!link) return b.refusal(l, key);
    if (key !== "prerequisite") return b.linkRefusal(l, key);
    return <><p>{b.linkRefusal(l, key)}</p><p><a href={`#/source-data?lang=${l}&view=rows`}>{b.openRuns(l)}</a></p></>;
  };
}

export async function inspectText(api: AdminClient, kind: Kind, id: string): Promise<string> {
  const out = await api.command(commandOf(kind, "inspect"), id, "", "", {}, { request: attempt().request, key: "" });
  return pretty((kind === "binding" ? out.fields.mapping : out.fields.spec) ?? "");
}

export async function approvalRevision(api: AdminClient, kind: Kind, record: Summary, reviewed: string) {
  const out = await api.command(commandOf(kind, "inspect"), record.id, "", "", {}, {request:attempt().request, key:""});
  const fields = out.fields;
  const spec = kind === "binding" ? fields.mapping : fields.spec;
  if (!spec || pretty(spec) !== reviewed || fields[kind] !== record.id || !record.digest || fields.digest !== record.digest ||
      fields.recorded_state !== "pending" || !out.revision) return "";
  return out.revision;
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
  const [raw, setSpec] = useState(draft.spec);
  const contract = draft.contract ?? "";
  const [read, retry] = useDetail(contract || null, () => api.contract(contract));
  const scope = read.status === "ready" ? resale(read.value, contract) : null;
  const [rate, setRate] = useState<Rate>({ from:"", until:"", method:"pass_through", percent:"", quantum:"", fees:false });
  const spec = contract ? contractSpec(scope, workspace, id, rate) : raw;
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
    if (busy || (contract && !spec)) return;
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
  const guided = scope && <RateFields l={l} scope={scope} rate={rate} change={setRate} locked={!!prepared || busy} />;
  if (prepared) {
    const facts: [string, ReactNode][] = [[b.recordId(l), <Mono v={prepared.id} />], [b.preparation(l), <Mono v={prepared.digest} />]];
    if (kind === "policy") facts.push([b.targetFacts(l), <Mono v={`${prepared.target.contract_revision} · ${prepared.target.billing_revision} · ${prepared.target.target_fingerprint}`} />]);
    if (draft.supersedes) facts.push([b.replaces(l), <Mono v={`${draft.supersedes.id} v${draft.supersedes.version || 1}`} />]);
    if (kind === "policy") facts.push([b.usesTemplate(l), chosen ? <Mono v={chosen.id} /> : b.noTemplate(l)]);
    return (
      <div className="bs-propose">
        <h4 className="pv-panel-title" ref={title} tabIndex={-1}>{draft.supersedes ? heading : <Mono v={prepared.id} />}</h4>
        <p className="live-note-rule" role="status">{b.prepared(l)}</p>
        {guided}
        <CommandPanel l={l} api={api} command={commandOf(kind, "propose")} target={prepared.id} expected={revision} proposal action={b.propose(l, kind)} refusalTitle={b.refusedTitle(l)}
          fixed={proposeValues(prepared, { supersedes: draft.supersedes, template: chosen })} facts={facts} note={<><p>{b.proposeNote(l)}</p><details><summary>{b.specTitle(l)} · <Mono v={prepared.id} /></summary><SpecView l={l} text={pretty(prepared.spec)} /></details></>} describe={describe(l)}
          final={(err) => refusalOf(err) === "stale"} onSignedOut={onSignedOut} onClose={() => setPrepared(null)} onDone={() => onDone(prepared.id)} />
        <div className="live-buttons"><Button type="button" onClick={() => setPrepared(null)}>{b.edit(l)}</Button></div>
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
      {contract ? guided || (read.status === "error" ? <Button type="button" onClick={retry}>{b.readFailed(l)}</Button> : read.status === "ready" ?
        <p role="alert">{l === "ko" ? "단일 재판매 계약과 판매자 청구 대상 클라우드 사용량이 필요합니다." : l === "ar" ? "يلزم عقد إعادة بيع بإصدار واحد واستخدام سحابي يفوتره البائع." : "This form requires a single resale revision with seller-billable cloud usage."}</p> : <p>{b.loading(l)}</p>) : <>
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
            <Button type="button" blocked={!source || busy} onClick={() => void startFrom()}>{b.useRecord(l)}</Button>
          </div>
          <p className="service-hint" id={`${base}-source-hint`}>{b.startHint(l)}</p>
        </div>
      )}
      {binding && <Columns l={l} base={base} state={targets} onRetry={retryTargets} picks={picks} onPicks={(p) => { setPicks(p); setPickErr(null); if (parses(spec)) setSpec(mergeSpec(spec, p)); }} error={pickErr} />}
      <div className="service-field bs-spec">
        <label htmlFor={`${base}-spec`}>{b.spec(l)}</label>
        {errors.spec && <p className="service-field-error" id={`${base}-spec-error`}>{errors.spec}</p>}
        <textarea id={`${base}-spec`} dir="ltr" rows={9} className="live-mono" value={spec} spellCheck={false} aria-invalid={!!errors.spec || undefined} aria-describedby={described("spec", errors.spec)} onChange={(e) => { setSpec(e.target.value); setErrors((x) => ({ ...x, spec: undefined })); }} />
        <div className="service-hint">
          <p id={`${base}-spec-hint`}>{b.specHint(l, kind)}</p>
          {kind !== "template" && <p>{b.afterToday(l)}</p>}
          {binding && <p>{k.mergeNote(l)}</p>}
          <details className="task-guide">
            <summary>{b.required(l)}</summary>
            <dl className="bs-members">{members(l, kind).map(([n, d]) => <div key={n}><dt><bdi dir="ltr" className="live-mono">{n}</bdi></dt><dd>{d}</dd></div>)}</dl>
          </details>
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
            <Button type="button" onClick={() => {
              if (!binding || !ready) { setSpec(example(kind, workspace, kind === "policy" && exampleSource === focusVersion)); return; }
              const p = picks.version ? picks : defaultPicks(ready);
              setPicks(p);
              setSpec(mergeSpec(example(kind, workspace, p.version === focusVersion || p.version === usageVersion), p));
            }}>{b.insertExample(l)}</Button>
            <p className="service-hint">{b.exampleNote(l)}</p>
            {binding && <p className="service-hint">{b.exampleFollows(l)}</p>}
          </div>
        )}
      </div>
      </>}
      {scope && !spec && <p className="service-hint">{l === "ko" ? "적용 기간과 반올림 단위(예: 0.01)를 입력하세요. 목표 마진은 0% 초과 100% 미만입니다." : l === "ar" ? "أدخل الفترة ووحدة التقريب مثل 0.01 والهامش المستهدف بين 0 و100 بالمئة حصراً." : "Enter a date range and rounding unit (e.g. 0.01). Target margin must be above 0% and below 100%."}</p>}
      {binding && waiting && targets.status !== "ready" && <p className="live-note-rule" role="status">{targets.status === "error" ? k.blockedFailed(l) : k.blockedLoading(l)}</p>}
      <div className="live-buttons">
        <Button type="submit" blocked={busy || (!!contract && !spec)}>{busy ? b.preparing(l) : b.prepare(l)}</Button>
        <Button type="button" onClick={onClose}>{b.close(l)}</Button>
      </div>
    </form>
  );
}
