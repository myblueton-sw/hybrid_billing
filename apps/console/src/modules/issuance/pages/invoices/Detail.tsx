import { chargeDifference } from "../../../calculation/pages/billing-runs/explain-model";
import { matchesInspection } from "../../../calculation/pages/billing-runs/workspace";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { StateView } from "../../../../shared/state-view/StateView";
import { loadDocuments, loadLines, loadRunRows, problemOf, type DraftReader, type Inspection, type Problem, type Reader, type RunRead, type Summary } from "./api";
import { listHref as handoffsHref } from "../../../delivery/pages/handoffs/model";
import { reviewOf, runStateOf, customerName, lineSums, listHref, monthHref, runLinkOf, withName, type RunLink } from "./model";
import { useInvoiceCopy } from "./copy";
import { Amount, ChargeLink, Ltr, ReviewBadge, RunCell } from "./Parts";
import { ListProblem } from "./List";
import { loadExplanation, type Explanation } from "../../../calculation/pages/billing-runs/explain-api";
import { ServiceCharges } from "../../../calculation/pages/billing-runs/ServiceCharges";
import { serviceCharges } from "../../../calculation/pages/billing-runs/service-charges";
import { sumDecimals } from "../../../calculation/pages/claim-history/model";
import "../../../calculation/pages/billing-runs/explain.css";
import { RecordIssued } from "./Record";
import { CorrectionsSection } from "./Corrections";

export type DetailPhase = { kind: "loading" } | { kind: "loaded"; row: Summary; inspection: Inspection; revision: string; docs: readonly Summary[] } | { kind: "problem"; problem: Problem };

const stamp = (v: string | undefined) => (v ? v.replace("T", " ").replace(/(\.\d+)?Z$/, " UTC") : "");

function Facts({ l, row, inspection }: { l: Locale; row: Summary; inspection: Inspection }) {
  const { t } = useInvoiceCopy();
  const review = inspection.review;
  const due = inspection.coverage;
  const facts: [string, ReactNode][] = [
    [t(l, "factCustomer"), <span dir="auto">{customerName(row)}</span>],
    [t(l, "factMonth"), <Ltr v={row.period} />],
    [t(l, "factTotal"), <Amount amount={inspection.total} currency={inspection.currency} />],
    [t(l, "factReview"), <ReviewBadge l={l} row={row} />],
    [t(l, "factSubmitter"), <Ltr v={inspection.submitter} />],
    [t(l, "factSubmitted"), inspection.submitted_at ? <Ltr v={stamp(inspection.submitted_at)} /> : <span className="i01-muted">{t(l, "notRecorded")}</span>],
  ];
  if (review) facts.push([t(l, "factReviewer"), <Ltr v={review.actor} />], [t(l, "factReviewed"), <Ltr v={stamp(review.reviewed_at)} />]);
  if (due) facts.push([t(l, "factIssue"), <Ltr v={due.issue_date} />], [t(l, "factDue"), <Ltr v={due.due_date} />], [t(l, "factTerm"), t(l, "netDays", { n: due.net_days })]);
  if (inspection.self_number && inspection.self_issued) {
    facts.push([l === "ko" ? "자체 발행 번호" : l === "ar" ? "رقم الإصدار الذاتي" : "Internal invoice number", <Ltr v={inspection.self_number} />],
      [l === "ko" ? "발행 기록일 (UTC)" : l === "ar" ? "تاريخ تسجيل الإصدار (UTC)" : "Issue recorded (UTC)", <Ltr v={inspection.self_issued} />]);
  }
  if (inspection.portal_number && inspection.portal_issued) {
    facts.push([l === "ko" ? "고객 포털 청구서 번호" : l === "ar" ? "رقم الفاتورة في بوابة العميل" : "Customer portal invoice number", <Ltr v={inspection.portal_number} />],
      [l === "ko" ? "발행 기록일 (UTC)" : l === "ar" ? "تاريخ تسجيل الإصدار (UTC)" : "Issue recorded (UTC)", <Ltr v={inspection.portal_issued} />]);
  }
  const renderFact = ([k, v]: [string, ReactNode]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>;
  const auditEnd = review ? 8 : 6;
  return <>
    <dl className="i01-facts">{facts.slice(0, 4).map(renderFact)}{facts.slice(auditEnd).map(renderFact)}</dl>
    <details className="i01-audit">
      <summary>{t(l, "reviewHistory")}</summary>
      <dl className="i01-facts">{facts.slice(4, auditEnd).map(renderFact)}</dl>
    </details>
  </>;
}

function Lines({ l, inspection, more, onMore, summarized }: { summarized?: boolean; l: Locale; inspection: Inspection; more: "idle" | "busy" | "failed"; onMore: () => void }) {
  const { t } = useInvoiceCopy();
  return (
    <section className="i01-block" aria-labelledby="i01-lines-title">
      <h3 id="i01-lines-title">{t(l, "linesHead")}</h3>
      <div className="table-wrap i01-lines-wrap" tabIndex={0} role="region" aria-labelledby="i01-lines-title">
        <table className="data-table row-list i01-lines-table">
          <thead><tr>
            <th scope="col">{t(l, "colDescription")}</th>
            <th scope="col">{t(l, "itemType")}</th>
            <th scope="col" className="cell-num">{t(l, "colAmount")}</th>
          </tr></thead>
          <tbody>
            {inspection.lines.map((line) => (
              <tr key={line.index}>
                <th scope="row" data-label={t(l, "colDescription")}>
                  <bdi dir="auto">{line.text}</bdi>
                  <small>{t(l, "colLine")} <Ltr v={line.index + 1} /></small>
                </th>
                <td data-label={t(l, "itemType")}>{t(l, line.tax ? "taxLine" : "chargeLine")}</td>
                <td className="cell-num" data-label={t(l, "colAmount")}><Amount amount={line.amount} currency={inspection.currency} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="i01-text i01-muted">{t(l, "traceNote")}</p>
      {!summarized && <LineSums l={l} inspection={inspection} />}
      <p className="i01-count" role="status">{inspection.next ? t(l, "linesOf", { n: inspection.lines.length, total: inspection.count }) : t(l, "linesAll", { total: inspection.count })}</p>
      {more === "failed" && <p className="i01-error" role="alert">{t(l, "moreFailed")}</p>}
      {inspection.next && <Button busy={more === "busy"} onClick={onMore}>{t(l, "moreLines")}</Button>}
    </section>
  );
}

function LineSums({ l, inspection }: { l: Locale; inspection: Inspection }) {
  const { t } = useInvoiceCopy();
  if (inspection.next) return <p className="i01-muted i01-text">{t(l, "sumsWait")}</p>;
  const sums = lineSums(inspection.lines, inspection.total);
  const exact = (v: string) => <Amount amount={v} currency={inspection.currency} />;
  return (
    <div className="i01-sums" aria-labelledby="i01-sums-title">
      <h4 id="i01-sums-title">{t(l, "sumsHead")}</h4>
      <dl className="i01-sum-list">
        <div><dt>{t(l, "sumNet")}</dt><dd>{exact(sums.net)}</dd></div>
        <div><dt>{t(l, "sumTax")}</dt><dd>{exact(sums.tax)}</dd></div>
        <div className="i01-sum-total"><dt>{t(l, "sumTotal")}</dt><dd>{exact(sums.total)}</dd></div>
      </dl>
      {!sums.matches && <p className="i01-unknown">{t(l, "sumMismatch")}</p>}
    </div>
  );
}

function Evidence({ l, row, inspection }: { l: Locale; row: Summary; inspection: Inspection }) {
  const { t } = useInvoiceCopy();
  const facts: [string, string | undefined][] = [
    [t(l, "evDocument"), row.draft], [t(l, "evDigest"), inspection.digest], [t(l, "evContract"), row.contract], [t(l, "evCandidate"), row.candidate],
    [t(l, "evFinal"), inspection.final_request], [t(l, "evConfiguration"), inspection.configuration],
  ];
  return (
    <details className="i01-block i01-evidence">
      <summary>{t(l, "evidence")}</summary>
      <dl className="i01-facts">{facts.filter(([, v]) => !!v).map(([k, v]) => <div key={k}><dt>{k}</dt><dd><Ltr v={v!} /></dd></div>)}</dl>
    </details>
  );
}

export function DocumentBody({ embedded, l, row, inspection, link, query, more, onMore, action, corrections, explanation }: {
  l: Locale; row: Summary; inspection: Inspection; link: RunLink; query: URLSearchParams; more: "idle" | "busy" | "failed"; onMore: () => void; embedded?: boolean; action: ReactNode; corrections?: ReactNode; explanation?: Explanation;
}) {
  const { t } = useInvoiceCopy();
  const totals = lineSums(inspection.lines, inspection.total);
  const top = explanation?.top;
  const run = link.kind === "item" ? link.row : null;
  const adjusted = run?.adjusted;
  const base = top?.charge[0];
  const net = adjusted?.[0];
  const aligned = run && top && link.kind==="item" && link.cycle===explanation?.cycle &&
    run.customer===row.customer_id && run.contract===row.contract && run.candidates.length===1 &&
    run.candidates[0].id===row.candidate && run.candidates[0].digest===top.candidates[0]?.digest &&
    run.charge.length===1 && run.charge[0].currency===inspection.currency && base &&
    sumDecimals([run.charge[0].amount])===sumDecimals([base.amount]);
  const delta = aligned && adjusted?.length===1 && net && net.currency===inspection.currency &&
    sumDecimals([net.amount])===totals.net ? chargeDifference(net.amount,base.amount) : null;
  const providers = explanation?.lines && top && !run?.adjustmentBlocked && !top.adjustmentBlocked && row.candidate && row.digest === inspection.digest &&
    !inspection.next && totals.matches && top.customer === row.customer_id && top.contract === row.contract &&
    explanation.period === row.period && top.candidates.length === 1 && top.candidates[0].id === row.candidate &&
    top.charge.length === 1 && top.charge[0].currency === inspection.currency && (adjusted ? delta!==null : sumDecimals([top.charge[0].amount]) === totals.net)
    ? serviceCharges(explanation, explanation.lines.items, explanation.lines.next) : null;
  const lines = <Lines summarized={!!providers?.length} l={l} inspection={inspection} more={more} onMore={onMore} />;
  return (
    <>
      <section className="i01-block" aria-labelledby="i01-title">
        <h2 id="i01-title" className="i01-title" tabIndex={-1} dir="auto">{customerName(row)} · <bdi>{row.period}</bdi></h2>
        <Facts l={l} row={row} inspection={inspection} />
        <p className="i01-muted i01-text">{inspection.self_number
          ? l === "ko" ? "데모에서 자체 발행했습니다. 고객 포털 공개 여부는 별도로 확인하세요." : l === "ar" ? "أُصدرت الفاتورة في البيئة التجريبية. تحقق من النشر في بوابة العميل بشكل منفصل." : "Issued in the demo. Check customer portal publication separately."
          : t(l, "synthetic")}</p>
      </section>
      {providers?.length && explanation ? <>
        <ServiceCharges l={l} data={explanation} providers={providers} exact={false} monthly />
        {delta && sumDecimals([delta])!=="0" && <div className="statement-fees">
          {l==="ko"?"승인된 조정":l==="ar"?"التسويات المعتمدة":"Approved adjustments"}
          <Amount amount={delta} currency={inspection.currency}/>
        </div>}
        <LineSums l={l} inspection={inspection} />
        <details className="i01-block">
          <summary>{l === "ko" ? "문서 원본 항목" : l === "ar" ? "بنود المستند الأصلية" : "Original document lines"}</summary>
          {lines}
        </details>
      </> : lines}
      {embedded ? action : <div className="i01-two">
        <section className="i01-block" aria-labelledby="i01-charge-title">
          <h3 id="i01-charge-title">{t(l, "chargeHead")}</h3>
          {row.contract ? (
            <>
              <p className="i01-text">{t(l, "chargeText", { customer: customerName(row), period: row.period })}</p>
              {link.kind === "item" && link.row.charge.length > 0 && (
                <p className="i01-charge-amount">{t(l, "chargeAmount")} {link.row.charge.map((m) => <Amount key={m.currency} amount={m.amount} currency={m.currency} />)}</p>
              )}
              <p><ChargeLink l={l} row={row} query={query} /></p>
              <p className="i01-text i01-muted">{t(l, "compare")}</p>
            </>
          ) : <p className="i01-unknown">{t(l, "noCharge")}</p>}
        </section>
        <section className="i01-block" aria-labelledby="i01-run-title" data-i01-section="run">
          <h3 id="i01-run-title">{t(l, "runHead")}</h3>
          <p><RunCell l={l} link={link} /></p>
          {link.kind !== "no_run" && <p><a href={monthHref(row.period, query)}>{t(l, "runMonth", { period: row.period })}</a></p>}
          {reviewOf(row) === "issued" && runStateOf(link) === "recorded" && (
            <p><a href={handoffsHref(query, { period: row.period, customer: row.customer_id })}>{t(l, "handoffs")}</a></p>
          )}
          {action}
        </section>
      </div>}
      {corrections}
      <Evidence l={l} row={row} inspection={inspection} />
    </>
  );
}

export function DetailPage({ onRecording, review, l, client, reader, api, id, query, names, user, onPhase, expected }: {
  onRecording?: (open:boolean)=>void; review?: (row:Summary, refresh:()=>void)=>ReactNode; expected?: Summary;
  l: Locale; client: DraftReader; reader: Reader; api: AdminClient; id: string; query: URLSearchParams; names: ReadonlyMap<string, string>; user: string; onPhase: (p: DetailPhase, run: RunRead | null) => void;
}) {
  const { t } = useInvoiceCopy();
  const [phase, setPhase] = useState<DetailPhase>({ kind: "loading" });
  const [explanation, setExplanation] = useState<Explanation>();
  const [run, setRun] = useState<RunRead | null>(null);
  const [more, setMore] = useState<"idle" | "busy" | "failed">("idle");
  const [turn, setTurn] = useState(0);
  const [notice, setNotice] = useState("");
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setPhase({ kind: "loading" });
    setRun(null);
    setExplanation(undefined);
    setMore("idle");
    Promise.all([loadDocuments(client), client.inspect(id), api.retention().then((r) => r.revision, () => "")]).then(
      async ([docs, inspection, revision]) => {
        if (mine !== seq.current) return;
        const row = docs.rows.find((r) => r.draft === id);
        if (!row || (expected && (row.contract !== expected.contract || row.candidate !== expected.candidate ||
          !matchesInspection(expected, inspection) || !matchesInspection(row, inspection) ||
          docs.rows.filter(d => d.period === row.period && d.contract === row.contract && d.customer_id === row.customer_id).length !== 1))) { setPhase({ kind: "problem", problem: { kind: "missing" } }); return; }
        setPhase({ kind: "loaded", row, inspection, revision, docs: docs.rows });
        const r = await loadRunRows(reader, row.period);
        if (mine !== seq.current) return;
        setRun(r);
        if (r.kind === "loaded" && row.contract && row.candidate && r.rows.some(v => v.contract === row.contract && v.customer === row.customer_id)) {
          const data = await loadExplanation(reader, row.period, row.contract).catch(() => undefined);
          if (mine === seq.current) setExplanation(data);
        }
      },
      (error) => { if (mine === seq.current) setPhase({ kind: "problem", problem: problemOf(error) }); },
    );
    return () => { seq.current++; };
  }, [client, reader, api, id, turn, expected]);
  useEffect(() => onPhase(phase, run), [onPhase, phase, run]);
  const loadMore = () => {
    if (phase.kind !== "loaded" || !phase.inspection.next || more === "busy") return;
    const mine = seq.current;
    setMore("busy");
    loadLines(client, phase.inspection).then(
      (inspection) => { if (mine === seq.current) { setPhase({ ...phase, inspection }); setMore("idle"); } },
      () => { if (mine === seq.current) setMore("failed"); },
    );
  };
  const reload = () => setTurn((n) => n + 1);
  const back = <p className="i01-back"><a href={listHref(query)}>{t(l, "back")}</a></p>;
  return (
    <>
      {!expected && back}
      <p className="i01-notice" role="status" data-i01-notice={notice ? "done" : undefined}>{notice}</p>
      {phase.kind === "loading" ? <StateView l={l} evidence={{ kind: "loading" }} note={t(l, "loadingOne")} />
        : phase.kind === "problem" ? (phase.problem.kind === "missing" ? (
          <section className="i01-block" role="alert" aria-labelledby="i01-missing-title">
            <h2 id="i01-missing-title">{t(l, "missingTitle")}</h2>
            <p>{t(l, "missingText")}</p>
          </section>
        ) : <ListProblem l={l} problem={phase.problem} onRetry={reload} />)
        : (() => {
          const link = runLinkOf(run, phase.row.contract);
          const row = withName(phase.row, names);
          return (
            <DocumentBody embedded={!!review} l={l} explanation={explanation} row={row} inspection={phase.inspection} link={link} query={query} more={more} onMore={loadMore}
              action={review && reviewOf(row)!=="issued" ? review(row,reload) : <RecordIssued onRecording={onRecording} key={phase.inspection.digest + (run?.kind ?? "")} l={l} api={api} row={row} inspection={phase.inspection} link={link} revision={phase.revision} query={query}
                onDone={(message) => { setNotice(message); reload(); }} onReload={() => { setNotice(""); reload(); }} />}
              corrections={expected ? undefined : <CorrectionsSection key={phase.inspection.digest + (run?.kind ?? "")} l={l} api={api} reader={reader} row={row} inspection={phase.inspection} link={link} docs={phase.docs} user={user} query={query} lines={{ more, onMore: loadMore }}
                onDone={(message) => { setNotice(message); reload(); }} onReload={() => { setNotice(""); reload(); }} />} />
          );
        })()}
    </>
  );
}
