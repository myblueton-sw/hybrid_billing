import { operationsQuery, operationsSuffix } from "../../../../shared/scope-query";
import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { inboxHref } from "../charge-capture/model";
import type { Row, Run } from "./runs-api";
import { blockerAction, nextAction, type NextAction } from "./runs-model";
import { approvalLabel, blockerText, c, itemStateLabel, stageLabel } from "./runs-copy";
import { Amount, Fill, Id, Ltr, MarginTable, MoneyLines, RowBadge } from "./RunParts";
import { RecordApproval } from "./CloseActions";
import { chargeHref } from "./explain-model";
import { x } from "./explain-copy";

type Ctx = { l: Locale; api: AdminClient; run: Run; lang: string; exact: boolean; onChanged: (message: string) => void; query?: URLSearchParams };
export type Act = { query?: URLSearchParams; period?:string; l: Locale; api: AdminClient; cycle: string; lang: string; onChanged: (message: string) => void };

const withLang = (path: string, act: Act, extra: Record<string, string> = {}) => {
  const { lang } = act;
  const q = act.query ? operationsQuery(act.query) : new URLSearchParams();
  for (const [key, value] of Object.entries(extra)) q.set(key, value);
  if (lang) q.set("lang", lang);
  const s = q.toString();
  return `#${path}${s ? "?" + s : ""}`;
};

function ActionView({ act, row, action }: { act: Act; row: Row; action: NextAction }): ReactNode {
  const { l, api, cycle, lang, onChanged } = act;
  const charges = withLang("/billing-runs", act, { view: "charges", ...(act.period ? {"bill-month":act.period,"bill-contract":row.contract} : {}) });
  const pending = row.candidates.find((x) => x.approvalState === "pending" && x.approval)?.approval ?? "";
  switch (action.kind) {
    case "record_approval":
      return <RecordApproval l={l} api={api} cycle={cycle} contract={row.contract} approval={action.approval} onDone={onChanged} />;
    case "request_again":
      return <a href={charges}>{c.actRequestAgain(l)}</a>;
    case "review_rejection":
      return <a href={withLang("/approvals", act, { view: "history" })}>{c.actReviewRejection(l)}</a>;
    case "recalculate":
      return <a href={charges}>{c.actRecalculate(l)}</a>;
    case "correct_after_close":
      return <a href={withLang("/invoices", act)}>{c.actCorrect(l)}</a>;
    case "release_hold":
      return <a href={withLang("/closing", act)}>{c.actRelease(l)}</a>;
    case "decide_approval":
      return <a href={pending ? inboxHref(pending, lang) + (act.query ? operationsSuffix(act.query) : "") : withLang("/approvals", act, { view: "pending" })}>{c.actDecide(l)}</a>;
    case "calculate":
      return <a href={charges}>{c.actCalculate(l)}</a>;
    case "request_approval":
      return <a href={charges}>{c.actRequest(l)}</a>;
  }
  return <span className="b08r-muted">{c.noNext(l)}</span>;
}

function BlockerList({ act, row, primary }: { act: Act; row: Row; primary: NextAction["kind"] }) {
  const { l } = act;
  if (row.blockers.length === 0 && !row.held) return null;
  return (
    <ul className="b08r-blockers">
      {row.held && <li><span><Fill text={c.heldBecause(l)} values={{ stage: stageLabel(l, row.held.stage), reason: <Ltr v={row.held.reason || "—"} /> }} /></span></li>}
      {row.blockers.map((code) => {
        const action = blockerAction(row, code);
        return (
          <li key={code}>
            <span>{blockerText(l, code)}</span>
            {action.kind !== "none" && action.kind !== primary && <span className="b08r-blocker-action"><ActionView act={act} row={row} action={action} /></span>}
          </li>
        );
      })}
    </ul>
  );
}

export function NextStep({ act, row, closed }: { act: Act; row: Row; closed: boolean }) {
  const next = nextAction(row, closed);
  return (
    <section aria-labelledby="b08r-next-title" className="b08r-next">
      <h4 id="b08r-next-title">{c.nextStep(act.l)}</h4>
      <BlockerList act={act} row={row} primary={next.kind} />
      <div className="b08r-next-action"><ActionView act={act} row={row} action={next} /></div>
    </section>
  );
}

export function CustomerDetail({ ctx, row, title }: { ctx: Ctx; row: Row; title: string }) {
  const { l, api, run, lang, exact, onChanged } = ctx;
  const query = ctx.query ?? new URLSearchParams(lang ? { lang } : {});
  return (
    <div className="b08r-detail-body">
      <header className="b08r-detail-head">
        <h3 id={`b08r-detail-${row.contract}`}>{title}</h3>
        <RowBadge l={l} status={row.status} />
      </header>
      <p className="b08r-explain-link"><a href={chargeHref(run.period, row.contract, query)}>{x(l, "openFull")}</a></p>
      <NextStep act={{ l, api, cycle: run.cycle, lang, onChanged, query }} row={row} closed={run.status === "closed"} />
      <dl className="b08r-facts">
        <div><dt>{c.colCharge(l)}</dt><dd><MoneyLines l={l} money={row.charge} exact={exact} /></dd></div>
        <div><dt>{c.contract(l)}</dt><dd>{row.name || "—"} <Id v={row.contract} /></dd></div>
        <div><dt>{c.profile(l)}</dt><dd><Id v={row.profile} /></dd></div>
        <div><dt>{c.customerId(l)}</dt><dd><Id v={row.customer} /></dd></div>
      </dl>
      <h4>{c.costMarginHead(l)}</h4>
      <MarginTable l={l} margins={row.margin} exact={exact} />
      <h4>{c.calcHead(l)}</h4>
      {row.candidates.length === 0 ? <p className="b08r-muted">{c.noCalc(l)}</p> : (
        <ul className="b08r-calcs">
          {row.candidates.map((x) => (
            <li key={x.id}>
              <Id v={x.id} />
              <span><Amount amount={x.total} currency={x.currency} exact={exact} /></span>
              <span>{approvalLabel(l, x.approvalState)}{x.approval && <> · <Id v={x.approval} /></>}{x.rejected && <> · {c.rejectedToo(l)}</>}</span>
              {x.converted && <span className="b08r-muted"><Fill text={c.converted(l)} values={{ amount: <Ltr v={`${x.converted} ${x.convertedCurrency}`} />, snapshot: <Id v={x.snapshot} /> }} /></span>}
            </li>
          ))}
        </ul>
      )}
      <h4>{c.stepsHead(l)}</h4>
      <table className="b08r-steps-table">
        <thead><tr><th scope="col">{c.stepCol(l)}</th><th scope="col">{c.stateLabel(l)}</th></tr></thead>
        <tbody>
          {row.items.map((it) => (
            <tr key={it.stage}>
              <th scope="row">{stageLabel(l, it.stage)}</th>
              <td>{itemStateLabel(l, it.state)}{it.waiverPending && <> · {c.waiverWaiting(l)}</>}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <details className="b08r-evidence">
        <summary>{c.evidence(l)}</summary>
        <dl className="b08r-facts">
          {row.candidates.map((x) => <div key={x.id}><dt><Id v={x.id} /></dt><dd><Id v={x.digest} /></dd></div>)}
          <div><dt>{c.contract(l)}</dt><dd><Id v={row.contract} /></dd></div>
        </dl>
      </details>
    </div>
  );
}
