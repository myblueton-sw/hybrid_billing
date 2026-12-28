import { useMemo, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { Mono } from "../../../../shared/preservation/parts";
import { usePages, type Pager } from "../../../organizations/pages/organizations/use-pages";
import { countOf } from "../../../organizations/pages/organizations/live-model";
import { countText, MoreBar } from "../../../organizations/pages/organizations/filters";
import { Detail as DetailView, Facts, Table, useDetail, type Col } from "../fx-records/parts";
import { normalizeReads } from "../../../sources/pages/normalized-runs/api";
import type { Detail, Kind, PricingReads, Summary } from "./api";
import { b, k } from "./copy";
import { commitmentBinding, commitmentPolicy } from "./contract-rate";
import { consumedOnFocus } from "./target-fields";
import { canApprove, commandOf, dayProblem, linkableRuns, periodStartOf, refusalOf } from "./model";
import { approvalRevision, describe, inspectText, ProposeForm, SpecView, type Draft } from "./Propose";
import { Button } from "../../../../shared/controls/Button";

export type Ctx = { l: Locale; api: AdminClient; reads: PricingReads; me: string; workspace: string; revision: () => Promise<string>; onSignOut: () => void; onDenied: (e: unknown) => boolean };

type Got<T> = { ok: true; value: T } | { ok: false; error: unknown };
const settle = <T,>(load: () => Promise<T>) => async (): Promise<Got<T>> => { try { return { ok: true, value: await load() }; } catch (error) { return { ok: false, error }; } };

const num = (label: string, text: string) => <td className="cell-num" data-label={label}><bdi dir="ltr" className="cell-id">{text}</bdi></td>;

function Problem({ l, text, onRetry }: { l: Locale; text?: ReactNode; onRetry?: () => void }) {
  return <div className="live-error" role="alert">{typeof text === "string" || !text ? <p>{text || b.readFailed(l)}</p> : text}{onRetry && <Button type="button" onClick={onRetry}>{b.tryAgain(l)}</Button>}</div>;
}

function List({ l, pager, kind, open, onOpen }: { l: Locale; pager: Pager<Summary>; kind: Kind; open: string; onOpen: (id: string) => void }) {
  if (!pager.current || pager.status === "loading") return <p className="live-meta" role="status">{b.loading(l)}</p>;
  if (pager.status === "error") return <Problem l={l} onRetry={pager.retry} />;
  if (pager.rows.length === 0) return <p className="live-empty">{b.empty(l, kind)}</p>;
  const cols: Col[] = [{ label: b.colId(l) }, { label: b.colVersion(l), num: true, col: "count" }, { label: b.colState(l), col: "state" }, { label: b.colFrom(l), col: "date" }, { label: b.colTo(l), col: "date" }, { label: b.colProposer(l) }, { label: b.open(l) }];
  return (
    <>
      <p className="live-meta">{countText(l, countOf(pager))}</p>
      <Table cols={cols}>{pager.rows.map((r) => (
        <tr key={r.id} aria-current={open === r.id ? "true" : undefined}>
          <th scope="row"><Mono v={r.id} /></th>
          {num(b.colVersion(l), r.version ? String(r.version) : "—")}
          <td data-label={b.colState(l)}>{b.state(l, r.state)}</td>
          <td data-label={b.colFrom(l)}><Mono v={r.from} /></td>
          <td data-label={b.colTo(l)}><Mono v={r.to} /></td>
          <td data-label={b.colProposer(l)}><Mono v={r.proposedBy} /></td>
          <td data-label={b.open(l)}><Button type="button" onClick={() => onOpen(r.id)}>{b.open(l)}<span className="sr-only"> {r.id}</span></Button></td>
        </tr>
      ))}</Table>
      <MoreBar l={l} next={pager.next} stopped={false} status={pager.status} count="" compact={false} onMore={pager.more} />
    </>
  );
}

function DetailFacts({ l, d }: { l: Locale; d: Detail }) {
  const ref = (r: Detail["supersedes"]) => (r ? <Mono v={`${r.id}${r.version ? " v" + r.version : ""}`} /> : b.none(l));
  const decided = (x: Detail["approval"]) => (x ? <><Mono v={x.actor} /> · <Mono v={x.at} /> · <span dir="auto">{x.reason}</span></> : b.none(l));
  const rows: [string, ReactNode][] = [[b.colState(l), b.state(l, d.state)], [b.digest(l), <Mono v={d.digest} />], [b.family(l), <Mono v={d.family} />]];
  if (d.scope) rows.push([b.scope(l), <Mono v={`${d.scope.customer} · ${d.scope.entity} · ${d.scope.contract} · ${d.scope.billingProfile}`} />]);
  if (d.target) rows.push([b.target(l), b.current(l, d.target.current)], [b.currencyPath(l), <Mono v={`${d.target.currency} · ${d.target.path}`} />]);
  rows.push([b.supersedes(l), ref(d.supersedes)], [b.supersededBy(l), ref(d.supersededBy)]);
  if (d.kind === "policy") rows.push([b.template(l), ref(d.template)]);
  rows.push([b.approval(l), decided(d.approval)]);
  if (d.revocation) rows.push([b.revocation(l), decided(d.revocation)]);
  return <Facts rows={rows} />;
}

function Rules({ l, d }: { l: Locale; d: Detail }) {
  if (d.rules.length === 0) return null;
  const cols = b.ruleCols(l);
  return (
    <>
      <h4>{b.rules(l)}</h4>
      <Table cols={cols.map((label) => ({ label }))}>{d.rules.map((r) => (
        <tr key={r.id}><th scope="row"><Mono v={r.id} /></th><td data-label={cols[1]}><Mono v={r.level} /></td><td data-label={cols[2]}><Mono v={r.type} /></td><td data-label={cols[3]}><Mono v={r.source} /></td></tr>
      ))}</Table>
    </>
  );
}

function Mapping({ l, d }: { l: Locale; d: Detail }) {
  const m = d.mapping;
  if (!m) return null;
  return (
    <>
      <h4>{b.mapping(l)}</h4>
      <Facts rows={[[b.provider(l), <Mono v={`${m.provider} · ${m.sourceVersion} · ${m.mappingRevision}`} />], [b.accounts(l), <Mono v={m.accounts.join(", ")} />],
        [b.classes(l), <Mono v={Object.entries(m.classes).map(([k, v]) => `${k} → ${v}`).join(", ")} />], [b.usage(l), m.usage ? <Mono v={m.usage} /> : b.none(l)], ...(consumedOnFocus(m.sourceVersion, m.fields) ? [[k.role(l, "quantity"), k.consumedFact(l)] as [string, string]] : [])]} />
      <Table cols={b.fieldCols(l).map((label) => ({ label }))}>
        {Object.entries(m.fields).sort().map(([k, v]) => <tr key={k}><th scope="row"><Mono v={k} /></th><td data-label={b.fieldCols(l)[1]}><Mono v={v} /></td></tr>)}
      </Table>
    </>
  );
}

function Links({ l, d }: { l: Locale; d: Detail }) {
  const cols = b.linkCols(l);
  return (
    <>
      <h4>{b.links(l)}</h4>
      {d.links.length === 0 ? <p className="live-empty">{b.noLinks(l)}</p> : (
        <Table cols={cols.map((label, i) => ({ label, num: i === 4, col: i === 2 || i === 3 ? "date" : i === 4 ? "count" : undefined }))}>
          {d.links.map((k) => (
            <tr key={k.run + k.from}>
              <th scope="row"><Mono v={k.run} /></th>
              <td data-label={cols[1]}><Mono v={k.account} /></td>
              <td data-label={cols[2]}><Mono v={k.from} /></td>
              <td data-label={cols[3]}><Mono v={k.to} /></td>
              {num(cols[4], k.bindingVersion ? String(k.bindingVersion) : "—")}
              <td data-label={cols[5]}><Mono v={k.actor} /></td>
            </tr>
          ))}
        </Table>
      )}
    </>
  );
}

function LinkPanel({ ctx, d, onClose, onDone }: { ctx: Ctx; d: Detail; onClose: () => void; onDone: () => void }) {
  const { l, api, revision, onSignOut } = ctx;
  const [runs, retry] = useDetail(`runs|${d.id}`, () => normalizeReads(api).runs(null, 0, 100));
  const [run, setRun] = useState("");
  if (runs.status !== "ready") return runs.status === "error" ? <Problem l={l} onRetry={retry} /> : <p className="live-meta" role="status">{b.loading(l)}</p>;
  const rows = linkableRuns(runs.value.rows, d.mapping?.provider ?? "", d.mapping?.sourceVersion ?? "");
  if (rows.length === 0) return <Problem l={l} text={<><p>{b.noRuns(l)}</p><p><a href={`#/source-data?lang=${l}&view=rows`}>{b.openRuns(l)}</a></p></>} />;
  const picked = rows.find((r) => r.run === run) ?? null;
  return (
    <div className="pv-panel bs-link">
      <div className="service-field">
        <label htmlFor={`bs-link-run-${d.id}`}>{b.run(l)}</label>
        <select id={`bs-link-run-${d.id}`} className="live-select" value={run} aria-describedby={`bs-link-run-${d.id}-hint`} onChange={(e) => setRun(e.target.value)}>
          <option value="">{b.none(l)}</option>
          {rows.map((r) => <option key={r.run} value={r.run}>{`⁨${r.period}⁩ · ⁨${r.scope}⁩ · ⁨${r.run}⁩`}</option>)}
        </select>
        <p className="service-hint" id={`bs-link-run-${d.id}-hint`}>{b.runHint(l)}</p>
      </div>
      {picked && (
        <CommandPanel key={picked.run} l={l} api={api} command="charge_link.record" target={d.id} expected={revision} proposal={false} action={b.link(l)} refusalTitle={b.refusedTitle(l)}
          fixed={{ run: picked.run }} initial={{ period: periodStartOf(picked.period) }}
          fields={[{ name: "period", label: b.period(l), kind: "text", hint: b.periodHint(l), width: "short" }]}
          check={(name, value) => (name === "period" && value && dayProblem(value) ? b.dayInvalid(l) : "")}
          describe={describe(l, true)} note={<p>{b.linkLead(l)}</p>} facts={[[b.one(l, "binding"), <Mono v={d.id} />], [b.run(l), <Mono v={`${picked.period} · ${picked.scope} · ${picked.run}`} />]]}
          onSignedOut={onSignOut} onClose={onClose} onDone={onDone} />
      )}
    </div>
  );
}

function CommitmentSource({ctx, d, close, done}: {ctx: Ctx; d: Detail; close: () => void; done: (id: string) => void}) {
  const {l, api, workspace, revision, onSignOut} = ctx;
  const [runs, retry] = useDetail(d.id, () => normalizeReads(api).runs(null, 0, 100));
  const [run, setRun] = useState("");
  if (runs.status !== "ready") return runs.status === "error" ? <Problem l={l} onRetry={retry}/> : <p role="status">{b.loading(l)}</p>;
  const rows = runs.value.rows.filter(r => commitmentBinding(d,r));
  const selected = rows.find(r => r.run === run);
  return <>
    <label className="service-field">{b.run(l)}
      <select className="live-select" value={run} onChange={e => setRun(e.target.value)}>
        <option value="">{b.none(l)}</option>
        {rows.map(r => <option key={r.run} value={r.run}>{[r.period,r.provider,r.scope,r.run].join(" · ")}</option>)}
      </select>
    </label>
    <p>{l === "ko" ? "최근 100건 중 계약 기간 내 FOCUS 1.2 실행입니다. 이 고객의 약정 사용량만 포함된 계정을 선택하세요." : l === "ar" ? "اختر حساباً يضم استخدام التزامات هذا العميل فقط من تشغيلات FOCUS 1.2 ضمن فترة العقد في أول 100 نتيجة." : "FOCUS 1.2 runs within the policy period from the first 100 results. Choose an account containing only this customer’s commitment usage."}</p>
    {!rows.length && <a href={`#/source-data?lang=${l}&view=rows`}>{b.openRuns(l)}</a>}
    {selected && <ProposeForm key={run} l={l} api={api} draft={{kind:"binding", spec:commitmentBinding(d,selected), supersedes:null}}
      templates={[]} approved={[]} workspace={workspace} revision={revision} onSignedOut={onSignOut} onClose={close} onDone={done}/>}
  </>;
}

function RecordBody({ ctx, kind, d, spec, onRetrySpec, approved, templates, onChanged, onSaid, onProposed }: {
  ctx: Ctx; kind: Kind; d: Detail; spec: { status: string; text: string; error: unknown }; onRetrySpec: () => void; approved: Summary[]; templates: Summary[];
  onChanged: () => void; onSaid: (text: string) => void; onProposed: (id: string) => void;
}) {
  const { l, api, me, workspace, revision, onSignOut } = ctx;
  const [action, setAction] = useState<"" | "approve" | "link" | "version" | "commitment">("");
  const decision = canApprove(d, me);
  const toggle = (a: typeof action) => setAction(action === a ? "" : a);
  const ready = spec.status === "ready";
  const draft: Draft = { kind, spec: spec.text, supersedes: d };
  return (
    <>
      <DetailFacts l={l} d={d} />
      <Rules l={l} d={d} />
      <Mapping l={l} d={d} />
      {kind === "binding" && <Links l={l} d={d} />}
      <details open={decision === "offer"}><summary>{b.specTitle(l)}</summary>
      {spec.status === "loading" && <p className="live-meta" role="status">{b.specLoading(l)}</p>}
      {spec.status === "error" && <Problem l={l} text={<><p>{describe(l)(spec.error) || b.readFailed(l)}</p>{decision === "offer" && <p>{b.specUnread(l)}</p>}</>} onRetry={onRetrySpec} />}
      {ready && <SpecView l={l} text={spec.text} />}
      </details>
      <div className="live-buttons bs-actions">
        {decision === "offer" && ready && <Button type="button" aria-expanded={action === "approve"} onClick={() => toggle("approve")}>{b.approveKind(l, kind)}</Button>}
        {kind === "policy" && d.state === "approved" && d.target?.current === "matched" &&
          <a href={`#/billing-runs?view=charges&policy=${encodeURIComponent(d.id)}&lang=${l}`}>{l === "ko" ? "이 요율로 청구액 계산" : l === "ar" ? "احتساب الرسوم بهذه التعرفة" : "Calculate charges with this rate"}</a>}
        {kind === "policy" && d.state === "approved" && d.target?.current === "matched" && ready && commitmentPolicy(spec.text) &&
          <Button type="button" aria-expanded={action === "commitment"} onClick={() => toggle("commitment")}>{l === "ko" ? "약정 사용량 연결" : l === "ar" ? "ربط استخدام الالتزامات" : "Bind commitment usage"}</Button>}
        {kind === "binding" && d.state === "approved" && <Button type="button" aria-expanded={action === "link"} onClick={() => toggle("link")}>{b.link(l)}</Button>}
        {d.state !== "revoked" && ready && <Button type="button" aria-expanded={action === "version"} onClick={() => toggle("version")}>{b.newVersion(l)}</Button>}
      </div>
      {decision === "self" && <p className="live-meta">{b.approveSelf(l)}</p>}
      {action === "approve" && decision === "offer" && ready && (
        <CommandPanel l={l} api={api} command={commandOf(kind, "approve")} target={d.id} expected={() => approvalRevision(api, kind, d, spec.text)} proposal={false} approving action={b.approveKind(l, kind)} refusalTitle={b.refusedTitle(l)}
          fixed={{ digest: d.digest }} facts={[[b.one(l, kind), <Mono v={d.id} />], [b.digest(l), <Mono v={d.digest} />], [b.colProposer(l), <Mono v={d.proposedBy} />]]}
          note={<><p>{b.approveNeeds(l)}</p><SpecView l={l} text={spec.text} /></>}
          describe={describe(l)} final={(err) => ["stale", "self"].includes(refusalOf(err))} onSignedOut={onSignOut}
          onClose={() => setAction("")} onDone={() => { setAction(""); onSaid(b.approved(l)); onChanged(); }} />
      )}
      {action === "link" && <LinkPanel ctx={ctx} d={d} onClose={() => setAction("")} onDone={() => { setAction(""); onSaid(b.linked(l)); onChanged(); }} />}
      {action === "commitment" && <CommitmentSource ctx={ctx} d={d} close={() => setAction("")} done={(id) => {
        setAction("");
        location.hash = `#/rates?view=setup&record=binding&binding=${encodeURIComponent(id)}&lang=${l}`;
      }}/>}
      {action === "version" && ready && (
        <ProposeForm l={l} api={api} draft={draft} templates={templates} approved={approved} workspace={workspace} revision={revision} onSignedOut={onSignOut}
          onClose={() => setAction("")} onDone={(id) => { setAction(""); onProposed(id); }} />
      )}
    </>
  );
}

export function KindView({ ctx, kind, turn, onChanged, onSaid, contract, binding }: { contract: string; binding: string; ctx: Ctx; kind: Kind; turn: number; onChanged: () => void; onSaid: (text: string) => void }) {
  const { l, api, reads, workspace, revision, onSignOut, onDenied } = ctx;
  const fetch = useMemo(() => reads.list(kind), [reads, kind]);
  const pager = usePages<Summary>(`${kind}|${turn}`, fetch, onDenied);
  const templates = usePages<Summary>(kind === "policy" ? `t|${turn}` : null, reads.list("template"), onDenied);
  const [open, setOpen] = useState(binding);
  const [creating, setCreating] = useState(!!contract);
  const [detail, retry] = useDetail(open ? `${kind}|${open}|${turn}` : null, settle(reads.detail(kind, open)));
  const [spec, retrySpec] = useDetail(open ? `${kind}|${open}|${turn}|spec` : null, settle(() => inspectText(api, kind, open)));
  const approvedTemplates = templates.rows.filter((x) => x.state === "approved");
  const approved = pager.rows.filter((x) => x.state === "approved");
  const specState = spec.status === "ready" ? (spec.value.ok ? { status: "ready", text: spec.value.value, error: null } : { status: "error", text: "", error: spec.value.error }) : { status: spec.status, text: "", error: null };
  const proposed = (id: string) => { setCreating(false); onSaid(b.proposed(l)); setOpen(id); onChanged(); };
  return (
    <section className="section-rule bs-kind" aria-labelledby={`bs-${kind}-title`}>
      <h2 id={`bs-${kind}-title`} tabIndex={-1}>{b.kinds(l, kind)}</h2>
      <p className="bs-lead">{b.kindLead(l, kind)}</p>
      {kind === "policy" && !creating && <p><a href={`#/contracts?lang=${l}`}>{l === "ko" ? "계약에서 요율 설정" : l === "ar" ? "ضبط التعرفة من العقود" : "Set rates from a contract"}</a></p>}
      {!creating && <List l={l} pager={pager} kind={kind} open={open} onOpen={(id) => { setOpen(id); setCreating(false); }} />}
      {!creating && <div className="live-buttons"><Button type="button" onClick={() => { setCreating(true); setOpen(""); }}>{b.propose(l, kind)}</Button></div>}
      {creating && <ProposeForm l={l} api={api} draft={{ kind, contract, spec: "", supersedes: null }} templates={approvedTemplates} approved={approved} workspace={workspace} revision={revision} onSignedOut={onSignOut}
        onClose={() => setCreating(false)} onDone={proposed} />}
      {open && (
        <DetailView l={l} id={`bs-${kind}-detail-${open}`} title={<>{b.one(l, kind)} <Mono v={open} /></>} state={detail} onRetry={retry} onClose={() => setOpen("")}>
          {(got) => got.ok
            ? <RecordBody key={got.value.id} ctx={ctx} kind={kind} d={got.value} spec={specState} onRetrySpec={retrySpec} approved={approved} templates={approvedTemplates} onChanged={onChanged} onSaid={onSaid} onProposed={proposed} />
            : <Problem l={l} onRetry={retry} />}
        </DetailView>
      )}
    </section>
  );
}
